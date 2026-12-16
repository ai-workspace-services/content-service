package httpapi

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"docs.svc.plus/internal/content"
)

const (
	brandCanonicalOrigin = "https://xworktech.com"
	brandOrganizationID  = "https://xworktech.com#organization"
	brandWebsiteID       = "https://xworktech.com#website"
	brandLegalName       = "XWork Technologies LLC"
)

type blogSEOContext struct {
	CanonicalOrigin string
	Robots          string
	Noindex         bool
}

type publicBlogsTemplateData struct {
	Lang         string
	Robots       string
	Title        string
	Description  string
	CanonicalURL string
	OGType       string
	OGTitle      string
	GeneratedAt  string
	Eyebrow      string
	Heading      string
	Subheading   string
	IsPost       bool
	Post         content.BlogPost
	ArticleHTML  template.HTML
	Posts        []content.BlogPost
	Categories   []content.BlogCategory
	JSONLD       template.JS
}

var publicBlogsTemplate = template.Must(template.New("public-blogs").Parse(`<!doctype html>
<html lang="{{ .Lang }}">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>{{ .Title }}</title>
    <meta name="robots" content="{{ .Robots }}">
    <meta name="description" content="{{ .Description }}">
    <link rel="canonical" href="{{ .CanonicalURL }}">
    <meta property="og:site_name" content="XWork Technologies">
    <meta property="og:type" content="{{ .OGType }}">
    <meta property="og:title" content="{{ .OGTitle }}">
    <meta property="og:description" content="{{ .Description }}">
    <meta property="og:url" content="{{ .CanonicalURL }}">
    {{ if .JSONLD }}<script type="application/ld+json">{{ .JSONLD }}</script>{{ end }}
    <style>
      :root {
        color-scheme: light;
        --bg: #f5f7f4;
        --panel: rgba(255,255,255,0.92);
        --border: rgba(14,24,19,0.10);
        --text: #14211a;
        --muted: #536258;
        --accent: #1f7a4f;
        --accent-soft: rgba(31,122,79,0.10);
        --shadow: 0 20px 48px rgba(9, 19, 13, 0.08);
      }
      * { box-sizing: border-box; }
      body {
        margin: 0;
        font-family: ui-serif, Georgia, Cambria, "Times New Roman", Times, serif;
        background:
          radial-gradient(circle at top left, rgba(166, 214, 190, 0.28), transparent 28rem),
          linear-gradient(180deg, #f9fbf8 0%, var(--bg) 100%);
        color: var(--text);
      }
      a { color: var(--accent); text-decoration: none; }
      a:hover { text-decoration: underline; }
      .shell { max-width: 1200px; margin: 0 auto; padding: 1.5rem 1.25rem 4rem; }
      .topbar {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        justify-content: space-between;
        gap: 1rem;
        margin-bottom: 1.25rem;
        padding: 0.85rem 1.25rem;
        background: var(--panel);
        border: 1px solid var(--border);
        border-radius: 1rem;
        font-family: ui-sans-serif, system-ui, sans-serif;
      }
      .brand {
        font-weight: 700;
        letter-spacing: -0.02em;
        color: var(--text);
      }
      .topnav {
        display: flex;
        flex-wrap: wrap;
        gap: 1rem;
        font-size: 0.92rem;
      }
      .topnav a.active {
        font-weight: 700;
        text-decoration: underline;
      }
      .hero, .panel {
        background: var(--panel);
        border: 1px solid var(--border);
        border-radius: 1.25rem;
        box-shadow: var(--shadow);
      }
      .hero { padding: 2rem; margin-bottom: 1.5rem; }
      .eyebrow {
        margin: 0 0 0.75rem;
        font-family: ui-sans-serif, system-ui, sans-serif;
        font-size: 0.75rem;
        font-weight: 700;
        letter-spacing: 0.18em;
        text-transform: uppercase;
        color: var(--muted);
      }
      h1 {
        margin: 0;
        font-size: clamp(2rem, 5vw, 3.25rem);
        line-height: 1.05;
        letter-spacing: -0.04em;
      }
      .subheading {
        margin: 1rem 0 0;
        max-width: 54rem;
        font-family: ui-sans-serif, system-ui, sans-serif;
        font-size: 1rem;
        line-height: 1.7;
        color: var(--muted);
      }
      .meta-row {
        display: flex;
        flex-wrap: wrap;
        gap: 0.75rem;
        margin-top: 0.9rem;
        font-family: ui-sans-serif, system-ui, sans-serif;
        font-size: 0.88rem;
        color: var(--muted);
      }
      .badge {
        display: inline-block;
        padding: 0.2rem 0.55rem;
        border-radius: 999px;
        background: var(--accent-soft);
        color: var(--accent);
        font-family: ui-sans-serif, system-ui, sans-serif;
        font-size: 0.78rem;
        font-weight: 600;
      }
      .post-grid {
        display: grid;
        gap: 1rem;
        grid-template-columns: repeat(auto-fit, minmax(18rem, 1fr));
      }
      .card {
        display: flex;
        flex-direction: column;
        justify-content: space-between;
        padding: 1.2rem;
        border: 1px solid var(--border);
        border-radius: 1rem;
        background: rgba(255,255,255,0.92);
      }
      .card:hover {
        border-color: rgba(31,122,79,0.28);
        background: #fff;
        text-decoration: none;
      }
      .card h2 {
        margin: 0.5rem 0 0.45rem;
        font-size: 1.18rem;
        line-height: 1.35;
        color: var(--text);
      }
      .card p {
        margin: 0;
        font-family: ui-sans-serif, system-ui, sans-serif;
        color: var(--muted);
        line-height: 1.6;
        font-size: 0.94rem;
      }
      .layout {
        display: grid;
        gap: 1.5rem;
        grid-template-columns: minmax(0, 1fr);
      }
      .layout article, .layout aside { min-width: 0; }
      .panel { padding: 1.5rem; }
      .breadcrumbs {
        display: flex;
        flex-wrap: wrap;
        gap: 0.6rem;
        font-family: ui-sans-serif, system-ui, sans-serif;
        font-size: 0.9rem;
        color: var(--muted);
        margin-bottom: 1rem;
      }
      .breadcrumbs span::after {
        content: "›";
        margin-left: 0.6rem;
        color: rgba(83,98,88,0.5);
      }
      .breadcrumbs span:last-child::after { content: ""; margin: 0; }
      .prose { font-size: 1rem; line-height: 1.8; }
      .prose h1, .prose h2, .prose h3 { line-height: 1.2; letter-spacing: -0.04em; }
      .prose img { max-width: 100%; border-radius: 0.9rem; }
      .prose pre {
        overflow: auto;
        padding: 1rem;
        border-radius: 1rem;
        background: #0f1f18;
        color: #edf7f0;
      }
      .prose code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
      .sidebar-title {
        margin: 0 0 0.9rem;
        font-family: ui-sans-serif, system-ui, sans-serif;
        font-size: 0.78rem;
        font-weight: 700;
        letter-spacing: 0.14em;
        text-transform: uppercase;
        color: var(--muted);
      }
      .toc {
        display: grid;
        gap: 0.6rem;
      }
      .toc a {
        display: block;
        padding: 0.7rem 0.85rem;
        border-radius: 0.85rem;
        background: rgba(31,122,79,0.05);
        font-family: ui-sans-serif, system-ui, sans-serif;
        color: var(--text);
      }
      .toc a:hover {
        background: var(--accent-soft);
        text-decoration: none;
      }
      footer {
        margin-top: 1.5rem;
        font-family: ui-sans-serif, system-ui, sans-serif;
        font-size: 0.9rem;
        color: var(--muted);
      }
      @media (min-width: 980px) {
        .layout {
          grid-template-columns: minmax(0, 1fr) 18rem;
        }
      }
    </style>
  </head>
  <body>
    <div class="shell">
      <header class="topbar">
        <a class="brand" href="/">XWorkTech</a>
        <nav class="topnav" aria-label="Primary">
          <a href="/">Home</a>
          <a href="/docs">Docs</a>
          <a href="/blogs" class="active">Blog</a>
          <a href="https://console.svc.plus/panel">Console</a>
        </nav>
      </header>
      <section class="hero">
        <p class="eyebrow">{{ .Eyebrow }}</p>
        <h1>{{ .Heading }}</h1>
        <p class="subheading">{{ .Subheading }}</p>
        {{ if .IsPost }}
        <div class="meta-row">
          {{ if .Post.Category }}<span class="badge">{{ .Post.Category.Label }}</span>{{ end }}
          {{ if .Post.Author }}<span>By {{ .Post.Author }}</span>{{ end }}
          {{ if .Post.Date }}<span>{{ .Post.Date }}</span>{{ end }}
          {{ range .Post.Tags }}<span class="badge">#{{ . }}</span>{{ end }}
        </div>
        {{ end }}
      </section>
      {{ if .IsPost }}
      <div class="layout">
        <article class="panel">
          <nav class="breadcrumbs" aria-label="Breadcrumb">
            <span><a href="/">Home</a></span>
            <span><a href="/blogs">Blog</a></span>
            <span>{{ .Post.Title }}</span>
          </nav>
          <div class="prose">{{ .ArticleHTML }}</div>
        </article>
        <aside class="panel">
          {{ if .Post.TOC }}
          <p class="sidebar-title">On this page</p>
          <nav class="toc">
            {{ range .Post.TOC }}
            <a href="#{{ .Anchor }}">{{ .Title }}</a>
            {{ end }}
          </nav>
          {{ end }}
          <p class="sidebar-title" style="{{ if .Post.TOC }}margin-top: 1.25rem;{{ end }}">Explore</p>
          <nav class="toc">
            <a href="/blogs">All blog posts</a>
            <a href="/docs">Documentation</a>
          </nav>
        </aside>
      </div>
      {{ else }}
      <section class="panel">
        <p class="sidebar-title">Latest articles ({{ len .Posts }})</p>
        <div class="post-grid">
          {{ range .Posts }}
          <a class="card" href="/blogs/{{ .Slug }}">
            <div>
              {{ if .Category }}<span class="badge">{{ .Category.Label }}</span>{{ end }}
              <h2>{{ .Title }}</h2>
              <p>{{ .Excerpt }}</p>
            </div>
            <div class="meta-row" style="margin-top: 0.9rem;">
              {{ if .Author }}<span>{{ .Author }}</span>{{ end }}
              {{ if .Date }}<span>{{ .Date }}</span>{{ end }}
            </div>
          </a>
          {{ end }}
        </div>
      </section>
      {{ end }}
      <footer>XWorkTech Blog · Generated {{ .GeneratedAt }}</footer>
    </div>
  </body>
</html>`))

