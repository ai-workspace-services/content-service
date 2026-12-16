package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncKnowledge(t *testing.T) {
	repo := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := writeFile(repo, name, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.org"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2026-01-12T09:00:00Z", "GIT_COMMITTER_DATE=2026-01-12T09:00:00Z")
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, data)
		}
	}

	const history = "content/00-global/essays/2025-Historical-Note.md"
	const zh = "content/02-iac-devops/2026-02-03-Paired.zh.md"
	const en = "content/02-iac-devops/2026-02-03-Paired.en.md"
	const summaryPost = "content/02-iac-devops/2026-02-04-Summary-Metadata.en.md"
	write("LICENSE", "Fixture license")
	write(history, "# 历史笔记\n\n这是一篇没有页头的历史文章。\n")
	write(zh, "# 构建与发布\n\n工程交付记录。\n")
	write(en, "---\ntitle: Release notes\nauthor: Original Author\ndescription: Notes on CI: a legacy colon\ntags: [ci, delivery]\n---\n\nText.\n\n![Cover](/assets/images/cover.png)\n\n[中文](2026-02-03-Paired.zh.md#step)\n\n![Diagram](diagram.svg)\n")
	write(summaryPost, "---\ntitle: Summary Post\nsummary: Explicit summary metadata\npublishedAt: 2026-02-04\nupdatedAt: 2026-02-10\nauthor: \"  \"\n---\n\nBody text.\n")
	write("assets/images/cover.png", "image")
	write("content/02-iac-devops/diagram.svg", "<svg/>")
	write("content/website/ignored.md", "# Do not export\n")
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "fixture")
	out := filepath.Join(t.TempDir(), "generated")

	report, err := syncKnowledge(repo, out)
	if err != nil {
		t.Fatal(err)
	}
	if report.Articles["zh"] != 2 || report.Articles["en"] != 2 || report.Pairs != 1 || report.Assets != 2 {
		t.Fatalf("unexpected counts: %+v", report)
	}
	if len(report.Unresolved) != 0 || report.Pages["content/website/ignored.md"] != "" {
		t.Fatalf("unexpected output: %+v", report)
	}
	if got := report.Pages[en]; got != "/blogs/02-iac-devops/2026-02-03-Paired.en/" {
		t.Fatalf("English canonical must match the Go slug: %s", got)
	}
	if target := report.Legacy["/blogs/02-iac-devops/2026-02-03-Paired/"]; target != report.Pages[zh] {
		t.Fatalf("Suffix-free alias: got %s, want %s", target, report.Pages[zh])
	}

	read := func(name string, expected ...string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range expected {
			if !strings.Contains(string(raw), value) {
				t.Errorf("%s is missing %q", name, value)
			}
		}
	}
	read("content/00-global/essays/article-2025-Historical-Note.zh.md", "title: 历史笔记", "source_year: \"2025\"", "2026-01-12T09:00:00Z", "这是一篇没有页头的历史文章。")
	read("content/02-iac-devops/article-2026-02-03-Paired.en.md", "type: blog", "date: \"2026-02-03\"", "Original Author", "Notes on CI: a legacy colon", "IaC & DevOps", "translationKey: 02-iac-devops/2026-02-03-Paired", "/blogs/media/assets/images/cover.png", "/blogs/media/content/02-iac-devops/diagram.svg", "/blogs/02-iac-devops/2026-02-03-Paired.zh/#step")
	read("content/02-iac-devops/article-2026-02-03-Paired.zh.md", "IaC 与 DevOps", "translationKey: 02-iac-devops/2026-02-03-Paired")
	read("content/02-iac-devops/article-2026-02-04-Summary-Metadata.en.md", "description: Explicit summary metadata", "date: \"2026-02-04\"", "lastmod: \"2026-02-10\"")
	summaryRaw, err := os.ReadFile(filepath.Join(out, "content/02-iac-devops/article-2026-02-04-Summary-Metadata.en.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(summaryRaw), "\nauthor:") {
		t.Fatalf("blank author should not be written to frontmatter: %s", summaryRaw)
	}
	read("content/_index.zh.md", "seo_title: 工程博客与技术发布 | XWork Technologies")
	read("content/_index.en.md", "seo_title: Engineering Blog & Releases | XWork Technologies")
	for _, col := range columns {
		for _, lang := range []string{"zh", "en"} {
			read("content/"+col.key+"/_index."+lang+".md", col.title.forLang(lang))
		}
	}
	read("static/media/assets/images/cover.png", "image")
}

func TestRewriteLinksPreservesCodeAndSourceNotes(t *testing.T) {
	body := "![cover](old.png)\n\n`![example](old.png)`\n\n```markdown\n![example](old.png)\n```\n\n[1]: 源注释，《[参考](https://example.org)》\n"
	result := string(rewriteLinks([]byte(body), func(destination string) string {
		if destination == "old.png" {
			return "/blogs/media/cover.png"
		}
		return destination
	}))
	if !strings.HasPrefix(result, "![cover](/blogs/media/cover.png)") ||
		strings.Count(result, "![example](old.png)") != 2 ||
		!strings.Contains(result, "[1]: 源注释，《[参考](https://example.org)》") {
		t.Fatalf("unexpected rewrite: %q", result)
	}
}

func TestImportedHTMLStaysPassive(t *testing.T) {
	testCases := []struct {
		body string
		safe bool
	}{
		{"<b>Bold</b><br>Text", true},
		{"```html\n<script>example()</script>\n```", true},
		{"<script>example()</script>", false},
		{"<img src=\"image.png\" onerror=\"example()\">", false},
		{"<a href=\"jav&#x61;script:example()\">Link</a>", false},
		{"{{< custom >}}", false},
	}
	for _, test := range testCases {
		if err := validateSourceHTML([]byte(test.body)); (err == nil) != test.safe {
			t.Errorf("%q, expected safe=%t, got %v", test.body, test.safe, err)
		}
	}
}
