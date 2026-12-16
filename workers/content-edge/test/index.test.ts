import assert from "node:assert/strict";
import test from "node:test";
import { createApp } from "../src/index.ts";

test("GET /healthz and /readyz return worker metadata", async () => {
  const app = createApp({ cache: null });

  const healthRes = await app.request("https://content-service-edge.example/healthz");
  assert.equal(healthRes.status, 200);
  const healthBody = (await healthRes.json()) as { status: string; runtime: string; pagesOrigin: string };
  assert.equal(healthBody.status, "ok");
  assert.equal(healthBody.runtime, "cloudflare-worker");
  assert.equal(healthBody.pagesOrigin, "https://xworktech-content-pages.pages.dev");

  const readyRes = await app.request("https://content-service-edge.example/readyz");
  assert.equal(readyRes.status, 200);
});

test("GET /blog and /blog/* return 301 redirects to /blogs/ and /blogs/*", async () => {
  const app = createApp({ cache: null });

  const rootRedirect = await app.request("https://xworktech.com/blog?utm_source=test");
  assert.equal(rootRedirect.status, 301);
  assert.equal(rootRedirect.headers.get("location"), "/blogs/?utm_source=test");

  const slugRedirect = await app.request("https://xworktech.com/blog/hello-world/?lang=zh");
  assert.equal(slugRedirect.status, 301);
  assert.equal(slugRedirect.headers.get("location"), "/blogs/hello-world/?lang=zh");
});

test("GET /docs/* and /blogs/* serve static HTML from Cloudflare Pages", async () => {
  const seenUrls: string[] = [];
  const app = createApp({
    cache: null,
    fetchFn: async (input) => {
      const url = typeof input === "string" ? input : input.toString();
      seenUrls.push(url);
      return new Response("<!doctype html><html><body><h1>Edge Doc</h1></body></html>", {
        status: 200,
        headers: { "content-type": "text/html; charset=utf-8" },
      });
    },
  });

  const docRes = await app.request("https://xworktech.com/docs/03-rag-server/usage/cli/", {
    headers: { "X-Forwarded-Host": "xworktech.com" },
  });
  assert.equal(docRes.status, 200);
  assert.equal(docRes.headers.get("x-content-edge"), "cf-worker-pages");
  assert.ok(docRes.headers.get("cache-control")?.includes("s-maxage=300"));
  assert.match(await docRes.text(), /Edge Doc/);

  const blogRes = await app.request("https://xworktech.com/blogs/launch-edge");
  assert.equal(blogRes.status, 200);
  assert.equal(blogRes.headers.get("x-content-edge"), "cf-worker-pages");

  assert.deepEqual(seenUrls, [
    "https://xworktech-content-pages.pages.dev/docs/03-rag-server/usage/cli",
    "https://xworktech-content-pages.pages.dev/blogs/launch-edge",
  ]);
});

test("HEAD /docs returns 200 with empty body", async () => {
  const app = createApp({
    cache: null,
    fetchFn: async () =>
      new Response("<html><body>Docs</body></html>", {
        status: 200,
        headers: { "content-type": "text/html; charset=utf-8" },
      }),
  });

  const res = await app.request("https://xworktech.com/docs", { method: "HEAD" });
  assert.equal(res.status, 200);
  assert.equal(res.headers.get("x-content-edge"), "cf-worker-pages");
  assert.equal(await res.text(), "");
});

test("Pages 404 or fetch failure signals Fluxgate fallback to Go origin", async () => {
  const app404 = createApp({
    cache: null,
    fetchFn: async () => new Response("Not found", { status: 404, headers: { "content-type": "text/html" } }),
  });

  const missRes = await app404.request("https://xworktech.com/docs/new-unbuilt-page");
  assert.equal(missRes.status, 502);
  assert.equal(missRes.headers.get("x-content-fallback"), "origin-go");

  const appErr = createApp({
    cache: null,
    fetchFn: async () => {
      throw new Error("network timeout");
    },
  });

  const errRes = await appErr.request("https://xworktech.com/blogs/some-post");
  assert.equal(errRes.status, 502);
  assert.equal(errRes.headers.get("x-content-fallback"), "origin-go");
});

