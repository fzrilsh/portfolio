// Package view defines the template contract between the Go handlers
// (internal/handlers) and the html/template files in web/templates.
//
// Template layout contract:
//
//	web/templates/layouts/base.html   {{define "base"}} ... {{template "content" .}} ... {{end}}
//	web/templates/layouts/admin.html  {{define "admin"}} ... {{template "content" .}} ... {{end}}
//	web/templates/partials/*.html     optional shared {{define "..."}} blocks (parsed into every page)
//	web/templates/pages/*.html        public pages, each defines "content" (optional "head_extra", "scripts")
//	web/templates/admin/*.html        admin pages, each defines "content" (optional "head_extra", "scripts")
//
// Pages under pages/ are executed via "base"; pages under admin/ via "admin".
// Layouts may use {{block "head_extra" .}}{{end}} / {{block "scripts" .}}{{end}} as optional slots.
package view

import (
	"html/template"
	"time"

	"github.com/fzrilsh/portfolio/internal/data"
)

// SEO holds everything needed for <head> metadata.
type SEO struct {
	Title         string   // full <title>, already suffixed: "Blog | Fazril Syaveral Hillaby"
	Description   string   // <meta name="description"> and og/twitter description
	Canonical     string   // absolute canonical URL
	OGType        string   // "website" | "article" | "profile"
	OGTitle       string   // og:title / twitter:title (usually the un-suffixed title)
	OGImage       string   // absolute image URL
	OGImageAlt    string   // og:image:alt / twitter:image:alt
	SiteName      string   // og:site_name
	Locale        string   // og:locale, "en_US"
	TwitterCard   string   // "summary_large_image" | "summary"
	PublishedTime string   // RFC3339, article only (article:published_time)
	ModifiedTime  string   // RFC3339, article only (article:modified_time)
	ArticleTags   []string // article:tag (one meta per tag)
	Robots        string   // "index,follow" | "noindex,nofollow"
	// JSONLD are pre-marshalled JSON-LD documents. Render each as:
	// {{range .SEO.JSONLD}}<script type="application/ld+json">{{.}}</script>{{end}}
	JSONLD []template.JS
}

// Base is embedded in every view; its fields are promoted (use .SEO, .ActiveNav, ...).
type Base struct {
	SEO          SEO
	SiteURL      string // "https://fazrilsh.com" (no trailing slash)
	CurrentPath  string // r.URL.Path
	ActiveNav    string // "home" | "about" | "projects" | "blog" | "" (admin: "dashboard" | "posts" | "projects" | "achievements" | "hero" | "about" | "settings")
	Year         int    // current year for footer
	AssetVersion string // cache-busting token, already applied by the `asset` func
	Profile      data.Profile
	CSRFToken    string // admin pages: put in hidden input name="csrf_token" and <meta name="csrf-token">
	IsAdmin      bool   // logged-in admin (public pages may show an "Edit" link)
	AdminUser    string // logged-in admin username
	AIEnabled    bool   // true when Gemini API key is configured (for admin AI Copywriter UI)
	Flash        string // admin success notice (e.g. "Post saved")
	FlashError   string // admin error notice
}

// ProjectItem is a portfolio project as displayed.
type ProjectItem struct {
	ID        int64
	Slug      string
	Title     string
	Summary   string
	TechStack []string
	ImageURL  string // "/static/images/portfolio_edunote.webp" or "/uploads/..." or absolute
	LiveURL   string // may be "" (show "Internal Platform")
	RepoURL   string // may be ""
	Featured  bool
	SortOrder int
	URL       string // "/projects/{slug}"
	UpdatedAt time.Time
}

// PostItem is a blog post as displayed in lists and detail pages.
type PostItem struct {
	ID          int64
	Slug        string
	Title       string
	Excerpt     string
	CoverImage  string // may be ""
	Tags        []string
	Status      string // "draft" | "published"
	ReadingTime int    // minutes, >= 1
	PublishedAt time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	URL         string // "/blog/{slug}"
	EditURL     string // "/admin/posts/{id}/edit"
}

// TagCount is a filter chip (blog tag or project technology).
type TagCount struct {
	Name   string // display name "laravel" / "Go"
	Slug   string // url-safe value
	Count  int
	URL    string // "/blog/tags/laravel" or "/projects?tech=Go"
	Active bool
}

// TOCItem is one table-of-contents entry (h2/h3).
type TOCItem struct {
	ID    string // anchor id (href="#{{.ID}}")
	Text  string
	Level int // 2 or 3
}

// Breadcrumb is one breadcrumb segment; URL is "" for the current page.
type Breadcrumb struct {
	Name string
	URL  string
}

// PageLink is one numbered pagination link.
type PageLink struct {
	Number  int
	URL     string
	Current bool
}

// Pagination for blog lists.
type Pagination struct {
	Page       int
	TotalPages int
	Total      int
	HasPrev    bool
	HasNext    bool
	PrevURL    string
	NextURL    string
	Pages      []PageLink
}

