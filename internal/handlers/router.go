package handlers

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/fzrilsh/portfolio/internal/middleware"
)

// Routes builds the application http.Handler with all routes and middlewares.
func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()

	// Public SSR pages
	mux.HandleFunc("GET /{$}", a.Home)
	mux.HandleFunc("GET /about", a.About)
	mux.HandleFunc("GET /projects", a.Projects)
	mux.HandleFunc("GET /projects/{slug}", a.ProjectDetail)
	mux.HandleFunc("GET /blog", a.BlogList)
	mux.HandleFunc("GET /blog/tags/{tag}", a.TagList)
	mux.HandleFunc("GET /blog/{slug}", a.BlogPost)

	// Feeds, SEO, Health
	mux.HandleFunc("GET /sitemap.xml", a.Sitemap)
	mux.HandleFunc("GET /rss.xml", a.RSS)
	mux.HandleFunc("GET /robots.txt", a.Robots)
	mux.HandleFunc("GET /healthz", a.Healthz)

	// Embedded static files & legacy root asset paths
	if a.staticFS != nil {
		sub, err := fs.Sub(a.staticFS, "static")
		if err == nil {
			fileSrv := http.FileServer(http.FS(sub))
			mux.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("v") != "" {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "public, max-age=86400")
				}
				http.StripPrefix("/static/", fileSrv).ServeHTTP(w, r)
			})
			for _, rootFile := range []string{"/manifest.json", "/icons.svg"} {
				name := strings.TrimPrefix(rootFile, "/")
				mux.HandleFunc("GET "+rootFile, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Cache-Control", "public, max-age=86400")
					http.ServeFileFS(w, r, sub, name)
				})
			}
			mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Cache-Control", "public, max-age=86400")
				http.ServeFileFS(w, r, sub, "images/logo.png")
			})
		}
	}

	// Dynamic CV PDF (prefers custom uploaded CV in UPLOADS_DIR, falls back to embedded static)
	mux.HandleFunc("GET /curriculum-vitae.pdf", a.ServeCV)

	// Uploaded images
	mux.HandleFunc("GET /uploads/", a.ServeUpload)

	// Admin CMS
	mux.HandleFunc("GET /admin/login", a.AdminLoginGET)
	mux.HandleFunc("POST /admin/login", a.AdminLoginPOST)
	mux.HandleFunc("POST /admin/logout", a.requireAdmin(a.AdminLogout))

	mux.HandleFunc("GET /admin", a.requireAdmin(a.AdminDashboard))
	mux.HandleFunc("GET /admin/{$}", a.requireAdmin(a.AdminDashboard))
	mux.HandleFunc("GET /admin/posts", a.requireAdmin(a.AdminPosts))
	mux.HandleFunc("GET /admin/hero", a.requireAdmin(a.AdminHeroGET))
	mux.HandleFunc("POST /admin/hero", a.requireAdmin(a.AdminHeroPOST))
	mux.HandleFunc("POST /admin/hero/cv/reset", a.requireAdmin(a.AdminHeroCVReset))
	mux.HandleFunc("GET /admin/about", a.requireAdmin(a.AdminAboutGET))
	mux.HandleFunc("POST /admin/about", a.requireAdmin(a.AdminAboutPOST))
	mux.HandleFunc("GET /admin/achievements", a.requireAdmin(a.AdminAchievementsGET))
	mux.HandleFunc("POST /admin/achievements", a.requireAdmin(a.AdminAchievementsPOST))
	mux.HandleFunc("GET /admin/settings", a.requireAdmin(a.AdminSettingsGET))
	mux.HandleFunc("POST /admin/settings", a.requireAdmin(a.AdminSettingsPOST))
	mux.HandleFunc("POST /admin/settings/test-gemini", a.requireAdmin(a.AdminTestGemini))
	mux.HandleFunc("POST /admin/ai/copywrite", a.requireAdmin(a.AdminAICopywrite))
	mux.HandleFunc("GET /admin/posts/new", a.requireAdmin(a.AdminPostNewGET))
	mux.HandleFunc("POST /admin/posts/new", a.requireAdmin(a.AdminPostNewPOST))
	mux.HandleFunc("GET /admin/posts/{id}/edit", a.requireAdmin(a.AdminPostEditGET))
	mux.HandleFunc("POST /admin/posts/{id}/edit", a.requireAdmin(a.AdminPostEditPOST))
	mux.HandleFunc("POST /admin/posts/{id}/delete", a.requireAdmin(a.AdminPostDelete))

	mux.HandleFunc("POST /admin/preview", a.requireAdmin(a.AdminPreview))
	mux.HandleFunc("POST /admin/upload", a.requireAdmin(a.AdminUpload))

	mux.HandleFunc("GET /admin/projects", a.requireAdmin(a.AdminProjects))
	mux.HandleFunc("GET /admin/projects/new", a.requireAdmin(a.AdminProjectNewGET))
	mux.HandleFunc("POST /admin/projects/new", a.requireAdmin(a.AdminProjectNewPOST))
	mux.HandleFunc("GET /admin/projects/{id}/edit", a.requireAdmin(a.AdminProjectEditGET))
	mux.HandleFunc("POST /admin/projects/{id}/edit", a.requireAdmin(a.AdminProjectEditPOST))
	mux.HandleFunc("POST /admin/projects/{id}/delete", a.requireAdmin(a.AdminProjectDelete))

	// Fallback 404
	mux.HandleFunc("/", a.renderNotFound)

	return middleware.Chain(
		mux,
		middleware.Recover(),
		middleware.RequestLogger(),
		middleware.CanonicalRedirect(a.cfg.SiteURL),
		middleware.SecurityHeaders(),
		middleware.Gzip(),
	)
}
