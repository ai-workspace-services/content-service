import { Hono, type Context } from "hono";

export interface ContentEdgeEnv {
  CONTENT_PAGES_ORIGIN?: string;
  CANONICAL_ORIGIN?: string;
}

export interface ContentEdgeDeps {
  fetchFn?: typeof fetch;
  cache?: Cache | null;
}

const DEFAULT_PAGES_ORIGIN = "https://xworktech-content-pages.pages.dev";
const PUBLIC_CACHE_CONTROL = "public, max-age=60, s-maxage=300, stale-while-revalidate=86400";
const UPSTREAM_TIMEOUT_MS = 4000;

function normalizeContentPath(pathname: string): string | null {
  if (pathname.includes("..") || pathname.includes("\\") || pathname.includes("\0")) {
    return null;
  }
  const collapsed = pathname.replace(/\/+/g, "/");
  if (collapsed.length > 1 && collapsed.endsWith("/")) {
    return collapsed.slice(0, -1);
  }
  return collapsed;
}

function getPagesOrigin(env?: ContentEdgeEnv): string {
  const configured = env?.CONTENT_PAGES_ORIGIN?.trim();
  return (configured && configured.length > 0 ? configured : DEFAULT_PAGES_ORIGIN).replace(/\/+$/, "");
}

function getDefaultEdgeCache(): Cache | null {
  try {
    const cacheStorage = (globalThis as unknown as { caches?: { default?: Cache } }).caches;
    return cacheStorage?.default ?? null;
  } catch {
    return null;
  }
}

function originFallbackResponse(reason: string): Response {
  return new Response(
    JSON.stringify({
      status: "fallback",
      reason,
    }),
    {
      status: 502,
      headers: {
        "Content-Type": "application/json; charset=utf-8",
        "Cache-Control": "no-store",
        "X-Content-Fallback": "origin-go",
      },
    },
  );
}

export function createApp(deps: ContentEdgeDeps = {}) {
  const app = new Hono<{ Bindings: ContentEdgeEnv }>();
  const fetchFn = deps.fetchFn ?? fetch;

  app.get("/healthz", (c) =>
    c.json({
      status: "ok",
      runtime: "cloudflare-worker",
      service: "content-service-edge",
      pagesOrigin: getPagesOrigin(c.env),
    }),
  );

  app.get("/readyz", (c) =>
    c.json({
      status: "ready",
      runtime: "cloudflare-worker",
      service: "content-service-edge",
      pagesOrigin: getPagesOrigin(c.env),
    }),
  );

  const handleBlogRedirect = (c: Context<{ Bindings: ContentEdgeEnv }>) => {
    const reqUrl = new URL(c.req.url);
    const suffix = reqUrl.pathname.replace(/^\/blog(?=\/|$)/, "/blogs");
    const cleanPath = normalizeContentPath(suffix) ?? "/blogs";
    const target = `${cleanPath}${reqUrl.search}`;
    return new Response(null, {
      status: 301,
      headers: {
        Location: target,
        "Cache-Control": PUBLIC_CACHE_CONTROL,
        "X-Content-Edge": "cf-worker-redirect",
      },
    });
  };

  app.on(["GET", "HEAD"], "/blog", (c) => handleBlogRedirect(c));
  app.on(["GET", "HEAD"], "/blog/", (c) => handleBlogRedirect(c));
  app.on(["GET", "HEAD"], "/blog/*", (c) => handleBlogRedirect(c));

  const serveStaticFromPages = async (c: Context<{ Bindings: ContentEdgeEnv }>) => {
    const reqUrl = new URL(c.req.url);
    const cleanPath = normalizeContentPath(reqUrl.pathname);
    if (!cleanPath) {
      return new Response("Bad Request", { status: 400 });
    }

    const pagesOrigin = getPagesOrigin(c.env);
    const targetUrl = `${pagesOrigin}${cleanPath}`;
    const cache = deps.cache === undefined ? getDefaultEdgeCache() : deps.cache;
    const cacheKey = new Request(targetUrl, { method: "GET" });

    if (cache && c.req.method === "GET") {
      try {
        const cached = await cache.match(cacheKey);
        if (cached) {
          const hitHeaders = new Headers(cached.headers);
          hitHeaders.set("X-Content-Edge", "cf-worker-pages");
          hitHeaders.set("X-Cache-Status", "HIT");
          return new Response(cached.body, { status: cached.status, headers: hitHeaders });
        }
      } catch {
        // Ignore Edge Cache lookup errors and continue to Cloudflare Pages origin.
      }
    }

    let upstream: Response;
    try {
      upstream = await fetchFn(targetUrl, {
        method: "GET",
        redirect: "follow",
        headers: {
          Accept: "text/html,application/xhtml+xml",
        },
        signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
      });
    } catch {
      return originFallbackResponse("pages_fetch_error");
    }

    const contentType = upstream.headers.get("content-type") ?? "";
    if (upstream.status !== 200 || !contentType.toLowerCase().includes("text/html")) {
      return originFallbackResponse(`pages_status_${upstream.status}`);
    }

    const headers = new Headers();
    headers.set("Content-Type", "text/html; charset=utf-8");
    headers.set("Cache-Control", PUBLIC_CACHE_CONTROL);
    headers.set("X-Content-Edge", "cf-worker-pages");
    headers.set("X-Cache-Status", "MISS");
    headers.set("Vary", "Accept-Encoding");

    const response = new Response(c.req.method === "HEAD" ? null : upstream.body, {
      status: 200,
      headers,
    });

    if (cache && c.req.method === "GET") {
      const toCache = response.clone();
      try {
        c.executionCtx.waitUntil(cache.put(cacheKey, toCache));
      } catch {
        try {
          await cache.put(cacheKey, toCache);
        } catch {
          // Cache write failures should never break a live response.
        }
      }
    }

    return response;
  };

  app.on(["GET", "HEAD"], "/docs", (c) => serveStaticFromPages(c));
  app.on(["GET", "HEAD"], "/docs/*", (c) => serveStaticFromPages(c));
  app.on(["GET", "HEAD"], "/blogs", (c) => serveStaticFromPages(c));
  app.on(["GET", "HEAD"], "/blogs/*", (c) => serveStaticFromPages(c));

  app.all("*", () => originFallbackResponse("unhandled_path"));

  return app;
}

const app = createApp();
export default app;
