package render

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRenderMarkdownKeepsMermaidCodeBlockForClientRendering(t *testing.T) {
	html, _, _, _, err := RenderMarkdown("```mermaid\nflowchart LR\n  A --> B\n```")
	if err != nil {
		t.Fatalf("RenderMarkdown() error = %v", err)
	}
	if !strings.Contains(html, `class="language-mermaid"`) {
		t.Fatalf("expected Mermaid language class in rendered HTML, got %q", html)
	}
}

func TestExtractExcerptTruncatesAtRuneBoundary(t *testing.T) {
	source := "# Title\n\n" + strings.Repeat("汉", 75)
	result := ExtractExcerpt(source)
	if !utf8.ValidString(result) || result != strings.Repeat("汉", 73)+"..." {
		t.Fatalf("invalid excerpt at byte boundary: %q", result)
	}
}
