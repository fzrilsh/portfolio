package view

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Renderer parses and executes Go html/templates from an fs.FS (web.TemplatesFS).
type Renderer struct {
	pages map[string]*template.Template
	admin map[string]*template.Template
}

// NewRenderer loads layouts, optional partials, pages, and admin templates from fsys.
// fsys is expected to have a "templates/" root (as embedded by web.TemplatesFS).
func NewRenderer(fsys fs.FS, siteURL, assetVersion string) (*Renderer, error) {
	funcs := Funcs(siteURL, assetVersion)

	partials, err := fs.Glob(fsys, "templates/partials/*.html")
	if err != nil {
		return nil, fmt.Errorf("glob partials: %w", err)
	}

	r := &Renderer{
		pages: make(map[string]*template.Template),
		admin: make(map[string]*template.Template),
	}

	pageFiles, err := fs.Glob(fsys, "templates/pages/*.html")
	if err != nil {
		return nil, fmt.Errorf("glob pages: %w", err)
	}
	for _, pf := range pageFiles {
		files := append([]string{"templates/layouts/base.html"}, partials...)
		files = append(files, pf)
		tmpl, err := template.New(path.Base(pf)).Funcs(funcs).ParseFS(fsys, files...)
		if err != nil {
			return nil, fmt.Errorf("parse page %s: %w", pf, err)
		}
		key := "pages/" + path.Base(pf)
		r.pages[key] = tmpl
	}

	adminFiles, err := fs.Glob(fsys, "templates/admin/*.html")
	if err != nil {
		return nil, fmt.Errorf("glob admin: %w", err)
	}
	for _, af := range adminFiles {
		files := append([]string{"templates/layouts/admin.html"}, partials...)
		files = append(files, af)
		tmpl, err := template.New(path.Base(af)).Funcs(funcs).ParseFS(fsys, files...)
		if err != nil {
			return nil, fmt.Errorf("parse admin %s: %w", af, err)
		}
		key := "admin/" + path.Base(af)
		r.admin[key] = tmpl
	}

	return r, nil
}

// Render executes a template ("pages/home.html" or "admin/dashboard.html") into a buffer
// first so template execution errors don't leak half-written HTML, then writes status + HTML.
func (r *Renderer) Render(w http.ResponseWriter, status int, name string, data any) error {
	var tmpl *template.Template
	var execName string
	if strings.HasPrefix(name, "admin/") {
		tmpl = r.admin[name]
		execName = "admin"
	} else {
		tmpl = r.pages[name]
		execName = "base"
	}
	if tmpl == nil {
		return fmt.Errorf("template %q not found", name)
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, execName, data); err != nil {
		return fmt.Errorf("execute %s (%s): %w", name, execName, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}