func resolveBlogSEOContext(baseURL string) blogSEOContext {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return blogSEOContext{CanonicalOrigin: brandCanonicalOrigin, Robots: "index, follow"}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return blogSEOContext{CanonicalOrigin: brandCanonicalOrigin, Robots: "index, follow"}
	}
	host := strings.ToLower(parsed.Hostname())
	noindex := host == "console.svc.plus" ||
		(strings.HasSuffix(host, ".svc.plus") && host != "svc.plus" && host != "www.svc.plus" && host != "xconnect.svc.plus")
	if host == "" || host == "xworktech.com" || host == "www.xworktech.com" || noindex {
		robots := "index, follow"
		if noindex {
			robots = "noindex, nofollow"
		}
		return blogSEOContext{
			CanonicalOrigin: brandCanonicalOrigin,
			Robots:          robots,
			Noindex:         noindex,
		}
	}
	return blogSEOContext{
		CanonicalOrigin: trimmed,
		Robots:          "index, follow",
	}
}

func RenderPublicBlogList(snapshot *content.Snapshot, baseURL, lang string) ([]byte, error) {
	return renderPublicBlogListAtPath(snapshot, baseURL, lang, "/blogs")
}

func renderPublicBlogListAtPath(snapshot *content.Snapshot, baseURL, lang, routePath string) ([]byte, error) {
	posts := filterPublicBlogPosts(snapshot, lang)
	var categories []content.BlogCategory
	if snapshot != nil {
		categories = snapshot.BlogCategories
	}
	seo := resolveBlogSEOContext(baseURL)
	htmlLang := "zh"
	inLanguage := "zh-CN"
	title := "工程博客与技术发布 | XWork Technologies"
	heading := "工程博客与技术发布"
	description := "来自 XWork Technologies 的工程实践、技术发布与架构观察，涵盖云基础设施、平台工程、安全与数据智能。"
	homeLabel := "首页"
	blogLabel := "工程博客"
	if lang == "en" {
		htmlLang = "en"
		inLanguage = "en-US"
		title = "Engineering Blog & Releases | XWork Technologies"
		heading = "Engineering Blog & Releases"
		description = "Engineering notes, release announcements, and AI workspace guides from XWork Technologies."
		homeLabel = "Home"
		blogLabel = "Engineering Blog"
	}
	canonical := seo.CanonicalOrigin + routePath
	homeURL := seo.CanonicalOrigin + "/"
	return executePublicBlogsTemplate(publicBlogsTemplateData{
		Lang:         htmlLang,
		Robots:       seo.Robots,
		Title:        title,
		Description:  description,
		CanonicalURL: canonical,
		OGType:       "website",
		OGTitle:      title,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Eyebrow:      "XWork Technologies Blog",
		Heading:      heading,
		Subheading:   description,
		IsPost:       false,
		Posts:        posts,
		Categories:   categories,
		JSONLD: marshalJSONLD(map[string]any{
			"@context": "https://schema.org",
			"@graph": []map[string]any{
				{
					"@type":       "CollectionPage",
					"@id":         canonical + "#webpage",
					"url":         canonical,
					"name":        title,
					"description": description,
					"inLanguage":  inLanguage,
					"isPartOf":    map[string]any{"@id": brandWebsiteID},
					"publisher":   map[string]any{"@id": brandOrganizationID},
				},
				{
					"@type": "BreadcrumbList",
					"itemListElement": []map[string]any{
						{"@type": "ListItem", "position": 1, "name": homeLabel, "item": homeURL},
						{"@type": "ListItem", "position": 2, "name": blogLabel, "item": canonical},
					},
				},
			},
		}),
	})
}

