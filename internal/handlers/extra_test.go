package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/fzrilsh/portfolio/internal/ai"
	"github.com/fzrilsh/portfolio/internal/auth"
	"github.com/fzrilsh/portfolio/internal/config"
	"github.com/fzrilsh/portfolio/internal/markdown"
	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
	"github.com/fzrilsh/portfolio/web"
)

func TestBuildPagination(t *testing.T) {
	pg := buildPagination("/blog", map[string][]string{"tag": {"go"}}, 2, 9, 25)
	if pg.TotalPages != 3 || !pg.HasPrev || !pg.HasNext {
		t.Fatalf("unexpected pagination: %+v", pg)
	}
	if pg.PrevURL != "/blog?tag=go" {
		t.Fatalf("expected page 1 to omit page param, got %q", pg.PrevURL)
	}
	if pg.NextURL != "/blog?page=3&tag=go" {
		t.Fatalf("unexpected NextURL: %q", pg.NextURL)
	}
}

func TestSafeUploadServing(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/uploads/%2e%2e/secret", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	reqEmpty := httptest.NewRequest(http.MethodGet, "/uploads/", nil)
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for empty upload path, got %d", recEmpty.Code)
	}
	_ = bytes.NewBuffer(nil)
}

func TestTopTagCountsCap(t *testing.T) {
	stats := []models.TagStat{
		{Name: "Go", Count: 10},
		{Name: "React", Count: 9},
		{Name: "Laravel", Count: 8},
		{Name: "PostgreSQL", Count: 7},
		{Name: "Docker", Count: 6},
		{Name: "Tailwind", Count: 5},
		{Name: "SQLite", Count: 4},
		{Name: "Wordpress", Count: 1},
	}

	got := toTopTagCounts(stats, 6, "/projects", "tech", "")
	if len(got) != 6 {
		t.Fatalf("expected 6 filters, got %d", len(got))
	}

	gotActive := toTopTagCounts(stats, 6, "/projects", "tech", "Wordpress")
	if len(gotActive) != 7 || !gotActive[6].Active || gotActive[6].Name != "Wordpress" {
		t.Fatalf("expected active filter outside top 6 appended, got %+v", gotActive)
	}
}