test("assets keep Pages MIME type without triggering the Go fallback", async () => {
  const assets = [
    ["/blogs/css/site.0123456789abcdef.css", "text/css; charset=utf-8", "max-age=86400"],
    ["/blogs/js/search.0123456789abcdef.mjs", "application/javascript", "max-age=86400"],
    ["/blogs/offline-search-index.zh.0123456789abcdef.json", "application/json", "max-age=86400"],
    ["/blogs/llms.txt", "text/plain", "max-age=60,"],
    ["/blogs/a/index.md", "text/markdown; charset=utf-8", "max-age=60,"],
    ["/blogs/index.xml", "application/xml", "max-age=60,"],
    ["/blogs/media/diagram.png", "image/png", "max-age=60,"],
    ["/docs/media/logo.svg", "image/svg+xml", "max-age=60,"],
    ["/docs/css/site.css", "text/css", "max-age=60,"],
    ["/blogs/webfonts/regular.woff2", "font/woff2", "max-age=60,"],
  ] as const;

  for (const [path, mime, maxAge] of assets) {
    const app = createApp({
      cache: null,
      fetchFn: async (input, options) => {
        assert.equal(new URL(String(input)).pathname, path);
        assert.equal(new Headers(options?.headers).get("accept"), "*/*");
        return new Response("asset body", { headers: { "Content-Type": mime } });
      },
    });
    for (const method of ["GET", "HEAD"]) {
      const response = await app.request(`https://xworktech.com${path}`, { method });
      assert.equal(response.status, 200);
      assert.equal(response.headers.get("Content-Type"), mime);
      assert.equal(response.headers.get("X-Content-Edge"), "cf-worker-pages");
      assert.equal(response.headers.get("X-Content-Fallback"), null);
      assert.ok(response.headers.get("Cache-Control")?.includes(maxAge));
      assert.equal(await response.text(), method === "HEAD" ? "" : "asset body");
    }
  }
});

test("asset failures preserve status-based fallback without the HTML fallback header", async () => {
  for (const status of [404, 429, 503]) {
    const app = createApp({ cache: null, fetchFn: async () => new Response("Unavailable", { status }) });
    const response = await app.request("https://console.svc.plus/blogs/search/index.json");
    assert.equal(response.status, status);
    assert.equal(response.headers.get("X-Content-Fallback"), null);
  }
  const app = createApp({ cache: null, fetchFn: async () => { throw new Error("aborted"); } });
  const response = await app.request("https://console.svc.plus/docs/image.png");
  assert.equal(response.status, 504);
  assert.equal(response.headers.get("X-Content-Fallback"), null);
});

test("Pages HTML errors fall back only for 404 and 5xx", async () => {
  for (const status of [403, 429, 500, 503]) {
    const app = createApp({ cache: null, fetchFn: async () => new Response("Unavailable", { status }) });
    const response = await app.request("https://console.svc.plus/blogs/post");
    assert.equal(response.status, status >= 500 ? 502 : status);
    assert.equal(response.headers.get("X-Content-Fallback"), status >= 500 ? "origin-go" : null);
  }
});

test("Pages legacy redirects stay on the reader's host and keep the query", async () => {
  const app = createApp({
    cache: null,
    fetchFn: async () => new Response(null, {
      status: 301,
      headers: { Location: "https://xworktech-content-pages.pages.dev/blogs/en/launch/" },
    }),
  });
  const response = await app.request("https://xworktech.com/blogs/launch.en?ref=archive");
  assert.equal(response.status, 301);
  assert.equal(response.headers.get("Location"), "/blogs/en/launch/?ref=archive");
});

test("ordinary Pages directory redirects preserve the 200 on slashless links", async () => {
  const app = createApp({
    cache: null,
    fetchFn: async (input) => String(input).endsWith("/docs")
      ? new Response(null, { status: 308, headers: { Location: "/docs/" } })
      : new Response("<h1>Docs</h1>", { headers: { "Content-Type": "text/html" } }),
  });
  const response = await app.request("https://xworktech.com/docs");
  assert.equal(response.status, 200);
  assert.equal(await response.text(), "<h1>Docs</h1>");
});

