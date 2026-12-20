// Package markdown renders Markdown to syntax-highlighted HTML, extracts
// H2/H3 Table of Contents entries, computes reading time, generates clean
// plain-text excerpts, and caches rendered post HTML in memory.
package markdown

import (
	"bytes"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"

	"github.com/fzrilsh/portfolio/internal/view"
)

// RenderResult holds the rendered HTML and extracted metadata for a Markdown document.
type RenderResult struct {
	HTML        template.HTML
	TOC         []view.TOCItem
	ReadingTime int
	PlainText   string
}

type cacheKey struct {
	id        int64
	updatedAt int64
}

// Engine renders and caches Markdown documents.
type Engine struct {
	md    goldmark.Markdown
	mu    sync.RWMutex
	cache map[cacheKey]RenderResult
}

// New creates a configured Goldmark engine with GFM, auto heading IDs,
// and Chroma CSS-class syntax highlighting.
func New() *Engine {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			highlighting.NewHighlighting(
				highlighting.WithStyle("github-dark"),
				highlighting.WithFormatOptions(
					chromahtml.WithClasses(true),
					chromahtml.WithLineNumbers(false),
				),
			),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(),
		),
	)
	return &Engine{
		md:    md,
		cache: make(map[cacheKey]RenderResult),
	}
}

// ChromaCSS returns the CSS rules for the github-dark Chroma theme using classes.
func ChromaCSS() (string, error) {
	style := styles.Get("github-dark")
	if style == nil {
		style = styles.Fallback
	}
	f := chromahtml.New(chromahtml.WithClasses(true))
	var buf bytes.Buffer
	if err := f.WriteCSS(&buf, style); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Render parses and renders Markdown without caching (for live previews and tests).
func (e *Engine) Render(src string) (RenderResult, error) {
	source := []byte(src)
	pctx := parser.NewContext()
	doc := e.md.Parser().Parse(text.NewReader(source), parser.WithContext(pctx))

	toc := extractTOC(doc, source)
	var buf bytes.Buffer
	if err := e.md.Renderer().Render(&buf, source, doc); err != nil {
		return RenderResult{}, fmt.Errorf("render markdown: %w", err)
	}

	plain := stripPlainText(src)
	return RenderResult{
		HTML:        template.HTML(buf.String()), //nolint:gosec // intentional rendered markdown HTML
		TOC:         toc,
		ReadingTime: ReadingTime(plain),
		PlainText:   plain,
	}, nil
}

// RenderCached returns cached HTML for (id, updatedAt) or renders and caches it.
func (e *Engine) RenderCached(id int64, updatedAt time.Time, src string) (RenderResult, error) {
	key := cacheKey{id: id, updatedAt: updatedAt.UnixNano()}
	e.mu.RLock()
	if res, ok := e.cache[key]; ok {
		e.mu.RUnlock()
		return res, nil
	}
	e.mu.RUnlock()

	res, err := e.Render(src)
	if err != nil {
		return RenderResult{}, err
	}

	e.mu.Lock()
	// Evict stale versions for the same id to keep memory tiny.
	for k := range e.cache {
		if k.id == id && k.updatedAt != key.updatedAt {
			delete(e.cache, k)
		}
	}
	e.cache[key] = res
	e.mu.Unlock()
	return res, nil
}

// Invalidate removes all cached entries for the given ID.
func (e *Engine) Invalidate(id int64) {
	e.mu.Lock()
	for k := range e.cache {
		if k.id == id {
			delete(e.cache, k)
		}
	}
	e.mu.Unlock()
}

func extractTOC(doc ast.Node, source []byte) []view.TOCItem {
	var toc []view.TOCItem
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok || (h.Level != 2 && h.Level != 3) {
			return ast.WalkContinue, nil
		}
		idVal, ok := h.AttributeString("id")
		if !ok {
			return ast.WalkContinue, nil
		}
		var idStr string
		switch v := idVal.(type) {
		case []byte:
			idStr = string(v)
		case string:
			idStr = v
		}
		if idStr == "" {
			return ast.WalkContinue, nil
		}
		textVal := strings.TrimSpace(extractNodeText(h, source))
		if textVal != "" {
			toc = append(toc, view.TOCItem{
				ID:    idStr,
				Text:  textVal,
				Level: h.Level,
			})
		}
		return ast.WalkContinue, nil
	})
	return toc
}

func extractNodeText(n ast.Node, source []byte) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			b.Write(t.Segment.Value(source))
			if t.SoftLineBreak() {
				b.WriteByte(' ')
			}
		} else if c.HasChildren() {
			b.WriteString(extractNodeText(c, source))
		}
	}
	return b.String()
}

var (
	codeFenceRe  = regexp.MustCompile("(?s)```.*?```")
	inlineCodeRe = regexp.MustCompile("`([^`]*)`")
	imageRe      = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	linkRe       = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdSyntaxRe   = regexp.MustCompile(`(?m)^#{1,6}\s+|^>\s?|^[-*+]\s+|^\d+\.\s+`)
	emphRe       = regexp.MustCompile(`[*_~]+`)
	htmlTagRe    = regexp.MustCompile(`<[^>]+>`)
	wsRe         = regexp.MustCompile(`\s+`)
)

func stripPlainText(md string) string {
	s := codeFenceRe.ReplaceAllString(md, " ")
	s = imageRe.ReplaceAllString(s, "$1")
	s = linkRe.ReplaceAllString(s, "$1")
	s = inlineCodeRe.ReplaceAllString(s, "$1")
	s = htmlTagRe.ReplaceAllString(s, " ")
	s = mdSyntaxRe.ReplaceAllString(s, "")
	s = emphRe.ReplaceAllString(s, "")
	s = wsRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// ReadingTime estimates reading minutes at 200 WPM, returning at least 1.
func ReadingTime(plainOrMD string) int {
	words := len(strings.Fields(plainOrMD))
	mins := (words + 199) / 200
	if mins < 1 {
		return 1
	}
	return mins
}

// GenerateExcerpt builds a clean plain-text SEO meta description (max ~155 chars)
// from Markdown content when no explicit excerpt is supplied.
func GenerateExcerpt(contentMD string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = 155
	}
	plain := stripPlainText(contentMD)
	if plain == "" {
		return ""
	}
	if utf8.RuneCountInString(plain) <= maxLen {
		return plain
	}
	runes := []rune(plain)
	cut := string(runes[:maxLen])
	if idx := strings.LastIndex(cut, " "); idx > maxLen/2 {
		cut = cut[:idx]
	}
	return strings.TrimRight(cut, " ,.;:-") + "..."
}