func TestAdminHeroAndAboutAndDynamicCV(t *testing.T) {
	h, _ := newTestServer(t)

	// Log in
	recLoginPage := httptest.NewRecorder()
	h.ServeHTTP(recLoginPage, httptest.NewRequest(http.MethodGet, "/admin/login", nil))
	cookies := recLoginPage.Result().Cookies()
	csrf := extractCSRF(recLoginPage.Body.String())

	form := url.Values{"username": {"fazril"}, "password": {"adminpass"}, "csrf_token": {csrf}}
	reqLogin := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form.Encode()))
	reqLogin.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		reqLogin.AddCookie(c)
	}
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, reqLogin)
	allCookies := append(cookies, recLogin.Result().Cookies()...)

	// GET /admin/hero & /admin/about render 200
	for _, p := range []string{"/admin/hero", "/admin/about"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		for _, c := range allCookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("GET %s expected 200, got %d", p, rec.Code)
		}
	}

	// POST /admin/hero with updated role, WhatsApp URL, and custom PDF CV
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("csrf_token", csrf)
	_ = mw.WriteField("name", "Fazril Syaveral Hillaby")
	_ = mw.WriteField("role", "Senior Go & Fullstack Engineer")
	_ = mw.WriteField("tagline", "Updated tagline from CMS.")
	_ = mw.WriteField("email", "fazril.hillaby@binus.ac.id")
	_ = mw.WriteField("whatsapp_url", "https://wa.me/628999999999")
	_ = mw.WriteField("badge_label", "Go")
	_ = mw.WriteField("badge_image", "/static/images/icons/Golang.png")
	fw, _ := mw.CreateFormFile("cv_file", "resume.pdf")
	_, _ = fw.Write([]byte("%PDF-1.4\n%fake-pdf-content\n%%EOF"))
	_ = mw.Close()

	reqHero := httptest.NewRequest(http.MethodPost, "/admin/hero", &buf)
	reqHero.Header.Set("Content-Type", mw.FormDataContentType())
	for _, c := range allCookies {
		reqHero.AddCookie(c)
	}
	recHero := httptest.NewRecorder()
	h.ServeHTTP(recHero, reqHero)
	if recHero.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/hero expected 303, got %d: %s", recHero.Code, recHero.Body.String())
	}

	// Verify homepage reflects live DB profile changes
	recHome := httptest.NewRecorder()
	h.ServeHTTP(recHome, httptest.NewRequest(http.MethodGet, "/", nil))
	homeBody := recHome.Body.String()
	if !strings.Contains(homeBody, "Senior Go &amp; Fullstack Engineer") || !strings.Contains(homeBody, "https://wa.me/628999999999") {
		t.Fatalf("homepage did not reflect CMS profile update")
	}

	// Verify custom CV PDF is served at /curriculum-vitae.pdf
	recCV := httptest.NewRecorder()
	h.ServeHTTP(recCV, httptest.NewRequest(http.MethodGet, "/curriculum-vitae.pdf", nil))
	if recCV.Code != 200 || !strings.Contains(recCV.Body.String(), "%fake-pdf-content") {
		t.Fatalf("expected custom CV PDF served, got status=%d body=%q", recCV.Code, recCV.Body.String())
	}

	// Reset CV back to embedded default
	resetForm := url.Values{"csrf_token": {csrf}}
	reqReset := httptest.NewRequest(http.MethodPost, "/admin/hero/cv/reset", strings.NewReader(resetForm.Encode()))
	reqReset.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqReset.AddCookie(c)
	}
	recReset := httptest.NewRecorder()
	h.ServeHTTP(recReset, reqReset)
	if recReset.Code != http.StatusSeeOther {
		t.Fatalf("CV reset expected 303, got %d", recReset.Code)
	}

	recCVDefault := httptest.NewRecorder()
	h.ServeHTTP(recCVDefault, httptest.NewRequest(http.MethodGet, "/curriculum-vitae.pdf", nil))
	if recCVDefault.Code != 200 || strings.Contains(recCVDefault.Body.String(), "%fake-pdf-content") {
		t.Fatalf("expected default CV after reset")
	}

	// POST /admin/about updates /about live
	aboutForm := url.Values{
		"csrf_token":           {csrf},
		"about":                {"Updated About Bio from Web CMS."},
		"skill_category":       {"Backend"},
		"skill_items":          {"Go, PostgreSQL"},
		"exp_company":          {"Acme Corp"},
		"exp_role":             {"Systems Engineer"},
		"exp_type":             {"Full-time"},
		"exp_period":           {"2026 - Present"},
		"exp_location":         {"Remote"},
		"exp_current":          {"1"},
		"exp_responsibilities": {"Built low-memory Go SSR apps"},
		"edu_degree":           {"B.Sc. Computer Science"},
		"edu_institution":      {"BINUS University"},
		"edu_period":           {"2025 - 2029"},
		"edu_ongoing":          {"1"},
		"edu_status":           {"In Progress"},
		"cert_label":           {"Certification"},
		"cert_title":           {"KKNI Level II"},
		"cert_field":           {"Networking"},
		"ach_title":            {"Gold Medal"},
		"ach_org":              {"LKS National"},
		"ach_organizer":        {"Kemendikbud"},
		"ach_location":         {"Indonesia"},
		"ach_date":             {"Aug 2024"},
		"ach_date_iso":         {"2024-08-24"},
		"ach_discipline":       {"Web Technologies"},
		"ach_description":      {"Built WebTech Academy"},
	}
	reqAbout := httptest.NewRequest(http.MethodPost, "/admin/about", strings.NewReader(aboutForm.Encode()))
	reqAbout.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqAbout.AddCookie(c)
	}
	recAbout := httptest.NewRecorder()
	h.ServeHTTP(recAbout, reqAbout)
	if recAbout.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/about expected 303, got %d", recAbout.Code)
	}

	recAboutPage := httptest.NewRecorder()
	h.ServeHTTP(recAboutPage, httptest.NewRequest(http.MethodGet, "/about", nil))
	aboutBody := recAboutPage.Body.String()
	if !strings.Contains(aboutBody, "Updated About Bio from Web CMS.") || !strings.Contains(aboutBody, "Acme Corp") {
		t.Fatalf("/about did not reflect CMS update")
	}

	// Verify POST /admin/about WITHOUT ach_title preserves existing Achievements!
	aboutNoAch := url.Values{
		"csrf_token": {csrf},
		"about":      {"Bio saved without achievements field."},
	}
	reqAbout2 := httptest.NewRequest(http.MethodPost, "/admin/about", strings.NewReader(aboutNoAch.Encode()))
	reqAbout2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqAbout2.AddCookie(c)
	}
	recAbout2 := httptest.NewRecorder()
	h.ServeHTTP(recAbout2, reqAbout2)
	if recAbout2.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/about (no ach_title) expected 303, got %d", recAbout2.Code)
	}
	recAboutPage2 := httptest.NewRecorder()
	h.ServeHTTP(recAboutPage2, httptest.NewRequest(http.MethodGet, "/about", nil))
	if !strings.Contains(recAboutPage2.Body.String(), "LKS National") {
		t.Fatal("expected existing achievements preserved when ach_title omitted from /admin/about")
	}
}

