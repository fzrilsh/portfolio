package view

import (
	"html/template"
	"strings"
	"time"
)

// Funcs returns the template FuncMap available to every template.
//
//	asset "css/app.css"        -> "/static/css/app.css?v=<version>"
//	abs "/blog"                -> "https://fazrilsh.com/blog" (absolute URLs pass through)
//	formatDate t               -> "Jan 2, 2006" ("" for zero time)
//	fmtDate t                  -> "January 2, 2006" ("" for zero time)
//	isoDate t                  -> RFC3339 ("" for zero time), for <time datetime>
//	dateInput t                -> "2006-01-02T15:04" for datetime-local inputs
//	join list ", "             -> strings.Join
//	lower s / upper s          -> case helpers
//	truncate s n               -> rune-safe truncation with "..."
//	add a b / sub a b          -> int math
//	seq n                      -> []int{1..n}
//	hasPrefix s p              -> strings.HasPrefix
//	contains list s            -> list includes s (case-insensitive)
//	isExternal url             -> true for http(s):// URLs not on SITE_URL
//	dict "k" v "k2" v2         -> map for passing to partials
//	safeHTML s                 -> template.HTML (only for trusted, server-rendered HTML)
func Funcs(siteURL, assetVersion string) template.FuncMap {
	siteURL = strings.TrimRight(siteURL, "/")
	return template.FuncMap{
		"asset": func(p string) string {
			p = strings.TrimLeft(p, "/")
			u := "/static/" + p
			if assetVersion != "" {
				u += "?v=" + assetVersion
			}
			return u
		},
		"abs": func(p string) string { return AbsURL(siteURL, p) },
		"formatDate": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Format("Jan 2, 2006")
		},
		"fmtDate": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Format("January 2, 2006")
		},
		"isoDate": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.UTC().Format(time.RFC3339)
		},
		"dateInput": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Format("2006-01-02T15:04")
		},
		"join":      func(list []string, sep string) string { return strings.Join(list, sep) },
		"lower":     strings.ToLower,
		"upper":     strings.ToUpper,
		"truncate":  Truncate,
		"add":       func(a, b int) int { return a + b },
		"sub":       func(a, b int) int { return a - b },
		"hasPrefix": strings.HasPrefix,
		"seq": func(n int) []int {
			out := make([]int, 0, n)
			for i := 1; i <= n; i++ {
				out = append(out, i)
			}
			return out
		},
		"contains": func(list []string, s string) bool {
			for _, v := range list {
				if strings.EqualFold(v, s) {
					return true
				}
			}
			return false
		},
		"isExternal": func(u string) bool {
			if !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
				return false
			}
			return !strings.HasPrefix(u, siteURL)
		},
		"dict": func(kv ...any) map[string]any {
			m := make(map[string]any, len(kv)/2)
			for i := 0; i+1 < len(kv); i += 2 {
				if k, ok := kv[i].(string); ok {
					m[k] = kv[i+1]
				}
			}
			return m
		},
		"safeHTML": func(s string) template.HTML { return template.HTML(s) }, //nolint:gosec // trusted server HTML only
	}
}

// AbsURL joins siteURL with a path; absolute URLs pass through unchanged.
func AbsURL(siteURL, p string) string {
	if p == "" {
		return siteURL + "/"
	}
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		return p
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(siteURL, "/") + p
}

// Truncate shortens s to at most n runes, appending "..." when cut.
func Truncate(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	cut := string(r[:n])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:") + "..."
}
