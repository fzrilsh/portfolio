package markdown

import (
	"strings"
	"testing"
	"time"
)

func TestRenderGFMAndTOC(t *testing.T) {
	eng := New()
	src := "# Title\n\n## Why API Design Matters\n\nSome `inline` **bold** text and ~~strike~~.\n\n### Resource Naming\n\n```go\npackage main\nfunc main() {}\n```\n\n| Col1 | Col2 |\n| --- | --- |\n| A | B |\n"

	res, err := eng.Render(src)
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	html := string(res.HTML)
	if !strings.Contains(html, `<h2 id="why-api-design-matters">`) {
		t.Fatalf("expected auto heading ID, got:\n%s", html)
	}
	if !strings.Contains(html, `<table>`) || !strings.Contains(html, `<del>strike</del>`) {
		t.Fatalf("expected GFM table and strikethrough, got:\n%s", html)
	}
	if !strings.Contains(html, `class="chroma"`) {
		t.Fatalf("expected chroma syntax highlight wrapper, got:\n%s", html)
	}
	if len(res.TOC) != 2 {
		t.Fatalf("expected 2 TOC entries (H2+H3), got %d: %+v", len(res.TOC), res.TOC)
	}
	if res.TOC[0].Level != 2 || res.TOC[0].ID != "why-api-design-matters" || res.TOC[1].Level != 3 {
		t.Fatalf("unexpected TOC: %+v", res.TOC)
	}
	if res.ReadingTime < 1 {
		t.Fatalf("expected reading time >= 1, got %d", res.ReadingTime)
	}
}

func TestRenderCachedAndInvalidate(t *testing.T) {
	eng := New()
	ts := time.Unix(1700000000, 0)
	r1, err := eng.RenderCached(42, ts, "## Hello")
	if err != nil {
		t.Fatal(err)
	}
	// Passing different source with the SAME (id, updatedAt) must return cached output.
	r2, err := eng.RenderCached(42, ts, "## Different")
	if err != nil {
		t.Fatal(err)
	}
	if r1.HTML != r2.HTML {
		t.Fatalf("expected cache hit, got %q vs %q", r1.HTML, r2.HTML)
	}

	// Newer updatedAt or Invalidate forces re-render.
	eng.Invalidate(42)
	r3, err := eng.RenderCached(42, ts, "## Fresh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(r3.HTML), "Fresh") {
		t.Fatalf("expected invalidated cache to re-render, got %s", r3.HTML)
	}
}

func TestGenerateExcerpt(t *testing.T) {
	md := "## Heading\n\nThis is a **markdown** paragraph with a [link](https://example.com) and `code` that exceeds a short limit so truncation happens cleanly."
	ex := GenerateExcerpt(md, 60)
	if strings.Contains(ex, "**") || strings.Contains(ex, "https://") || strings.Contains(ex, "##") {
		t.Fatalf("excerpt contains raw markdown syntax: %q", ex)
	}
	if !strings.HasSuffix(ex, "...") || len([]rune(ex)) > 63 {
		t.Fatalf("unexpected excerpt length/format: %q", ex)
	}
}