func TestSettingsEncryptionAndAchievementsAndAICopywrite(t *testing.T) {
	// Mock Gemini server
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{"content": map[string]any{"parts": []map[string]any{{"text": "Concise engineering summary without fluff."}}}},
			},
		})
	}))
	defer geminiSrv.Close()

	store := newFakeStore()
	cfg := config.Config{
		Port:          "8080",
		SiteURL:       "https://fazrilsh.com",
		SiteHost:      "fazrilsh.com",
		UploadsDir:    t.TempDir(),
		SessionSecret: "super-secret-for-aes-256-gcm",
	}
	renderer, err := view.NewRenderer(web.TemplatesFS, cfg.SiteURL, "v4test")
	if err != nil {
		t.Fatal(err)
	}
	authMgr := auth.NewManager(store, cfg.SessionSecret, false)
	app := NewApp(cfg, store, authMgr, markdown.New(), renderer, web.StaticFS, "v4test")
	app.ai = ai.NewClient(geminiSrv.URL)
	h := app.Routes()

	// AES-256-GCM encryption round-trip verification
	if err := app.settings.Save(context.Background(), AppSettings{
		GeminiAPIKey: "AIzaSecretRoundTrip9876",
		GeminiModel:  "gemini-2.5-flash",
	}); err != nil {
		t.Fatal(err)
	}
	encStored := store.settings[settingGeminiKeyEnc]
	if encStored == "" || strings.Contains(encStored, "AIzaSecretRoundTrip9876") {
		t.Fatalf("API key must be encrypted in store, got %q", encStored)
	}
	app.settings.Invalidate()
	reloaded := app.settings.Get(context.Background())
	if reloaded.GeminiAPIKey != "AIzaSecretRoundTrip9876" {
		t.Fatalf("expected decrypted key match, got %q", reloaded.GeminiAPIKey)
	}
	if mask := MaskAPIKey(reloaded.GeminiAPIKey); mask != "AIza••••9876" {
		t.Fatalf("unexpected key mask: %q", mask)
	}

	// /ads.txt must be 404 (removed)
	recAds := httptest.NewRecorder()
	h.ServeHTTP(recAds, httptest.NewRequest(http.MethodGet, "/ads.txt", nil))
	if recAds.Code != http.StatusNotFound {
		t.Fatalf("expected /ads.txt 404, got %d", recAds.Code)
	}

	// Login to admin
	recLoginPage := httptest.NewRecorder()
	h.ServeHTTP(recLoginPage, httptest.NewRequest(http.MethodGet, "/admin/login", nil))
	cookies := recLoginPage.Result().Cookies()
	csrf := extractCSRF(recLoginPage.Body.String())

	form := url.Values{"username": {"fazril"}, "password": {"adminpass"}, "csrf_token": {csrf}}
	reqLogin := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form.Encode()))
	reqLogin.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		reqLogin.AddCookie(c)
	}
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, reqLogin)
	allCookies := append(cookies, recLogin.Result().Cookies()...)

	// GET /admin/posts renders 200
	reqPosts := httptest.NewRequest(http.MethodGet, "/admin/posts", nil)
	for _, c := range allCookies {
		reqPosts.AddCookie(c)
	}
	recPosts := httptest.NewRecorder()
	h.ServeHTTP(recPosts, reqPosts)
	if recPosts.Code != 200 || !strings.Contains(recPosts.Body.String(), "Building Scalable APIs with Laravel") {
		t.Fatalf("GET /admin/posts failed: %d", recPosts.Code)
	}

	// GET /admin/settings must never expose raw API key and must have <select> model dropdown without AdSense
	reqSettings := httptest.NewRequest(http.MethodGet, "/admin/settings", nil)
	for _, c := range allCookies {
		reqSettings.AddCookie(c)
	}
	recSettings := httptest.NewRecorder()
	h.ServeHTTP(recSettings, reqSettings)
	if recSettings.Code != 200 {
		t.Fatalf("GET /admin/settings expected 200, got %d", recSettings.Code)
	}
	settingsHTML := recSettings.Body.String()
	if strings.Contains(settingsHTML, "AIzaSecretRoundTrip9876") {
		t.Fatal("raw Gemini API key leaked into /admin/settings HTML")
	}
	if strings.Contains(strings.ToLower(settingsHTML), "adsense") {
		t.Fatal("AdSense UI should be removed from /admin/settings")
	}

	// POST /admin/settings updates model & language
	saveSettings := url.Values{
		"csrf_token":          {csrf},
		"gemini_model":        {"gemini-2.5-pro"},
		"ai_default_language": {"id"},
		"ai_author_voice":     {"Direct Go/Laravel engineer."},
	}
	reqSaveSet := httptest.NewRequest(http.MethodPost, "/admin/settings", strings.NewReader(saveSettings.Encode()))
	reqSaveSet.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqSaveSet.AddCookie(c)
	}
	recSaveSet := httptest.NewRecorder()
	h.ServeHTTP(recSaveSet, reqSaveSet)
	if recSaveSet.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/settings expected 303, got %d", recSaveSet.Code)
	}
	if got := app.settings.Get(context.Background()); got.GeminiModel != "gemini-2.5-pro" || got.AIDefaultLanguage != "id" {
		t.Fatalf("unexpected saved settings: %+v", got)
	}

	// Blog post must contain zero AdSense scripts
	recBlog := httptest.NewRecorder()
	h.ServeHTTP(recBlog, httptest.NewRequest(http.MethodGet, "/blog/building-scalable-apis", nil))
	if strings.Contains(recBlog.Body.String(), "adsbygoogle") {
		t.Fatal("AdSense script must not appear on blog post page")
	}

	// POST /admin/settings/test-gemini
	reqTest := httptest.NewRequest(http.MethodPost, "/admin/settings/test-gemini", strings.NewReader(`{}`))
	reqTest.Header.Set("Content-Type", "application/json")
	reqTest.Header.Set("X-CSRF-Token", csrf)
	for _, c := range allCookies {
		reqTest.AddCookie(c)
	}
	recTest := httptest.NewRecorder()
	h.ServeHTTP(recTest, reqTest)
	if recTest.Code != 200 || !strings.Contains(recTest.Body.String(), `"ok":true`) {
		t.Fatalf("test-gemini failed: %d %s", recTest.Code, recTest.Body.String())
	}

	// POST /admin/ai/copywrite
	reqAI := httptest.NewRequest(http.MethodPost, "/admin/ai/copywrite", strings.NewReader(`{"context":"project_summary","action":"polish","language":"en","title":"Portfolio"}`))
	reqAI.Header.Set("Content-Type", "application/json")
	reqAI.Header.Set("X-CSRF-Token", csrf)
	for _, c := range allCookies {
		reqAI.AddCookie(c)
	}
	recAI := httptest.NewRecorder()
	h.ServeHTTP(recAI, reqAI)
	if recAI.Code != 200 || !strings.Contains(recAI.Body.String(), "Concise engineering summary without fluff.") {
		t.Fatalf("ai copywrite failed: %d %s", recAI.Code, recAI.Body.String())
	}

	// POST /admin/achievements persists independently
	achForm := url.Values{
		"csrf_token":      {csrf},
		"ach_title":       {"1st Place Hackathon"},
		"ach_org":         {"TechFest 2026"},
		"ach_organizer":   {"Org Committee"},
		"ach_location":    {"Jakarta"},
		"ach_date":        {"June 2026"},
		"ach_date_iso":    {"2026-06-01"},
		"ach_discipline":  {"Software Engineering"},
		"ach_description": {"Built a real-time monitoring dashboard in Go."},
	}
	reqAch := httptest.NewRequest(http.MethodPost, "/admin/achievements", strings.NewReader(achForm.Encode()))
	reqAch.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range allCookies {
		reqAch.AddCookie(c)
	}
	recAch := httptest.NewRecorder()
	h.ServeHTTP(recAch, reqAch)
	if recAch.Code != http.StatusSeeOther {
		t.Fatalf("POST /admin/achievements expected 303, got %d", recAch.Code)
	}
	recAboutCheck := httptest.NewRecorder()
	h.ServeHTTP(recAboutCheck, httptest.NewRequest(http.MethodGet, "/about", nil))
	if !strings.Contains(recAboutCheck.Body.String(), "1st Place Hackathon") {
		t.Fatal("saved achievement not rendered on /about")
	}
}

