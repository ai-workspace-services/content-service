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

test("GET /blog and /blog/* return 301 redirects to /blogs and /blogs/*", async () => {
  const app = createApp({ cache: null });

  const rootRedirect = await app.request("https://xworktech.com/blog?utm_source=test");
  assert.equal(rootRedirect.status, 301);
  assert.equal(rootRedirect.headers.get("location"), "/blogs?utm_source=test");

  const slugRedirect = await app.request("https://xworktech.com/blog/hello-world/?lang=zh");
  assert.equal(slugRedirect.status, 301);
  assert.equal(slugRedirect.headers.get("location"), "/blogs/hello-world?lang=zh");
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