test("console.svc.plus serves non-competing noindex directives while xworktech.com stays indexable", async () => {
  const sampleHTML =
    '<!doctype html><html lang="zh-CN"><head><meta name=robots content="index, follow"><link rel=canonical href="https://xworktech.com/blogs/"></head><body>Blog</body></html>';
  const app = createApp({
    cache: null,
    fetchFn: async () =>
      new Response(sampleHTML, {
        status: 200,
        headers: { "Content-Type": "text/html; charset=utf-8" },
      }),
  });

  const brandRes = await app.request("https://content-service-edge.manbuzhe2008.workers.dev/blogs", {
    headers: { "X-Forwarded-Host": "xworktech.com" },
  });
  assert.equal(brandRes.status, 200);
  assert.equal(brandRes.headers.get("X-Robots-Tag"), null);
  const brandHTML = await brandRes.text();
  assert.match(brandHTML, /content="index, follow"/);
  assert.match(brandHTML, /href="https:\/\/xworktech\.com\/blogs\/"/);

  const consoleRes = await app.request("https://content-service-edge.manbuzhe2008.workers.dev/blogs", {
    headers: { "X-Forwarded-Host": "console.svc.plus" },
  });
  assert.equal(consoleRes.status, 200);
  assert.equal(consoleRes.headers.get("X-Robots-Tag"), "noindex, nofollow");
  const consoleHTML = await consoleRes.text();
  assert.match(consoleHTML, /<meta name="robots" content="noindex, nofollow">/);
  assert.doesNotMatch(consoleHTML, /content="index, follow"/);
  assert.match(consoleHTML, /href="https:\/\/xworktech\.com\/blogs\/"/);

  const consoleHeadRes = await app.request("https://console.svc.plus/blogs", {
    method: "HEAD",
  });
  assert.equal(consoleHeadRes.status, 200);
  assert.equal(consoleHeadRes.headers.get("X-Robots-Tag"), "noindex, nofollow");
  assert.equal(await consoleHeadRes.text(), "");
});

test("edge cache isolates brand and noindex hosts on the same Pages path", async () => {
  const store = new Map<string, Response>();
  const mockCache = {
    match: async (req: RequestInfo | URL) => {
      const key = typeof req === "string" ? req : req instanceof URL ? req.toString() : req.url;
      return store.get(key)?.clone();
    },
    put: async (req: RequestInfo | URL, res: Response) => {
      const key = typeof req === "string" ? req : req instanceof URL ? req.toString() : req.url;
      store.set(key, res);
    },
  } as unknown as Cache;

  const sampleHTML =
    '<!doctype html><html><head><meta name="robots" content="index, follow"><link rel="canonical" href="https://xworktech.com/blogs/"></head><body>Blog</body></html>';
  let fetches = 0;
  const app = createApp({
    cache: mockCache,
    fetchFn: async () => {
      fetches += 1;
      return new Response(sampleHTML, {
        status: 200,
        headers: { "Content-Type": "text/html; charset=utf-8" },
      });
    },
  });

  const firstConsole = await app.request("https://console.svc.plus/blogs");
  assert.equal(firstConsole.headers.get("X-Cache-Status"), "MISS");
  assert.equal(firstConsole.headers.get("X-Robots-Tag"), "noindex, nofollow");

  const brand = await app.request("https://xworktech.com/blogs");
  assert.equal(brand.headers.get("X-Cache-Status"), "MISS");
  assert.equal(brand.headers.get("X-Robots-Tag"), null);
  assert.match(await brand.text(), /content="index, follow"/);

  const cachedConsole = await app.request("https://console.svc.plus/blogs");
  assert.equal(cachedConsole.headers.get("X-Cache-Status"), "HIT");
  assert.equal(cachedConsole.headers.get("X-Robots-Tag"), "noindex, nofollow");
  assert.equal(fetches, 2);
});