func TestZeroBlogPostsEmptyStates(t *testing.T) {
	store := newFakeStore()
	store.posts = map[int64]models.Post{}
	cfg := config.Config{
		Port:          "8080",
		SiteURL:       "https://fazrilsh.com",
		SiteHost:      "fazrilsh.com",
		UploadsDir:    t.TempDir(),
		SessionSecret: "test-secret",
	}
	renderer, err := view.NewRenderer(web.TemplatesFS, cfg.SiteURL, "emptytest")
	if err != nil {
		t.Fatal(err)
	}
	authMgr := auth.NewManager(store, cfg.SessionSecret, false)
	app := NewApp(cfg, store, authMgr, markdown.New(), renderer, web.StaticFS, "emptytest")
	h := app.Routes()

	for _, p := range []string{"/", "/blog", "/sitemap.xml", "/rss.xml"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != 200 {
			t.Fatalf("GET %s with 0 blog posts returned %d", p, rec.Code)
		}
	}
}

func TestProjectSortOrderAutoReordering(t *testing.T) {
	ctx := context.Background()
	store := newFakeStore()
	store.projects = map[int64]models.Project{}
	store.nextID = 0
	for i := 1; i <= 7; i++ {
		p := models.Project{Slug: "p-" + string(rune('a'+i-1)), Title: "P", SortOrder: i}
		if err := store.CreateProject(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}

	ordersMap := func() map[int64]int {
		out := make(map[int64]int, len(store.projects))
		for id, pr := range store.projects {
			out[id] = pr.SortOrder
		}
		return out
	}

	// 1. Insert at existing order 2 -> shifts 2..7 to 3..8, new item gets 2
	ins2 := models.Project{Slug: "new-at-2", Title: "New2", SortOrder: 2}
	if err := store.CreateProject(ctx, &ins2); err != nil {
		t.Fatal(err)
	}
	m := ordersMap()
	if m[ins2.ID] != 2 || m[1] != 1 || m[2] != 3 || m[7] != 8 {
		t.Fatalf("insert at 2 mismatch: %+v", m)
	}

	// 2. Insert at unoccupied order 10 -> no shift, new item gets 10
	ins10 := models.Project{Slug: "new-at-10", Title: "New10", SortOrder: 10}
	if err := store.CreateProject(ctx, &ins10); err != nil {
		t.Fatal(err)
	}
	m = ordersMap()
	if m[ins10.ID] != 10 || m[7] != 8 {
		t.Fatalf("insert at unoccupied 10 mismatch: %+v", m)
	}

	// 3. Insert with order 0 -> auto-appends to max+1 (11)
	ins0 := models.Project{Slug: "auto-append", Title: "Auto", SortOrder: 0}
	if err := store.CreateProject(ctx, &ins0); err != nil {
		t.Fatal(err)
	}
	if ins0.SortOrder != 11 {
		t.Fatalf("expected auto-append order 11, got %d", ins0.SortOrder)
	}

	// 4. Update moving id=6 (currently order 7) -> order 2: shifts 2..6 (ins2, id2, id3, id4, id5) to 3..7; id7 stays 8
	p6 := store.projects[6]
	p6.SortOrder = 2
	if err := store.UpdateProject(ctx, &p6); err != nil {
		t.Fatal(err)
	}
	m = ordersMap()
	if m[6] != 2 || m[ins2.ID] != 3 || m[2] != 4 || m[5] != 7 || m[7] != 8 {
		t.Fatalf("move 7->2 mismatch: %+v", m)
	}

	// 5. Update moving id=ins2.ID (currently order 3) -> order 5: shifts 4..5 (id2, id3) to 3..4; id5 stays 7
	pIns2 := store.projects[ins2.ID]
	pIns2.SortOrder = 5
	if err := store.UpdateProject(ctx, &pIns2); err != nil {
		t.Fatal(err)
	}
	m = ordersMap()
	if m[ins2.ID] != 5 || m[2] != 3 || m[3] != 4 || m[5] != 7 {
		t.Fatalf("move 3->5 mismatch: %+v", m)
	}

	// 6. Update keeping same order -> no shift
	pIns2Again := store.projects[ins2.ID]
	pIns2Again.Title = "Renamed"
	if err := store.UpdateProject(ctx, &pIns2Again); err != nil {
		t.Fatal(err)
	}
	if m2 := ordersMap(); m2[ins2.ID] != 5 || m2[2] != 3 || m2[7] != 8 {
		t.Fatalf("no-op order update shifted rows: %+v", m2)
	}
}
