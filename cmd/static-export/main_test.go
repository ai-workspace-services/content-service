package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportStaticSite(t *testing.T) {
	repoDir := t.TempDir()
	outDir := t.TempDir()

	writeTestFile(t, filepath.Join(repoDir, "docs", "index.md"), "# XWorkTech Docs\n\nWelcome to docs.")
	writeTestFile(t, filepath.Join(repoDir, "docs", "guide", "overview.md"), "---\ntitle: Overview\ndescription: Getting started overview.\n---\n# Overview\n\nQuick start steps.")
	writeTestFile(t, filepath.Join(repoDir, "docs", "guide", "usage", "cli.md"), "---\ntitle: CLI Usage\ndescription: Using the CLI.\n---\n# CLI Usage\n\nRun commands cleanly.")
	writeTestFile(t, filepath.Join(repoDir, "content", "00-global", "notes", "edge-migration.md"), "---\ntitle: Edge Migration\ndate: 2026-12-01\nauthor: Platform Team\n---\n# Edge Migration\n\nHello Cloudflare Pages.")

	manifest, err := exportStaticSite(repoDir, outDir, "https://xworktech.com")
	if err != nil {
		t.Fatalf("export static site: %v", err)
	}
	if manifest.DocCount != 2 || manifest.BlogCount != 1 {
		t.Fatalf("unexpected export counts: docs=%d blogs=%d", manifest.DocCount, manifest.BlogCount)
	}

	requiredFiles := []string{
		filepath.Join(outDir, "docs", "index.html"),
		filepath.Join(outDir, "docs", "index.md"),
		filepath.Join(outDir, "docs", "llms.txt"),
		filepath.Join(outDir, "docs", "sitemap.xml"),
		filepath.Join(outDir, "docs", "guide", "index.md"),
		filepath.Join(outDir, "docs", "guide", "usage", "cli", "index.md"),
		filepath.Join(outDir, "docs", "guide", "index.html"),
		filepath.Join(outDir, "docs", "guide", "overview", "index.html"),
		filepath.Join(outDir, "docs", "guide", "usage", "cli", "index.html"),
		filepath.Join(outDir, "blogs", "index.html"),
		filepath.Join(outDir, "blogs", "00-global", "notes", "edge-migration", "index.html"),
		filepath.Join(outDir, "_redirects"),
		filepath.Join(outDir, "_headers"),
		filepath.Join(outDir, "manifest.json"),
	}
	for _, f := range requiredFiles {
		raw, readErr := os.ReadFile(f)
		if readErr != nil {
			t.Fatalf("expected artifact %s: %v", f, readErr)
		}
		if len(raw) == 0 {
			t.Fatalf("artifact %s is empty", f)
		}
	}

	cliHTML, err := os.ReadFile(filepath.Join(outDir, "docs", "guide", "usage", "cli", "index.html"))
	if err != nil {
		t.Fatalf("read cli html: %v", err)
	}
	if !strings.Contains(string(cliHTML), `https://xworktech.com/docs/guide/usage/cli`) {
		t.Fatalf("expected canonical URL in exported doc HTML")
	}

	for file, value := range map[string]string{
		"docs/llms.txt":                 "https://xworktech.com/docs/guide/usage/cli/index.md",
		"docs/sitemap.xml":              "<loc>https://xworktech.com/docs/guide/usage/cli</loc>",
		"docs/index.md":                 "https://xworktech.com/docs/guide/index.md",
		"docs/guide/usage/cli/index.md": "Run commands cleanly.",
	} {
		raw, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(file)))
		if err != nil || !strings.Contains(string(raw), value) {
			t.Errorf("%s must contain %q: %v", file, value, err)
		}
	}
	if !strings.Contains(string(cliHTML), `rel="alternate" type="text/markdown" href="/docs/guide/usage/cli/index.md"`) {
		t.Error("doc HTML does not advertise its Markdown representation")
	}

	manifestRaw, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var decoded exportManifest
	if err := json.Unmarshal(manifestRaw, &decoded); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if decoded.BaseURL != "https://xworktech.com" {
		t.Fatalf("unexpected manifest baseUrl: %q", decoded.BaseURL)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}