func RenderPublicBlogPost(snapshot *content.Snapshot, post content.BlogPost, baseURL string) ([]byte, error) {
	seo := resolveBlogSEOContext(baseURL)
	canonical := seo.CanonicalOrigin + "/blogs/" + post.Slug
	homeURL := seo.CanonicalOrigin + "/"
	blogsURL := seo.CanonicalOrigin + "/blogs"
	htmlLang := "zh"
	inLanguage := "zh-CN"
	homeLabel := "首页"
	blogLabel := "工程博客"
	if post.Language == "en" {
		htmlLang = "en"
		inLanguage = "en-US"
		homeLabel = "Home"
		blogLabel = "Engineering Blog"
	}
	author := map[string]any{
		"@type": "Organization",
		"@id":   brandOrganizationID,
		"name":  brandLegalName,
	}
	if name := strings.TrimSpace(post.Author); name != "" {
		author = map[string]any{
			"@type": "Person",
			"name":  name,
		}
	}
	posting := map[string]any{
		"@type":            "BlogPosting",
		"@id":              canonical + "#article",
		"headline":         post.Title,
		"description":      post.Excerpt,
		"url":              canonical,
		"mainEntityOfPage": map[string]any{"@type": "WebPage", "@id": canonical},
		"inLanguage":       inLanguage,
		"author":           author,
		"publisher":        map[string]any{"@id": brandOrganizationID},
	}
	if post.Date != "" {
		posting["datePublished"] = post.Date
	}
	if post.UpdatedAt != "" {
		posting["dateModified"] = post.UpdatedAt
	} else if post.Date != "" {
		posting["dateModified"] = post.Date
	}
	if len(post.Tags) > 0 {
		posting["keywords"] = post.Tags
	}
	if post.Category != nil && post.Category.Label != "" {
		posting["articleSection"] = post.Category.Label
	}
	breadcrumb := map[string]any{
		"@type": "BreadcrumbList",
		"itemListElement": []map[string]any{
			{"@type": "ListItem", "position": 1, "name": homeLabel, "item": homeURL},
			{"@type": "ListItem", "position": 2, "name": blogLabel, "item": blogsURL},
			{"@type": "ListItem", "position": 3, "name": post.Title, "item": canonical},
		},
	}
	return executePublicBlogsTemplate(publicBlogsTemplateData{
		Lang:         htmlLang,
		Robots:       seo.Robots,
		Title:        post.Title + " | XWork Technologies",
		Description:  post.Excerpt,
		CanonicalURL: canonical,
		OGType:       "article",
		OGTitle:      post.Title,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Eyebrow:      "XWork Technologies Blog",
		Heading:      post.Title,
		Subheading:   post.Excerpt,
		IsPost:       true,
		Post:         post,
		ArticleHTML:  template.HTML(post.HTML),
		JSONLD: marshalJSONLD(map[string]any{
			"@context": "https://schema.org",
			"@graph":   []map[string]any{posting, breadcrumb},
		}),
	})
}

