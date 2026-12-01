package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"docs.svc.plus/internal/config"
)

func TestPublicBlogRoutes(t *testing.T) {
	repoPath := t.TempDir()
	mustWriteFile(t, repoPath+"/docs/index.md", "# Docs Home\n\nHello docs.")
	mustWriteFile(t, repoPath+"/content/00-global/engineering/launch-edge.md", "---\ntitle: Launch Edge\nauthor: XWorkTech Team\ndate: 2026-12-01\nexcerpt: Moving docs and blogs to the edge.\ntags:\n  - cloudflare\n  - architecture\n---\n# Launch Edge\n\n## Why split\n\nDetails about the architecture.")
	mustWriteFile(t, repoPath+"/content/00-global/engineering/zh-post.md", "---\ntitle: 中文文章\nlang: zh\ndate: 2026-12-01\n---\n# 中文文章\n\n正文。")

	app, err := NewApp(config.Config{
		KnowledgeRepoPath: repoPath,
		Port:              "8084",
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	router := app.Routes()

	t.Run("renders blog index with headers and JSON-LD", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/blogs", nil)
		req.Header.Set("X-Forwarded-Host", "xworktech.com")
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("X-Served-By"); got != "content-service-go" {
			t.Fatalf("expected X-Served-By content-service-go, got %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "s-maxage=300") {
			t.Fatalf("expected public Cache-Control, got %q", got)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `https://xworktech.com/blogs`) || !strings.Contains(body, `Launch Edge`) || !strings.Contains(body, `"@type":"Blog"`) {
			t.Fatalf("unexpected blog index body: %q", body)
		}
	})

	t.Run("renders blog post with BlogPosting JSON-LD and TOC", func(t *testing.T) {
		snap := app.GetSnapshot()
		var targetSlug string
		for _, p := range snap.Blogs {
			if p.Title == "Launch Edge" {
				targetSlug = p.Slug
				break
			}
		}
		if targetSlug == "" {
			t.Fatalf("expected indexed Launch Edge post")
		}

		req := httptest.NewRequest(http.MethodGet, "/blogs/"+targetSlug, nil)
		req.Header.Set("X-Forwarded-Host", "xworktech.com")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"@type":"BlogPosting"`) || !strings.Contains(body, `Details about the architecture.`) || !strings.Contains(body, `https://xworktech.com/blogs/`+targetSlug) {
			t.Fatalf("unexpected blog post body: %q", body)
		}
	})

	t.Run("returns 404 HTML for unknown blog post", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/blogs/missing-post", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})

	t.Run("redirects singular /blog paths with 301", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/blog?utm_source=test", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusMovedPermanently {
			t.Fatalf("expected 301 for /blog, got %d", rec.Code)
		}
		if got := rec.Header().Get("Location"); got != "/blogs?utm_source=test" {
			t.Fatalf("unexpected /blog redirect location %q", got)
		}

		req = httptest.NewRequest(http.MethodGet, "/blog/my-post/", nil)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusMovedPermanently {
			t.Fatalf("expected 301 for /blog/my-post, got %d", rec.Code)
		}
		if got := rec.Header().Get("Location"); got != "/blogs/my-post" {
			t.Fatalf("unexpected /blog/my-post redirect location %q", got)
		}
	})

	t.Run("renders static export helpers for docs", func(t *testing.T) {
		html, err := RenderPublicDocsHome(app.GetSnapshot(), "https://xworktech.com", "default")
		if err != nil {
			t.Fatalf("render docs home: %v", err)
		}
		if !strings.Contains(string(html), `"@type":"CollectionPage"`) || !strings.Contains(string(html), `https://xworktech.com/docs`) {
			t.Fatalf("unexpected static docs home html")
		}
	})
}
