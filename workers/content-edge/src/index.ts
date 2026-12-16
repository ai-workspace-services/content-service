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
const PUBLIC_SVC_PLUS_HOSTS = new Set(["svc.plus", "www.svc.plus", "xconnect.svc.plus"]);
const ROBOTS_META_PATTERN = /<meta\b[^>]*\bname\s*=\s*(?:"robots"|'robots'|robots)\b[^>]*>/i;

const STATIC_ASSET = /\.(?:css|m?js|json|xml|rss|txt|md|svg|avif|gif|png|jpe?g|webp|ico|woff2?|ttf|otf|map|wasm|pdf|mp[34]|webm|ogg)$/i;
const FINGERPRINT = /\.[a-f0-9]{16,}\.[a-z0-9]+$/i;
const FINGERPRINT_CACHE_CONTROL = "public, max-age=86400, s-maxage=86400";

function normalizeHost(rawHost: string | null | undefined): string {
  return (rawHost ?? "").split(",")[0].trim().split(":")[0].toLowerCase();
}

function resolveRequestHost(c: Context<{ Bindings: ContentEdgeEnv }>, reqUrl: URL): string {
  return (
    normalizeHost(c.req.header("x-forwarded-host")) ||
    normalizeHost(c.req.header("host")) ||
    normalizeHost(reqUrl.hostname)
  );
}

function isNoindexHost(host: string): boolean {
  if (!host) {
    return false;
  }
  if (host === "console.svc.plus") {
    return true;
  }
  if (host.endsWith(".svc.plus") && !PUBLIC_SVC_PLUS_HOSTS.has(host)) {
    return true;
  }
  return false;
}

function applyNoindexHTML(html: string): string {
  if (ROBOTS_META_PATTERN.test(html)) {
    return html.replace(ROBOTS_META_PATTERN, '<meta name="robots" content="noindex, nofollow">');
  }
  if (/<head\b[^>]*>/i.test(html)) {
    return html.replace(/(<head\b[^>]*>)/i, '$1<meta name="robots" content="noindex, nofollow">');
  }
  return `<meta name="robots" content="noindex, nofollow">${html}`;
}

function normalizeContentPath(pathname: string): string | null {
  try {
    const decoded = decodeURIComponent(pathname);
    if (decoded.includes("\\") || decoded.includes("\0") || decoded.split("/").includes("..")) {
      return null;
    }
  } catch {
    return null;
  }
  return pathname.replace(/\/+/g, "/");
}

function redirect(path: string, status = 301): Response {
  return new Response(null, {
    status,
    headers: {
      Location: path,
      "Cache-Control": PUBLIC_CACHE_CONTROL,
      "X-Content-Edge": "cf-worker-redirect",
    },
  });
}

function unavailable(reason: string, status: number): Response {
  return new Response(reason, { status, headers: { "Cache-Control": "no-store" } });
}

function pagesRedirect(response: Response, origin: URL): URL | null {
  if (![301, 302, 303, 307, 308].includes(response.status)) {
    return null;
  }
  const location = response.headers.get("Location");
  if (!location) {
    return null;
  }
  try {
    const target = new URL(location, origin);
    return target.origin === origin.origin && /^\/(?:docs|blogs)(?:\/|$)/.test(target.pathname) ? target : null;
  } catch {
    return null;
  }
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
    const cleanPath = normalizeContentPath(suffix);
    if (!cleanPath) {
      return unavailable("Invalid redirect path", 400);
    }
    return redirect(`${cleanPath === "/blogs" ? "/blogs/" : cleanPath}${reqUrl.search}`);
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

    const asset = STATIC_ASSET.test(cleanPath);
    const requestHost = resolveRequestHost(c, reqUrl);
    const noindex = !asset && isNoindexHost(requestHost);
    // Pages uses directory URLs for index.html. Retain the existing /docs and
    // /blogs 200 behavior while distinguishing Pages redirects for old slugs.
    const target = new URL(`${getPagesOrigin(c.env)}${cleanPath.replace(/\/$/, "")}`);
    const cache = deps.cache === undefined ? getDefaultEdgeCache() : deps.cache;
    const cacheUrl = new URL(target);
    cacheUrl.searchParams.set("edge-cache", "oink-v1");
    if (!asset) {
      cacheUrl.searchParams.set("edge-host", noindex ? "noindex" : "brand");
    }
    const cacheKey = new Request(cacheUrl, { method: "GET" });
    const head = c.req.method === "HEAD";

    if (cache) {
      try {
        const cached = await cache.match(cacheKey);
        if (cached) {
          const hitHeaders = new Headers(cached.headers);
          hitHeaders.set("X-Cache-Status", "HIT");
          return new Response(head ? null : cached.body, { status: cached.status, headers: hitHeaders });
        }
      } catch {
        // Cache lookup failure leaves the Pages origin available.
      }
    }

    const signal = AbortSignal.timeout(UPSTREAM_TIMEOUT_MS);
    const headersForPages = { Accept: asset ? "*/*" : "text/html,application/xhtml+xml" };
    let upstream: Response;
    try {
      upstream = await fetchFn(target.toString(), { redirect: "manual", headers: headersForPages, signal });
      const location = pagesRedirect(upstream, target);
      if (location) {
        await upstream.body?.cancel();
        if (location.pathname === `${target.pathname}/` && !location.search && !location.hash) {
          upstream = await fetchFn(location.toString(), { redirect: "manual", headers: headersForPages, signal });
        } else {
          return redirect(`${location.pathname}${location.search || reqUrl.search}${location.hash}`, upstream.status);
        }
      }
    } catch {
      return asset ? unavailable("Pages asset unavailable", 504) : originFallbackResponse("pages_fetch_error");
    }

    const contentType = upstream.headers.get("Content-Type") ?? "";
    const isHTML = /^(?:text\/html|application\/xhtml\+xml)(?:\s*;|$)/i.test(contentType);
    if (upstream.status !== 200) {
      await upstream.body?.cancel();
      if (!asset && (upstream.status === 404 || upstream.status >= 500)) {
        return originFallbackResponse(`pages_status_${upstream.status}`);
      }
      // Fluxgate handles the Pages status independently of the explicit HTML fallback.
      const status = upstream.status >= 400 ? upstream.status : 424;
      return unavailable("Pages response unavailable", status);
    }
    if (isHTML === asset || !contentType) {
      await upstream.body?.cancel();
      return unavailable("Unexpected Pages content type", asset ? 404 : 415);
    }

    const headers = new Headers({
      "Content-Type": contentType,
      "Cache-Control": asset && FINGERPRINT.test(cleanPath) ? FINGERPRINT_CACHE_CONTROL : PUBLIC_CACHE_CONTROL,
      "X-Content-Edge": "cf-worker-pages",
      "X-Cache-Status": "MISS",
      "X-Content-Type-Options": "nosniff",
      Vary: asset ? "Accept-Encoding" : "Accept-Encoding, X-Forwarded-Host",
    });
    if (noindex && isHTML) {
      headers.set("X-Robots-Tag", "noindex, nofollow");
    }
    if (contentType.toLowerCase().startsWith("image/svg+xml")) {
      headers.set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'");
    }
    let responseBody: BodyInit | null = null;
    if (head) {
      await upstream.body?.cancel();
    } else if (noindex && isHTML) {
      responseBody = applyNoindexHTML(await upstream.text());
    } else {
      responseBody = upstream.body;
    }
    const response = new Response(responseBody, { status: 200, headers });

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
