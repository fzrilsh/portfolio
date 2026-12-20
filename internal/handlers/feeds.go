package handlers

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
)

type xmlURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []xmlURLItem `xml:"url"`
}

type xmlURLItem struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

// Sitemap serves GET /sitemap.xml dynamically from PostgreSQL.
func (a *App) Sitemap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	posts, _, err := a.store.ListPosts(ctx, models.PostFilter{OnlyPublic: true})
	if err != nil {
		http.Error(w, "failed to load posts", http.StatusInternalServerError)
		return
	}
	projects, err := a.store.ListProjects(ctx, "", false, 0)
	if err != nil {
		http.Error(w, "failed to load projects", http.StatusInternalServerError)
		return
	}
	tags, err := a.store.ListPublicTags(ctx)
	if err != nil {
		http.Error(w, "failed to load tags", http.StatusInternalServerError)
		return
	}

	items := []xmlURLItem{
		{Loc: view.AbsURL(a.cfg.SiteURL, "/"), ChangeFreq: "weekly", Priority: "1.0"},
		{Loc: view.AbsURL(a.cfg.SiteURL, "/about"), ChangeFreq: "monthly", Priority: "0.8"},
		{Loc: view.AbsURL(a.cfg.SiteURL, "/projects"), ChangeFreq: "weekly", Priority: "0.9"},
		{Loc: view.AbsURL(a.cfg.SiteURL, "/blog"), ChangeFreq: "daily", Priority: "0.9"},
	}

	for _, pr := range projects {
		u := xmlURLItem{
			Loc:        view.AbsURL(a.cfg.SiteURL, "/projects/"+url.PathEscape(pr.Slug)),
			ChangeFreq: "monthly",
			Priority:   "0.7",
		}
		if !pr.UpdatedAt.IsZero() {
			u.LastMod = pr.UpdatedAt.UTC().Format("2006-01-02")
		}
		items = append(items, u)
	}
	for _, p := range posts {
		lastmod := p.UpdatedAt
		if lastmod.IsZero() {
			lastmod = p.PublishedAt
		}
		u := xmlURLItem{
			Loc:        view.AbsURL(a.cfg.SiteURL, "/blog/"+url.PathEscape(p.Slug)),
			ChangeFreq: "weekly",
			Priority:   "0.8",
		}
		if !lastmod.IsZero() {
			u.LastMod = lastmod.UTC().Format("2006-01-02")
		}
		items = append(items, u)
	}
	for _, t := range tags {
		items = append(items, xmlURLItem{
			Loc:        view.AbsURL(a.cfg.SiteURL, "/blog/tags/"+url.PathEscape(t.Name)),
			ChangeFreq: "weekly",
			Priority:   "0.5",
		})
	}

	doc := xmlURLSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  items,
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(doc)
}

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	AtomNS  string     `xml:"xmlns:atom,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	Language      string    `xml:"language"`
	LastBuildDate string    `xml:"lastBuildDate,omitempty"`
	AtomLink      rssAtom   `xml:"atom:link"`
	Items         []rssItem `xml:"item"`
}

type rssAtom struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	GUID        string   `xml:"guid"`
	PubDate     string   `xml:"pubDate,omitempty"`
	Description string   `xml:"description"`
	Categories  []string `xml:"category,omitempty"`
}

// RSS serves GET /rss.xml as a valid RSS 2.0 feed of published posts.
func (a *App) RSS(w http.ResponseWriter, r *http.Request) {
	posts, _, err := a.store.ListPosts(r.Context(), models.PostFilter{
		OnlyPublic: true,
		Limit:      25,
	})
	if err != nil {
		http.Error(w, "failed to load posts", http.StatusInternalServerError)
		return
	}

	items := make([]rssItem, 0, len(posts))
	var newest time.Time
	for _, p := range posts {
		pub := p.PublishedAt
		if pub.IsZero() {
			pub = p.CreatedAt
		}
		if pub.After(newest) {
			newest = pub
		}
		link := view.AbsURL(a.cfg.SiteURL, "/blog/"+url.PathEscape(p.Slug))
		items = append(items, rssItem{
			Title:       p.Title,
			Link:        link,
			GUID:        link,
			PubDate:     pub.UTC().Format(time.RFC1123Z),
			Description: postExcerpt(p),
			Categories:  p.Tags,
		})
	}
	if newest.IsZero() {
		newest = time.Now().UTC()
	}

	profile := a.profiles.Get(r.Context())
	feed := rssFeed{
		Version: "2.0",
		AtomNS:  "http://www.w3.org/2005/Atom",
		Channel: rssChannel{
			Title:         profile.Name + " - Blog",
			Link:          view.AbsURL(a.cfg.SiteURL, "/blog"),
			Description:   "Articles on Go, Laravel, React, system architecture, and software engineering by " + profile.Name + ".",
			Language:      "en-us",
			LastBuildDate: newest.UTC().Format(time.RFC1123Z),
			AtomLink: rssAtom{
				Href: view.AbsURL(a.cfg.SiteURL, "/rss.xml"),
				Rel:  "self",
				Type: "application/rss+xml",
			},
			Items: items,
		},
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(feed)
}

// Robots serves GET /robots.txt.
func (a *App) Robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, "User-agent: *\nAllow: /\nDisallow: /admin\n\nSitemap: %s/sitemap.xml\n", a.cfg.SiteURL)
}

// Healthz checks DB connectivity and returns JSON status.
func (a *App) Healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := a.store.Ping(r.Context()); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "error", "error": "database unavailable"})
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// ServeUpload safely serves uploaded files from UPLOADS_DIR without path traversal.
func (a *App) ServeUpload(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/uploads/")
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, `\`) || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	clean := filepath.Base(name)
	if clean != name {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(a.cfg.UploadsDir, clean)
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=2592000")
	http.ServeFile(w, r, full)
}

const customCVFilename = "curriculum-vitae.pdf"

// ServeCV serves GET /curriculum-vitae.pdf, preferring a custom uploaded PDF in
// UPLOADS_DIR and falling back to the embedded static PDF.
func (a *App) ServeCV(w http.ResponseWriter, r *http.Request) {
	customPath := filepath.Join(a.cfg.UploadsDir, customCVFilename)
	if info, err := os.Stat(customPath); err == nil && !info.IsDir() {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "public, max-age=60")
		http.ServeFile(w, r, customPath)
		return
	}
	if a.staticFS != nil {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "public, max-age=60")
		http.ServeFileFS(w, r, a.staticFS, "static/"+customCVFilename)
		return
	}
	http.NotFound(w, r)
}