// ---------- public pages ----------

// HomeView -> pages/home.html (ActiveNav "home"). Profile is on Base (.Profile).
type HomeView struct {
	Base
	FeaturedProjects []ProjectItem // up to 4
	LatestPosts      []PostItem    // up to 3
}

// AboutView -> pages/about.html (ActiveNav "about"). Uses .Profile (Experience, Education, Achievements, SkillGroups, Certifications).
type AboutView struct {
	Base
}

// ProjectsView -> pages/projects.html (ActiveNav "projects").
type ProjectsView struct {
	Base
	Projects    []ProjectItem
	TechFilters []TagCount // all technologies, Active marks ?tech=
	ActiveTech  string     // "" when unfiltered
	ClearURL    string     // "/projects"
	Total       int        // len(Projects)
}

// ProjectDetailView -> pages/project_detail.html (ActiveNav "projects").
type ProjectDetailView struct {
	Base
	Project         ProjectItem
	DescriptionHTML template.HTML // rendered markdown (may be empty; fall back to .Project.Summary)
	TOC             []TOCItem
	Breadcrumbs     []Breadcrumb // Home > Projects > Title
	PrevProject     *ProjectItem
	NextProject     *ProjectItem
	Related         []ProjectItem // up to 3 sharing tech
}

// BlogListView -> pages/blog_list.html (ActiveNav "blog").
type BlogListView struct {
	Base
	Posts      []PostItem
	Tags       []TagCount // all tags of published posts
	Query      string     // ?q=
	ActiveTag  string     // ?tag=
	Total      int        // total matches (all pages)
	Pagination Pagination
}

// BlogPostView -> pages/blog_post.html (ActiveNav "blog").
type BlogPostView struct {
	Base
	Post        PostItem
	ContentHTML template.HTML
	TOC         []TOCItem
	Breadcrumbs []Breadcrumb // Home > Blog > Title
	PrevPost    *PostItem    // older post
	NextPost    *PostItem    // newer post
	Related     []PostItem   // up to 3 sharing tags
	IsPreview   bool         // admin previewing a draft (?preview=1): show a banner
}

// TagListView -> pages/tag_list.html (ActiveNav "blog").
type TagListView struct {
	Base
	Tag        string
	Posts      []PostItem
	Tags       []TagCount
	Total      int
	Pagination Pagination
}

// NotFoundView -> pages/not_found.html (also used for 500 with a different StatusCode/Heading).
type NotFoundView struct {
	Base
	StatusCode int    // 404 or 500
	Heading    string // "Page not found"
	Message    string
}

// ---------- admin pages (layout "admin") ----------

// AdminLoginView -> admin/login.html.
// Form: POST /admin/login fields: username, password, csrf_token, next.
type AdminLoginView struct {
	Base
	Username string
	Error    string
	Next     string
}

// AdminStats are the dashboard counters.
type AdminStats struct {
	PublishedPosts   int
	DraftPosts       int
	TotalPosts       int
	Projects         int
	FeaturedProjects int
}

// AdminDashboardView -> admin/dashboard.html (ActiveNav "dashboard").
type AdminDashboardView struct {
	Base
	Stats    AdminStats
	Posts    []PostItem    // all posts, newest first (drafts included)
	Projects []ProjectItem // all projects in sort order
}

// AdminProjectsView -> admin/projects.html (ActiveNav "projects").
type AdminProjectsView struct {
	Base
	Projects []ProjectItem
}

// AdminPostsView -> admin/posts.html (ActiveNav "posts").
type AdminPostsView struct {
	Base
	Posts          []PostItem
	PublishedCount int
	DraftCount     int
	Total          int
}

// PostForm holds the editable values of a post (re-populated on validation error).
// Form field names: title, slug, excerpt, content_md, cover_image (URL text),
// cover_file (optional file input), tags (comma separated), status (draft|published),
// published_at (datetime-local, optional), csrf_token.
type PostForm struct {
	ID          int64
	Title       string
	Slug        string
	Excerpt     string
	ContentMD   string
	CoverImage  string
	Tags        string // comma separated
	Status      string // "draft" | "published"
	PublishedAt string // "2006-01-02T15:04" for <input type="datetime-local">
	PublicURL   string // "/blog/{slug}" (or "/blog/{slug}?preview=1" for drafts), "" when new
}

// AdminPostFormView -> admin/post_form.html (ActiveNav "posts").
type AdminPostFormView struct {
	Base
	IsNew     bool
	Action    string // form action: "/admin/posts/new" or "/admin/posts/{id}/edit"
	DeleteURL string // "/admin/posts/{id}/delete" ("" when new)
	Form      PostForm
	Errors    map[string]string // field name -> message; "_form" for general errors
}

