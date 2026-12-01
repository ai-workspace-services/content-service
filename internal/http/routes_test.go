package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"docs.svc.plus/internal/content"
)

func newTestAppWithContent() *App {
	return &App{
		snapshot: &content.Snapshot{
			Collections: []content.DocCollection{
				{
					Slug:               "xworkmate",
					Title:              "XWorkmate Docs",
					Description:        "Guides",
					UpdatedAt:          "2026-11-30T00:00:00Z",
					DefaultVersionSlug: "start",
					Versions: []content.DocVersion{
						{
							Slug:        "start",
							Label:       "Start",
							Title:       "Getting Started",
							Description: "Quick start",
							Language:    "zh",
							UpdatedAt:   "2026-11-30T00:00:00Z",
							Markdown:    "# Start\nhello",
							Plaintext:   "Start hello",
							HTML:        "<h1>Start</h1><p>hello</p>",
							TOC:         []content.TOCItem{{Level: 1, Title: "Start", Anchor: "start"}},
						},
					},
				},
			},
			Blogs: []content.BlogPost{
				{
					Slug:       "04-infra/post-1",
					Title:      "Post One",
					Author:     "Haitao Pan",
					Date:       "2026-11-30T00:00:00Z",
					Tags:       []string{"seo"},
					Excerpt:    "Post one excerpt",
					HTML:       "<p>Full post body</p>",
					Plaintext:  "Full post body",
					TOC:        []content.TOCItem{{Level: 2, Title: "Intro", Anchor: "intro"}},
					Language:   "zh",
					SourcePath: "blogs/04-infra/post-1.md",
				},
			},
		},
	}
}

func TestHandleBlogsSummaryStripsBodyFields(t *testing.T) {
	app := newTestAppWithContent()

	recSummary := httptest.NewRecorder()
	app.handleBlogs(recSummary, httptest.NewRequest(http.MethodGet, "/api/v1/blogs?lang=default&pageSize=500&summary=1", nil))
	if recSummary.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recSummary.Code)
	}

	var summaryResp content.BlogList
	if err := json.Unmarshal(recSummary.Body.Bytes(), &summaryResp); err != nil {
		t.Fatalf("unmarshal summary response: %v", err)
	}
	if len(summaryResp.Posts) != 1 {
		t.Fatalf("expected 1 post, got %d", len(summaryResp.Posts))
	}
	got := summaryResp.Posts[0]
	if got.Slug != "04-infra/post-1" || got.Title != "Post One" || got.Date != "2026-11-30T00:00:00Z" || got.Excerpt != "Post one excerpt" {
		t.Fatalf("unexpected summary metadata: %+v", got)
	}
	if got.HTML != "" || got.Plaintext != "" || got.TOC != nil {
		t.Fatalf("expected stripped HTML/Plaintext/TOC in summary mode, got html=%q plaintext=%q toc=%v", got.HTML, got.Plaintext, got.TOC)
	}

	// Default mode without summary=1 must remain unchanged.
	recFull := httptest.NewRecorder()
	app.handleBlogs(recFull, httptest.NewRequest(http.MethodGet, "/api/v1/blogs?lang=default", nil))
	var fullResp content.BlogList
	if err := json.Unmarshal(recFull.Body.Bytes(), &fullResp); err != nil {
		t.Fatalf("unmarshal full response: %v", err)
	}
	if fullResp.Posts[0].HTML == "" || fullResp.Posts[0].Plaintext == "" || len(fullResp.Posts[0].TOC) == 0 {
		t.Fatalf("expected full body fields when summary is unset: %+v", fullResp.Posts[0])
	}
}

func TestHandleDocCollectionsSummaryStripsBodyFields(t *testing.T) {
	app := newTestAppWithContent()

	recSummary := httptest.NewRecorder()
	app.handleDocCollections(recSummary, httptest.NewRequest(http.MethodGet, "/api/v1/docs/collections?lang=zh&summary=1", nil))
	if recSummary.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recSummary.Code)
	}

	var cols []content.DocCollection
	if err := json.Unmarshal(recSummary.Body.Bytes(), &cols); err != nil {
		t.Fatalf("unmarshal collections: %v", err)
	}
	if len(cols) != 1 || len(cols[0].Versions) != 1 {
		t.Fatalf("unexpected collections: %+v", cols)
	}
	v := cols[0].Versions[0]
	if v.Slug != "start" || v.Title != "Getting Started" || v.UpdatedAt != "2026-11-30T00:00:00Z" {
		t.Fatalf("unexpected version metadata: %+v", v)
	}
	if v.HTML != "" || v.Markdown != "" || v.Plaintext != "" || v.TOC != nil {
		t.Fatalf("expected stripped HTML/Markdown/Plaintext/TOC in summary mode, got %+v", v)
	}

	// Default mode keeps full HTML.
	recFull := httptest.NewRecorder()
	app.handleDocCollections(recFull, httptest.NewRequest(http.MethodGet, "/api/v1/docs/collections?lang=zh", nil))
	var fullCols []content.DocCollection
	if err := json.Unmarshal(recFull.Body.Bytes(), &fullCols); err != nil {
		t.Fatalf("unmarshal full collections: %v", err)
	}
	if fullCols[0].Versions[0].HTML == "" {
		t.Fatal("expected full HTML when summary is unset")
	}
}
