package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/fzrilsh/portfolio/internal/auth"
	"github.com/fzrilsh/portfolio/internal/config"
	"github.com/fzrilsh/portfolio/internal/data"
	"github.com/fzrilsh/portfolio/internal/db"
	"github.com/fzrilsh/portfolio/internal/markdown"
	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
	"github.com/fzrilsh/portfolio/web"
)

type fakeStore struct {
	posts    map[int64]models.Post
	projects map[int64]models.Project
	users    map[string]models.AdminUser
	sessions map[string]models.AdminSession
	profile  data.Profile
	settings map[string]string
	nextID   int64
	pingErr  error
}

func newFakeStore() *fakeStore {
	hash, _ := bcrypt.GenerateFromPassword([]byte("adminpass"), bcrypt.MinCost)
	now := time.Date(2026, 5, 10, 8, 0, 0, 0, time.UTC)
	fs := &fakeStore{
		posts: map[int64]models.Post{
			1: {
				ID:                 1,
				Slug:               "building-scalable-apis",
				Title:              "Building Scalable APIs with Laravel",
				Excerpt:            "Designing maintainable Laravel REST APIs with resource conventions.",
				ContentMD:          "## Why API Design Matters\n\nBuilding APIs that scale.\n\n```php\nRoute::apiResource('posts', PostController::class);\n```",
				Tags:               []string{"laravel", "api"},
				Status:             models.StatusPublished,
				ReadingTimeMinutes: 3,
				PublishedAt:        now,
				CreatedAt:          now,
				UpdatedAt:          now,
			},
			2: {
				ID:                 2,
				Slug:               "secret-draft",
				Title:              "Unpublished Draft Post",
				Excerpt:            "Draft excerpt",
				ContentMD:          "## Secret\n\nDraft body.",
				Tags:               []string{"draftonly"},
				Status:             models.StatusDraft,
				ReadingTimeMinutes: 1,
				CreatedAt:          now,
				UpdatedAt:          now,
			},
		},
		projects: map[int64]models.Project{
			1: {
				ID:            1,
				Slug:          "devotion",
				Title:         "Devotion",
				Summary:       "B2B garment marketplace built in Go and React.",
				DescriptionMD: "## Architecture\n\nSingle Go binary.",
				TechStack:     []string{"Go", "React", "PostgreSQL"},
				ImageURL:      "/static/images/portfolio_devotion.webp",
				RepoURL:       "https://github.com/fzrilsh/devotion",
				Featured:      true,
				SortOrder:     1,
				CreatedAt:     now,
				UpdatedAt:     now,
			},
		},
		users: map[string]models.AdminUser{
			"fazril": {ID: 1, Username: "fazril", PasswordHash: string(hash)},
		},
		sessions: make(map[string]models.AdminSession),
		profile:  data.Owner,
		settings: make(map[string]string),
		nextID:   10,
	}
	return fs
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

func (f *fakeStore) ListPosts(_ context.Context, fl models.PostFilter) ([]models.Post, int, error) {
	var all []models.Post
	for _, p := range f.posts {
		if fl.OnlyPublic && p.Status != models.StatusPublished {
			continue
		}
		if fl.Query != "" {
			q := strings.ToLower(fl.Query)
			if !strings.Contains(strings.ToLower(p.Title+p.Excerpt+p.ContentMD), q) {
				continue
			}
		}
		if fl.Tag != "" {
			matched := false
			for _, t := range p.Tags {
				if strings.EqualFold(t, fl.Tag) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		all = append(all, p)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	total := len(all)
	if fl.Limit > 0 {
		start := min(max(0, fl.Offset), total)
		end := min(start+fl.Limit, total)
		all = all[start:end]
	}
	return all, total, nil
}

func (f *fakeStore) GetPostBySlug(_ context.Context, slug string, includeDrafts bool) (models.Post, error) {
	for _, p := range f.posts {
		if p.Slug == slug {
			if !includeDrafts && p.Status != models.StatusPublished {
				return models.Post{}, db.ErrNotFound
			}
			return p, nil
		}
	}
	return models.Post{}, db.ErrNotFound
}

func (f *fakeStore) GetPostByID(_ context.Context, id int64) (models.Post, error) {
	p, ok := f.posts[id]
	if !ok {
		return models.Post{}, db.ErrNotFound
	}
	return p, nil
}

func (f *fakeStore) CreatePost(_ context.Context, p *models.Post) error {
	for _, ex := range f.posts {
		if ex.Slug == p.Slug {
			return errors.New("duplicate")
		}
	}
	f.nextID++
	p.ID = f.nextID
	p.CreatedAt = time.Now().UTC()
	p.UpdatedAt = p.CreatedAt
	f.posts[p.ID] = *p
	return nil
}

func (f *fakeStore) UpdatePost(_ context.Context, p *models.Post) error {
	if _, ok := f.posts[p.ID]; !ok {
		return db.ErrNotFound
	}
	p.UpdatedAt = time.Now().UTC()
	f.posts[p.ID] = *p
	return nil
}

func (f *fakeStore) DeletePost(_ context.Context, id int64) error {
	if _, ok := f.posts[id]; !ok {
		return db.ErrNotFound
	}
	delete(f.posts, id)
	return nil
}

func (f *fakeStore) ListPublicTags(context.Context) ([]models.TagStat, error) {
	counts := map[string]int{}
	for _, p := range f.posts {
		if p.Status != models.StatusPublished {
			continue
		}
		for _, t := range p.Tags {
			counts[strings.ToLower(t)]++
		}
	}
	var out []models.TagStat
	for k, v := range counts {
		out = append(out, models.TagStat{Name: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *fakeStore) ListRelatedPosts(context.Context, models.Post, int) ([]models.Post, error) {
	return nil, nil
}

func (f *fakeStore) GetPrevNextPosts(context.Context, models.Post) (*models.Post, *models.Post, error) {
	return nil, nil, nil
}

func (f *fakeStore) ListProjects(_ context.Context, tech string, featuredOnly bool, limit int) ([]models.Project, error) {
	var out []models.Project
	for _, pr := range f.projects {
		if featuredOnly && !pr.Featured {
			continue
		}
		if tech != "" {
			ok := false
			for _, t := range pr.TechStack {
				if strings.EqualFold(t, tech) {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		out = append(out, pr)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].ID < out[j].ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) GetProjectBySlug(_ context.Context, slug string) (models.Project, error) {
	for _, pr := range f.projects {
		if pr.Slug == slug {
			return pr, nil
		}
	}
	return models.Project{}, db.ErrNotFound
}

func (f *fakeStore) GetProjectByID(_ context.Context, id int64) (models.Project, error) {
	pr, ok := f.projects[id]
	if !ok {
		return models.Project{}, db.ErrNotFound
	}
	return pr, nil
}

func (f *fakeStore) NextProjectSortOrder(context.Context) (int, error) {
	maxOrder := 0
	for _, pr := range f.projects {
		if pr.SortOrder > maxOrder {
			maxOrder = pr.SortOrder
		}
	}
	return maxOrder + 1, nil
}

func (f *fakeStore) CreateProject(_ context.Context, p *models.Project) error {
	maxOrder := 0
	occupied := false
	for _, pr := range f.projects {
		if pr.SortOrder > maxOrder {
			maxOrder = pr.SortOrder
		}
		if p.SortOrder > 0 && pr.SortOrder == p.SortOrder {
			occupied = true
		}
	}
	if p.SortOrder <= 0 {
		p.SortOrder = maxOrder + 1
	} else if occupied {
		for id, pr := range f.projects {
			if pr.SortOrder >= p.SortOrder {
				pr.SortOrder++
				f.projects[id] = pr
			}
		}
	}
	f.nextID++
	p.ID = f.nextID
	f.projects[p.ID] = *p
	return nil
}

func (f *fakeStore) UpdateProject(_ context.Context, p *models.Project) error {
	existing, ok := f.projects[p.ID]
	if !ok {
		return db.ErrNotFound
	}
	oldOrder := existing.SortOrder
	maxOther := 0
	targetOccupied := false
	oldShared := false
	for id, pr := range f.projects {
		if id == p.ID {
			continue
		}
		if pr.SortOrder > maxOther {
			maxOther = pr.SortOrder
		}
		if pr.SortOrder == p.SortOrder {
			targetOccupied = true
		}
		if pr.SortOrder == oldOrder {
			oldShared = true
		}
	}
	if p.SortOrder <= 0 {
		p.SortOrder = maxOther + 1
	}
	if p.SortOrder != oldOrder && targetOccupied {
		for id, pr := range f.projects {
			if id == p.ID {
				continue
			}
			if oldShared {
				if pr.SortOrder >= p.SortOrder {
					pr.SortOrder++
					f.projects[id] = pr
				}
			} else if p.SortOrder < oldOrder {
				if pr.SortOrder >= p.SortOrder && pr.SortOrder < oldOrder {
					pr.SortOrder++
					f.projects[id] = pr
				}
			} else {
				if pr.SortOrder > oldOrder && pr.SortOrder <= p.SortOrder {
					pr.SortOrder--
					f.projects[id] = pr
				}
			}
		}
	}
	f.projects[p.ID] = *p
	return nil
}

func (f *fakeStore) DeleteProject(_ context.Context, id int64) error {
	delete(f.projects, id)
	return nil
}

func (f *fakeStore) ListProjectTech(context.Context) ([]models.TagStat, error) {
	return []models.TagStat{{Name: "Go", Count: 1}}, nil
}

func (f *fakeStore) GetDashboardStats(context.Context) (models.DashboardStats, error) {
	var st models.DashboardStats
	for _, p := range f.posts {
		st.TotalPosts++
		if p.Status == models.StatusPublished {
			st.PublishedPosts++
		} else {
			st.DraftPosts++
		}
	}
	st.Projects = len(f.projects)
	for _, pr := range f.projects {
		if pr.Featured {
			st.FeaturedProjects++
		}
	}
	return st, nil
}

func (f *fakeStore) GetAdminByUsername(_ context.Context, username string) (models.AdminUser, error) {
	u, ok := f.users[username]
	if !ok {
		return models.AdminUser{}, db.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) CreateSession(_ context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	f.sessions[tokenHash] = models.AdminSession{TokenHash: tokenHash, UserID: userID, Username: "fazril", ExpiresAt: expiresAt}
	return nil
}

func (f *fakeStore) GetSession(_ context.Context, tokenHash string) (models.AdminSession, error) {
	s, ok := f.sessions[tokenHash]
	if !ok {
		return models.AdminSession{}, db.ErrNotFound
	}
	return s, nil
}

func (f *fakeStore) DeleteSession(_ context.Context, tokenHash string) error {
	delete(f.sessions, tokenHash)
	return nil
}

func (f *fakeStore) GetSiteProfile(context.Context) (data.Profile, error) {
	return f.profile, nil
}

func (f *fakeStore) SaveSiteProfile(_ context.Context, p data.Profile) error {
	f.profile = p
	return nil
}

func (f *fakeStore) GetAppSettings(context.Context) (map[string]string, error) {
	out := make(map[string]string, len(f.settings))
	for k, v := range f.settings {
		out[k] = v
	}
	return out, nil
}

func (f *fakeStore) SaveAppSettings(_ context.Context, kv map[string]string) error {
	for k, v := range kv {
		f.settings[k] = v
	}
	return nil
}

func newTestServer(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	cfg := config.Config{
		Port:          "8080",
		SiteURL:       "https://fazrilsh.com",
		SiteHost:      "fazrilsh.com",
		UploadsDir:    t.TempDir(),
		SessionSecret: "test-secret",
		SecureCookies: false,
	}
	renderer, err := view.NewRenderer(web.TemplatesFS, cfg.SiteURL, "test123")
	if err != nil {
		t.Fatalf("NewRenderer failed: %v", err)
	}
	authMgr := auth.NewManager(store, cfg.SessionSecret, cfg.SecureCookies)
	app := NewApp(cfg, store, authMgr, markdown.New(), renderer, web.StaticFS, "test123")
	return app.Routes(), store
}

func TestPublicSSRAndSEOMeta(t *testing.T) {
	h, _ := newTestServer(t)

	for _, tc := range []struct {
		path       string
		wantStatus int
		wantSubstr []string
	}{
		{"/", 200, []string{"Fazril Syaveral Hillaby", `"@type":"Person"`, `fetchpriority="high"`, "/projects/devotion"}},
		{"/about", 200, []string{"About Fazril Syaveral Hillaby", "UREEKA Club", "WorldSkills ASEAN Manila 2025"}},
		{"/projects", 200, []string{"Devotion", "/projects?tech=Go"}},
		{"/projects/devotion", 200, []string{"<title>Devotion | Projects | Fazril Syaveral Hillaby</title>", `"@type":"BreadcrumbList"`}},
		{"/blog", 200, []string{"Building Scalable APIs with Laravel"}},
		{"/blog/building-scalable-apis", 200, []string{
			"<title>Building Scalable APIs with Laravel | Fazril Syaveral Hillaby</title>",
			`<meta property="og:type" content="article">`,
			`<meta property="og:title" content="Building Scalable APIs with Laravel">`,
			`<link rel="canonical" href="https://fazrilsh.com/blog/building-scalable-apis">`,
			`"@type":"BlogPosting"`,
			`Why API Design Matters`,
		}},
		{"/blog/tags/laravel", 200, []string{"Building Scalable APIs with Laravel", "#laravel"}},
		{"/blog/secret-draft", 404, []string{"Page not found"}},
		{"/blog/missing-slug", 404, []string{"Page not found"}},
		{"/robots.txt", 200, []string{"Disallow: /admin", "Sitemap: https://fazrilsh.com/sitemap.xml"}},
		{"/healthz", 200, []string{`"status":"ok"`}},
		{"/favicon.ico", 200, []string{"\x89PNG"}},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.wantStatus {
			t.Fatalf("%s: expected status %d, got %d", tc.path, tc.wantStatus, rec.Code)
		}
		body := rec.Body.String()
		for _, sub := range tc.wantSubstr {
			if !strings.Contains(body, sub) {
				t.Fatalf("%s: response missing %q", tc.path, sub)
			}
		}
	}

	// Ensure draft post is NOT leaked on /blog
	req := httptest.NewRequest(http.MethodGet, "/blog", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "Unpublished Draft Post") {
		t.Fatal("draft post leaked to public /blog")
	}
}

func TestWWWRedirect(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/blog/building-scalable-apis", nil)
	req.Host = "www.fazrilsh.com"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("expected 301, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://fazrilsh.com/blog/building-scalable-apis" {
		t.Fatalf("unexpected Location %q", loc)
	}
}

func TestSitemapAndRSSXMLValidity(t *testing.T) {
	h, _ := newTestServer(t)

	// Sitemap
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if rec.Code != 200 {
		t.Fatalf("sitemap status %d", rec.Code)
	}
	var sm xmlURLSet
	if err := xml.Unmarshal(rec.Body.Bytes(), &sm); err != nil {
		t.Fatalf("invalid sitemap XML: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "https://fazrilsh.com/blog/building-scalable-apis") || strings.Contains(body, "secret-draft") {
		t.Fatalf("unexpected sitemap contents:\n%s", body)
	}

	// RSS
	recRSS := httptest.NewRecorder()
	h.ServeHTTP(recRSS, httptest.NewRequest(http.MethodGet, "/rss.xml", nil))
	if recRSS.Code != 200 {
		t.Fatalf("rss status %d", recRSS.Code)
	}
	var feed rssFeed
	if err := xml.Unmarshal(recRSS.Body.Bytes(), &feed); err != nil {
		t.Fatalf("invalid RSS XML: %v", err)
	}
	if len(feed.Channel.Items) != 1 || feed.Channel.Items[0].Title != "Building Scalable APIs with Laravel" {
		t.Fatalf("unexpected RSS items: %+v", feed.Channel.Items)
	}
}

func TestAdminFlowCSRFPreviewAndUpload(t *testing.T) {
	h, _ := newTestServer(t)

	// Unauthenticated /admin redirects to /admin/login
	rec0 := httptest.NewRecorder()
	h.ServeHTTP(rec0, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if rec0.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect from /admin, got %d", rec0.Code)
	}

	// Fetch login page to get CSRF token & cookie
	recLoginPage := httptest.NewRecorder()
	h.ServeHTTP(recLoginPage, httptest.NewRequest(http.MethodGet, "/admin/login", nil))
	cookies := recLoginPage.Result().Cookies()
	csrf := extractCSRF(recLoginPage.Body.String())
	if csrf == "" {
		t.Fatal("missing csrf_token in login form")
	}

	// POST login without CSRF fails 403
	badLogin := url.Values{"username": {"fazril"}, "password": {"adminpass"}}
	reqBad := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(badLogin.Encode()))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on missing CSRF, got %d", recBad.Code)
	}

	// Valid POST login
	form := url.Values{"username": {"fazril"}, "password": {"adminpass"}, "csrf_token": {csrf}}
	reqLogin := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form.Encode()))
	reqLogin.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		reqLogin.AddCookie(c)
	}
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on login, got %d", recLogin.Code)
	}
	allCookies := append(cookies, recLogin.Result().Cookies()...)

	// Preview markdown
	prevForm := url.Values{"content_md": {"## Live Preview\n\nHello **CMS**"}, "csrf_token": {csrf}}
	reqPrev := httptest.NewRequest(http.MethodPost, "/admin/preview", strings.NewReader(prevForm.Encode()))
	reqPrev.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqPrev.AddCookie(c)
	}
	recPrev := httptest.NewRecorder()
	h.ServeHTTP(recPrev, reqPrev)
	if recPrev.Code != 200 || !strings.Contains(recPrev.Body.String(), "<strong>CMS</strong>") {
		t.Fatalf("unexpected preview response: %d %s", recPrev.Code, recPrev.Body.String())
	}

	// Upload a valid PNG (1x1 PNG header)
	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	_ = mw.WriteField("csrf_token", csrf)
	fw, _ := mw.CreateFormFile("image", "dot.png")
	_, _ = fw.Write([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde"))
	_ = mw.Close()

	reqUp := httptest.NewRequest(http.MethodPost, "/admin/upload", &bodyBuf)
	reqUp.Header.Set("Content-Type", mw.FormDataContentType())
	for _, c := range allCookies {
		reqUp.AddCookie(c)
	}
	recUp := httptest.NewRecorder()
	h.ServeHTTP(recUp, reqUp)
	if recUp.Code != 200 {
		t.Fatalf("upload failed: %d %s", recUp.Code, recUp.Body.String())
	}
	var upResp map[string]string
	_ = json.Unmarshal(recUp.Body.Bytes(), &upResp)
	if !strings.HasPrefix(upResp["url"], "/uploads/") {
		t.Fatalf("unexpected upload url: %+v", upResp)
	}

	// Path traversal on /uploads/ is blocked (ServeMux cleans `/../` with 301 to `/etc/passwd` -> 404, or encoded `%2e%2e` returns 404 directly)
	recTrav := httptest.NewRecorder()
	h.ServeHTTP(recTrav, httptest.NewRequest(http.MethodGet, "/uploads/%2e%2e/etc/passwd", nil))
	if recTrav.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for traversal, got %d", recTrav.Code)
	}
	recTravRaw := httptest.NewRecorder()
	h.ServeHTTP(recTravRaw, httptest.NewRequest(http.MethodGet, "/uploads/../etc/passwd", nil))
	if recTravRaw.Code != http.StatusMovedPermanently && recTravRaw.Code != http.StatusNotFound {
		t.Fatalf("expected 301 or 404 for raw dotdot traversal, got %d", recTravRaw.Code)
	}

	// Create published post
	createForm := url.Values{
		"csrf_token": {csrf},
		"title":      {"Go SSR Migration Notes"},
		"excerpt":    {"Migrating from React SPA to Go SSR with PostgreSQL."},
		"content_md": {"## Intro\n\nFast server rendering."},
		"tags":       {"go, ssr"},
		"status":     {"published"},
	}
	reqCreate := httptest.NewRequest(http.MethodPost, "/admin/posts/new", strings.NewReader(createForm.Encode()))
	reqCreate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqCreate.AddCookie(c)
	}
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusSeeOther {
		t.Fatalf("create post failed: %d", recCreate.Code)
	}

	// Newly created post is immediately live with its own SEO tags
	recNew := httptest.NewRecorder()
	h.ServeHTTP(recNew, httptest.NewRequest(http.MethodGet, "/blog/go-ssr-migration-notes", nil))
	if recNew.Code != 200 || !strings.Contains(recNew.Body.String(), `<meta property="og:title" content="Go SSR Migration Notes">`) {
		t.Fatalf("new post not live with OG meta: %d", recNew.Code)
	}

	// Delete post (ID 11 because nextID starts at 10)
	delForm := url.Values{"csrf_token": {csrf}}
	reqDel := httptest.NewRequest(http.MethodPost, "/admin/posts/"+strconv.Itoa(11)+"/delete", strings.NewReader(delForm.Encode()))
	reqDel.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqDel.AddCookie(c)
	}
	recDel := httptest.NewRecorder()
	h.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusSeeOther {
		t.Fatalf("delete failed: %d", recDel.Code)
	}
	recGone := httptest.NewRecorder()
	h.ServeHTTP(recGone, httptest.NewRequest(http.MethodGet, "/blog/go-ssr-migration-notes", nil))
	if recGone.Code != http.StatusNotFound {
		t.Fatalf("deleted post still served: %d", recGone.Code)
	}
}

func extractCSRF(html string) string {
	needle := `name="csrf_token" value="`
	idx := strings.Index(html, needle)
	if idx < 0 {
		return ""
	}
	rest := html[idx+len(needle):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	return rest[:end]
}