// ProjectForm holds the editable values of a project.
// Form field names: title, slug, summary, description_md, tech_stack (comma separated),
// image_url, image_file (optional file input), live_url, repo_url, featured (checkbox value "on"),
// sort_order, csrf_token.
type ProjectForm struct {
	ID            int64
	Title         string
	Slug          string
	Summary       string
	DescriptionMD string
	TechStack     string // comma separated
	ImageURL      string
	LiveURL       string
	RepoURL       string
	Featured      bool
	SortOrder     int
	PublicURL     string // "/projects/{slug}", "" when new
}

// AdminProjectFormView -> admin/project_form.html (ActiveNav "projects").
type AdminProjectFormView struct {
	Base
	IsNew     bool
	Action    string // "/admin/projects/new" or "/admin/projects/{id}/edit"
	DeleteURL string // "/admin/projects/{id}/delete" ("" when new)
	Form      ProjectForm
	Errors    map[string]string
}

// HeroForm holds editable values for /admin/hero.
type HeroForm struct {
	Name           string
	Role           string
	Availability   string
	Tagline        string
	Highlights     string // newline-separated
	Email          string
	Location       string
	WhatsAppURL    string
	GitHubURL      string
	LinkedInURL    string
	ContactHeading string
	ContactText    string
	Avatar         string
	Badges         []data.Badge
}

// AdminHeroView -> admin/hero.html (ActiveNav "hero").
// Forms:
//   - POST /admin/hero (multipart/form-data): csrf_token, name, role, availability, tagline,
//     highlights, email, location, whatsapp_url, github_url, linkedin_url, contact_heading,
//     contact_text, avatar, avatar_file (file), badge_label (repeated), badge_image (repeated),
//     cv_file (optional PDF file).
//   - POST /admin/hero/cv/reset: csrf_token (resets custom uploaded CV to embedded default).
type AdminHeroView struct {
	Base
	Action            string // "/admin/hero"
	ResetCVAction     string // "/admin/hero/cv/reset"
	Form              HeroForm
	HasCustomCV       bool
	CustomCVSize      string
	CustomCVUpdatedAt time.Time
	Errors            map[string]string
}

// SkillGroupForm is one editable skill category row.
type SkillGroupForm struct {
	Category string
	Items    string // comma-separated
}

// ExperienceForm is one editable work experience row.
type ExperienceForm struct {
	Company          string
	Role             string
	Type             string
	Period           string
	Location         string
	Current          bool
	Responsibilities string // newline-separated
}

// EducationForm is one editable education row.
type EducationForm struct {
	Degree      string
	Institution string
	Period      string
	Ongoing     bool
	StatusLabel string
}

// AdminAboutView -> admin/about.html (ActiveNav "about").
// Form: POST /admin/about fields: csrf_token, about,
//
//	skill_category, skill_items (parallel slices),
//	exp_company, exp_role, exp_type, exp_period, exp_location, exp_current ("1"/"0"), exp_responsibilities (parallel slices),
//	edu_degree, edu_institution, edu_period, edu_ongoing ("1"/"0"), edu_status (parallel slices),
//	cert_label, cert_title, cert_field (parallel slices),
//	ach_title, ach_org, ach_organizer, ach_location, ach_date, ach_date_iso, ach_discipline, ach_description (parallel slices).
type AdminAboutView struct {
	Base
	Action         string // "/admin/about"
	About          string
	SkillGroups    []SkillGroupForm
	Experience     []ExperienceForm
	Education      []EducationForm
	Certifications []data.Certification
	Achievements   []data.Achievement
	Errors         map[string]string
}

// AdminAchievementsView -> admin/achievements.html (ActiveNav "achievements").
// Form: POST /admin/achievements fields: csrf_token,
//
//	ach_title, ach_org, ach_organizer, ach_location, ach_date, ach_date_iso, ach_discipline, ach_description (parallel slices).
type AdminAchievementsView struct {
	Base
	Action       string // "/admin/achievements"
	Achievements []data.Achievement
	Errors       map[string]string
}

// ModelOption is one curated Gemini model entry for the settings <select>.
type ModelOption struct {
	ID    string
	Label string
}

// SettingsForm holds editable values for /admin/settings.
type SettingsForm struct {
	HasGeminiKey      bool
	GeminiKeyMask     string
	GeminiModel       string
	AIDefaultLanguage string
	AIAuthorVoice     string
}

// AdminSettingsView -> admin/settings.html (ActiveNav "settings").
// Form: POST /admin/settings fields: csrf_token, gemini_api_key, clear_gemini_key ("1"/"on"),
//
//	gemini_model, ai_default_language ("en"|"id"|"auto"), ai_author_voice.
type AdminSettingsView struct {
	Base
	Action          string // "/admin/settings"
	TestGeminiURL   string // "/admin/settings/test-gemini"
	Form            SettingsForm
	AvailableModels []ModelOption
	Errors          map[string]string
}
