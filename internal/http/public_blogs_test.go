package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"docs.svc.plus/internal/config"
)

func TestPublicBlogRoutes(t *testing.T) {
	repoPath := t.TempDir()
	mustWriteFile(t, repoPath+"/docs/index.md", "# Docs Home\n\nHello docs.")
	mustWriteFile(t, repoPath+"/content/00-global/engineering/launch-edge.md", "---\ntitle: Launch Edge\nauthor: XWorkTech Team\ndate: 2026-12-01\nupdatedAt: 2026-12-05\nsummary: Moving docs and blogs to the edge.\ntags:\n  - cloudflare\n  - architecture\n---\n# Launch Edge\n\n## Why split\n\nDetails about the architecture.")
	mustWriteFile(t, repoPath+"/content/00-global/engineering/zh-post.md", "---\ntitle: 中文文章\nlang: zh\ndate: 2026-12-01\ndescription: 中文工程实践文章摘要。\n---\n# 中文文章\n\n正文。")

	app, err := NewApp(config.Config{
		KnowledgeRepoPath: repoPath,
		Port:              "8084",
	})
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	router := app.Routes()

	t.Run("renders blog index with SEO metadata, OpenGraph and CollectionPage JSON-LD", func(t *testing.T) {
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
		if got := rec.Header().Get("X-Robots-Tag"); got != "" {
			t.Fatalf("expected empty X-Robots-Tag on brand host, got %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "s-maxage=300") {
			t.Fatalf("expected public Cache-Control, got %q", got)
		}
		body := rec.Body.String()
		for _, expected := range []string{
			`<html lang="zh">`,
			`<title>工程博客与技术发布 | XWork Technologies</title>`,
			`<meta name="robots" content="index, follow">`,
			`<link rel="canonical" href="https://xworktech.com/blogs">`,
			`<meta property="og:type" content="website">`,
			`<meta property="og:url" content="https://xworktech.com/blogs">`,
			`Launch Edge`,
		} {
			if !strings.Contains(body, expected) {
				t.Fatalf("blog index missing %q in %q", expected, body)
			}
		}

		graph := extractJSONLDGraph(t, body)
		collection := findGraphNode(t, graph, "CollectionPage")
		if pub, _ := collection["publisher"].(map[string]any); pub["@id"] != brandOrganizationID {
			t.Fatalf("unexpected CollectionPage publisher: %+v", collection["publisher"])
		}
		findGraphNode(t, graph, "BreadcrumbList")
	})

	t.Run("renders English blog index and marks console.svc.plus noindex", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/blogs/en", nil)
		req.Header.Set("X-Forwarded-Host", "console.svc.plus")
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
			t.Fatalf("expected X-Robots-Tag noindex, nofollow on console host, got %q", got)
		}
		body := rec.Body.String()
		for _, expected := range []string{
			`<html lang="en">`,
			`<title>Engineering Blog &amp; Releases | XWork Technologies</title>`,
			`<meta name="robots" content="noindex, nofollow">`,
			`<link rel="canonical" href="https://xworktech.com/blogs/en">`,
		} {
			if !strings.Contains(body, expected) {
				t.Fatalf("console blog index missing %q in %q", expected, body)
			}
		}
	})

	t.Run("renders blog post with BlogPosting, BreadcrumbList and Person or Organization author", func(t *testing.T) {
		snap := app.GetSnapshot()
		var enSlug, zhSlug string
		for _, p := range snap.Blogs {
			if p.Title == "Launch Edge" {
				enSlug = p.Slug
			}
			if p.Title == "中文文章" {
				zhSlug = p.Slug
			}
		}
		if enSlug == "" || zhSlug == "" {
			t.Fatalf("expected indexed EN and ZH posts")
		}

		req := httptest.NewRequest(http.MethodGet, "/blogs/"+enSlug, nil)
		req.Header.Set("X-Forwarded-Host", "xworktech.com")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := rec.Body.String()
		for _, expected := range []string{
			`<html lang="en">`,
			`<title>Launch Edge | XWork Technologies</title>`,
			`<meta name="description" content="Moving docs and blogs to the edge.">`,
			`<link rel="canonical" href="https://xworktech.com/blogs/` + enSlug + `">`,
			`<meta property="og:type" content="article">`,
			`Details about the architecture.`,
		} {
			if !strings.Contains(body, expected) {
				t.Fatalf("blog post missing %q in %q", expected, body)
			}
		}
		enGraph := extractJSONLDGraph(t, body)
		enPosting := findGraphNode(t, enGraph, "BlogPosting")
		if enPosting["datePublished"] != "2026-12-01" || enPosting["dateModified"] != "2026-12-05" {
			t.Fatalf("unexpected dates in BlogPosting: %+v", enPosting)
		}
		if author, _ := enPosting["author"].(map[string]any); author["@type"] != "Person" || author["name"] != "XWorkTech Team" {
			t.Fatalf("expected Person author, got %+v", enPosting["author"])
		}
		if pub, _ := enPosting["publisher"].(map[string]any); pub["@id"] != brandOrganizationID {
			t.Fatalf("expected publisher @id %q, got %+v", brandOrganizationID, enPosting["publisher"])
		}
		findGraphNode(t, enGraph, "BreadcrumbList")

		zhReq := httptest.NewRequest(http.MethodGet, "/blogs/"+zhSlug, nil)
		zhReq.Header.Set("X-Forwarded-Host", "xworktech.com")
		zhRec := httptest.NewRecorder()
		router.ServeHTTP(zhRec, zhReq)
		if zhRec.Code != http.StatusOK {
			t.Fatalf("expected 200 for zh post, got %d", zhRec.Code)
		}
		zhBody := zhRec.Body.String()
		if !strings.Contains(zhBody, `<html lang="zh">`) {
			t.Fatalf("expected zh html lang, got %q", zhBody)
		}
		zhGraph := extractJSONLDGraph(t, zhBody)
		zhPosting := findGraphNode(t, zhGraph, "BlogPosting")
		if author, _ := zhPosting["author"].(map[string]any); author["@type"] != "Organization" || author["name"] != brandLegalName {
			t.Fatalf("expected Organization fallback author, got %+v", zhPosting["author"])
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

var jsonldScriptPattern = regexp.MustCompile(`<script type="application/ld\+json">(.*?)</script>`)

func extractJSONLDGraph(t *testing.T, htmlBody string) []map[string]any {
	t.Helper()
	match := jsonldScriptPattern.FindStringSubmatch(htmlBody)
	if len(match) != 2 {
		t.Fatalf("expected JSON-LD script block in HTML")
	}
	var payload struct {
		Context string           `json:"@context"`
		Graph   []map[string]any `json:"@graph"`
	}
	if err := json.Unmarshal([]byte(match[1]), &payload); err != nil {
		t.Fatalf("unmarshal JSON-LD: %v (raw=%s)", err, match[1])
	}
	if payload.Context != "https://schema.org" || len(payload.Graph) == 0 {
		t.Fatalf("unexpected JSON-LD envelope: %+v", payload)
	}
	return payload.Graph
}

func findGraphNode(t *testing.T, graph []map[string]any, nodeType string) map[string]any {
	t.Helper()
	for _, node := range graph {
		if node["@type"] == nodeType {
			return node
		}
	}
	t.Fatalf("missing JSON-LD @type=%q in graph %+v", nodeType, graph)
	return nil
}
