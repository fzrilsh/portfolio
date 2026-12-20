// Package handlers implements all public SSR, feed, static, and admin CMS HTTP handlers.
package handlers

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/fzrilsh/portfolio/internal/data"
	"github.com/fzrilsh/portfolio/internal/markdown"
	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
)

const (
	defaultSiteName = "Fazril Syaveral Hillaby"
	defaultOGImage  = "/static/images/me.png"
)

func marshalJSONLD(v any) template.JS {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	// template.JS inside <script type="application/ld+json"> prevents HTML escaping of quotes.
	// Escape '<' to avoid closing </script> tags in untrusted strings.
	s := strings.ReplaceAll(string(b), "</", `<\/`)
	return template.JS(s) //nolint:gosec // sanitized JSON-LD
}

func (a *App) newBase(r *http.Request, activeNav string, seo view.SEO) view.Base {
	profile := a.profiles.Get(r.Context())
	if seo.SiteName == "" {
		if profile.Name != "" {
			seo.SiteName = profile.Name
		} else {
			seo.SiteName = defaultSiteName
		}
	}
	if seo.Locale == "" {
		seo.Locale = "en_US"
	}
	if seo.TwitterCard == "" {
		seo.TwitterCard = "summary_large_image"
	}
	if seo.OGImage == "" {
		img := profile.Avatar
		if img == "" {
			img = defaultOGImage
		}
		seo.OGImage = view.AbsURL(a.cfg.SiteURL, img)
	} else {
		seo.OGImage = view.AbsURL(a.cfg.SiteURL, seo.OGImage)
	}
	if seo.OGImageAlt == "" {
		seo.OGImageAlt = seo.OGTitle
	}
	if seo.Robots == "" {
		seo.Robots = "index,follow"
	}

	b := view.Base{
		SEO:          seo,
		SiteURL:      a.cfg.SiteURL,
		CurrentPath:  r.URL.Path,
		ActiveNav:    activeNav,
		Year:         time.Now().Year(),
		AssetVersion: a.assetVersion,
		Profile:      profile,
	}
	if sess, ok := a.auth.CurrentSession(r); ok {
		b.IsAdmin = true
		b.AdminUser = sess.Username
	}
	return b
}

func personJSONLD(siteURL string, p data.Profile) template.JS {
	return marshalJSONLD(map[string]any{
		"@context":    "https://schema.org",
		"@type":       "Person",
		"name":        p.Name,
		"jobTitle":    p.Role,
		"description": p.Tagline,
		"url":         siteURL + "/",
		"image":       view.AbsURL(siteURL, p.Avatar),
		"email":       "mailto:" + p.Email,
		"sameAs":      p.SameAs(),
		"address": map[string]any{
			"@type":           "PostalAddress",
			"addressLocality": p.Location,
		},
		"alumniOf": map[string]any{
			"@type": "CollegeOrUniversity",
			"name":  "Bina Nusantara University",
		},
	})
}

func websiteJSONLD(siteURL string, p data.Profile) template.JS {
	return marshalJSONLD(map[string]any{
		"@context": "https://schema.org",
		"@type":    "WebSite",
		"name":     p.Name,
		"url":      siteURL + "/",
		"author": map[string]any{
			"@type": "Person",
			"name":  p.Name,
		},
		"potentialAction": map[string]any{
			"@type":       "SearchAction",
			"target":      siteURL + "/blog?q={search_term_string}",
			"query-input": "required name=search_term_string",
		},
	})
}

func breadcrumbJSONLD(siteURL string, crumbs []view.Breadcrumb) template.JS {
	items := make([]map[string]any, 0, len(crumbs))
	for i, c := range crumbs {
		item := map[string]any{
			"@type":    "ListItem",
			"position": i + 1,
			"name":     c.Name,
		}
		if c.URL != "" {
			item["item"] = view.AbsURL(siteURL, c.URL)
		}
		items = append(items, item)
	}
	return marshalJSONLD(map[string]any{
		"@context":        "https://schema.org",
		"@type":           "BreadcrumbList",
		"itemListElement": items,
	})
}

func blogPostingJSONLD(siteURL string, p models.Post, desc string, imgURL string, owner data.Profile) template.JS {
	canonical := view.AbsURL(siteURL, "/blog/"+url.PathEscape(p.Slug))
	pub := p.PublishedAt
	if pub.IsZero() {
		pub = p.CreatedAt
	}
	mod := p.UpdatedAt
	if mod.IsZero() {
		mod = pub
	}
	return marshalJSONLD(map[string]any{
		"@context":         "https://schema.org",
		"@type":            "BlogPosting",
		"headline":         p.Title,
		"description":      desc,
		"image":            view.AbsURL(siteURL, imgURL),
		"datePublished":    pub.UTC().Format(time.RFC3339),
		"dateModified":     mod.UTC().Format(time.RFC3339),
		"keywords":         strings.Join(p.Tags, ", "),
		"mainEntityOfPage": map[string]any{"@type": "WebPage", "@id": canonical},
		"url":              canonical,
		"author": map[string]any{
			"@type": "Person",
			"name":  owner.Name,
			"url":   siteURL + "/about",
		},
		"publisher": map[string]any{
			"@type": "Person",
			"name":  owner.Name,
			"url":   siteURL + "/",
		},
	})
}

func projectJSONLD(siteURL string, pr models.Project, owner data.Profile) template.JS {
	canonical := view.AbsURL(siteURL, "/projects/"+url.PathEscape(pr.Slug))
	img := pr.ImageURL
	if img == "" {
		img = owner.Avatar
		if img == "" {
			img = defaultOGImage
		}
	}
	doc := map[string]any{
		"@context":    "https://schema.org",
		"@type":       "CreativeWork",
		"name":        pr.Title,
		"description": pr.Summary,
		"url":         canonical,
		"image":       view.AbsURL(siteURL, img),
		"keywords":    strings.Join(pr.TechStack, ", "),
		"author": map[string]any{
			"@type": "Person",
			"name":  owner.Name,
			"url":   siteURL + "/about",
		},
	}
	if pr.RepoURL != "" {
		doc["codeRepository"] = pr.RepoURL
	}
	return marshalJSONLD(doc)
}

func postExcerpt(p models.Post) string {
	if strings.TrimSpace(p.Excerpt) != "" {
		return strings.TrimSpace(p.Excerpt)
	}
	return markdown.GenerateExcerpt(p.ContentMD, 155)
}