func executePublicBlogsTemplate(data publicBlogsTemplateData) ([]byte, error) {
	var buf bytes.Buffer
	if err := publicBlogsTemplate.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func filterPublicBlogPosts(snapshot *content.Snapshot, lang string) []content.BlogPost {
	if snapshot == nil {
		return nil
	}
	posts := make([]content.BlogPost, 0, len(snapshot.Blogs))
	seen := make(map[string]struct{}, len(snapshot.Blogs))
	for _, post := range snapshot.Blogs {
		if lang != "" && lang != "default" && post.Language != "" && post.Language != lang {
			continue
		}
		if _, ok := seen[post.Slug]; ok {
			continue
		}
		seen[post.Slug] = struct{}{}
		posts = append(posts, post)
	}
	return posts
}

func (a *App) handlePublicBlogRedirect(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/blog")
	rest = strings.Trim(rest, "/")
	target := "/blogs"
	if rest != "" {
		target += "/" + rest
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusMovedPermanently)
}

func (a *App) handlePublicBlogs(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.Trim(strings.TrimPrefix(r.URL.Path, "/blogs"), "/")
	baseURL := requestBaseURL(r)
	seo := resolveBlogSEOContext(baseURL)
	if trimmed == "" {
		body, err := renderPublicBlogListAtPath(a.GetSnapshot(), baseURL, resolveLang(r), "/blogs")
		if err != nil {
			http.Error(w, "failed to render blog index", http.StatusInternalServerError)
			return
		}
		if seo.Noindex {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		writePublicHTML(w, http.StatusOK, body)
		return
	}

	snapshot := a.GetSnapshot()
	post, ok := resolvePublicBlogPost(snapshot, trimmed)
	if !ok && trimmed == "en" {
		body, err := renderPublicBlogListAtPath(snapshot, baseURL, "en", "/blogs/en")
		if err != nil {
			http.Error(w, "failed to render blog index", http.StatusInternalServerError)
			return
		}
		if seo.Noindex {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		writePublicHTML(w, http.StatusOK, body)
		return
	}
	if !ok {
		writePublicBlogNotFound(w)
		return
	}
	body, err := RenderPublicBlogPost(snapshot, post, baseURL)
	if err != nil {
		http.Error(w, "failed to render blog article", http.StatusInternalServerError)
		return
	}
	if seo.Noindex {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	writePublicHTML(w, http.StatusOK, body)
}

func resolvePublicBlogPost(snapshot *content.Snapshot, slug string) (content.BlogPost, bool) {
	if snapshot == nil {
		return content.BlogPost{}, false
	}
	if post, ok := snapshot.BlogsBySlug[slug]; ok {
		return post, true
	}
	for _, post := range snapshot.Blogs {
		if post.Slug == slug {
			return post, true
		}
	}
	return content.BlogPost{}, false
}

func writePublicBlogNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Served-By", "content-service-go")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Not Found | XWorkTech Blog</title></head><body><h1>404 - Article not found</h1><p><a href="/blogs">Return to XWorkTech Blog</a></p></body></html>`))
}
