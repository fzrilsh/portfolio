package handlers

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/fzrilsh/portfolio/internal/ai"
	"github.com/fzrilsh/portfolio/internal/auth"
	"github.com/fzrilsh/portfolio/internal/config"
	"github.com/fzrilsh/portfolio/internal/data"
	"github.com/fzrilsh/portfolio/internal/markdown"
	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
)

// DataStore defines the persistence operations used by handlers (satisfied by *db.Store).
type DataStore interface {
	Ping(ctx context.Context) error
	ListPosts(ctx context.Context, f models.PostFilter) ([]models.Post, int, error)
	GetPostBySlug(ctx context.Context, slug string, includeDrafts bool) (models.Post, error)
	GetPostByID(ctx context.Context, id int64) (models.Post, error)
	CreatePost(ctx context.Context, p *models.Post) error
	UpdatePost(ctx context.Context, p *models.Post) error
	DeletePost(ctx context.Context, id int64) error
	ListPublicTags(ctx context.Context) ([]models.TagStat, error)
	ListRelatedPosts(ctx context.Context, post models.Post, limit int) ([]models.Post, error)
	GetPrevNextPosts(ctx context.Context, post models.Post) (*models.Post, *models.Post, error)

	ListProjects(ctx context.Context, tech string, featuredOnly bool, limit int) ([]models.Project, error)
	GetProjectBySlug(ctx context.Context, slug string) (models.Project, error)
	GetProjectByID(ctx context.Context, id int64) (models.Project, error)
	CreateProject(ctx context.Context, p *models.Project) error
	UpdateProject(ctx context.Context, p *models.Project) error
	DeleteProject(ctx context.Context, id int64) error
	NextProjectSortOrder(ctx context.Context) (int, error)
	ListProjectTech(ctx context.Context) ([]models.TagStat, error)

	GetDashboardStats(ctx context.Context) (models.DashboardStats, error)

	GetSiteProfile(ctx context.Context) (data.Profile, error)
	SaveSiteProfile(ctx context.Context, p data.Profile) error

	GetAppSettings(ctx context.Context) (map[string]string, error)
	SaveAppSettings(ctx context.Context, kv map[string]string) error
}

// App bundles all handler dependencies.
type App struct {
	cfg          config.Config
	store        DataStore
	profiles     *ProfileStore
	settings     *SettingsStore
	ai           *ai.Client
	auth         *auth.Manager
	md           *markdown.Engine
	renderer     *view.Renderer
	staticFS     fs.FS
	assetVersion string
}

// NewApp constructs an App handler bundle.
func NewApp(
	cfg config.Config,
	store DataStore,
	authMgr *auth.Manager,
	md *markdown.Engine,
	renderer *view.Renderer,
	staticFS fs.FS,
	assetVersion string,
) *App {
	return &App{
		cfg:          cfg,
		store:        store,
		profiles:     NewProfileStore(store),
		settings:     NewSettingsStore(store, cfg.SessionSecret),
		ai:           ai.NewClient(""),
		auth:         authMgr,
		md:           md,
		renderer:     renderer,
		staticFS:     staticFS,
		assetVersion: assetVersion,
	}
}

func (a *App) render(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	if err := a.renderer.Render(w, status, name, data); err != nil {
		slog.Error("render template", "template", name, "path", r.URL.Path, "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func (a *App) renderNotFound(w http.ResponseWriter, r *http.Request) {
	v := view.NotFoundView{
		Base: a.newBase(r, "", view.SEO{
			Title:       "Page Not Found | Fazril Syaveral Hillaby",
			Description: "The page you requested could not be found.",
			Canonical:   view.AbsURL(a.cfg.SiteURL, r.URL.Path),
			OGType:      "website",
			OGTitle:     "Page Not Found",
			Robots:      "noindex,nofollow",
		}),
		StatusCode: http.StatusNotFound,
		Heading:    "Page not found",
		Message:    "The page or article you are looking for does not exist or may have been moved.",
	}
	a.render(w, r, http.StatusNotFound, "pages/not_found.html", v)
}

func (a *App) renderServerError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("handler error", "path", r.URL.Path, "err", err)
	v := view.NotFoundView{
		Base: a.newBase(r, "", view.SEO{
			Title:       "Server Error | Fazril Syaveral Hillaby",
			Description: "An unexpected error occurred while processing your request.",
			Canonical:   view.AbsURL(a.cfg.SiteURL, r.URL.Path),
			OGType:      "website",
			OGTitle:     "Server Error",
			Robots:      "noindex,nofollow",
		}),
		StatusCode: http.StatusInternalServerError,
		Heading:    "Something went wrong",
		Message:    "An unexpected error occurred on our server. Please try again in a moment.",
	}
	a.render(w, r, http.StatusInternalServerError, "pages/not_found.html", v)
}

func toProjectItem(p models.Project) view.ProjectItem {
	return view.ProjectItem{
		ID:        p.ID,
		Slug:      p.Slug,
		Title:     p.Title,
		Summary:   p.Summary,
		TechStack: p.TechStack,
		ImageURL:  p.ImageURL,
		LiveURL:   p.LiveURL,
		RepoURL:   p.RepoURL,
		Featured:  p.Featured,
		SortOrder: p.SortOrder,
		URL:       "/projects/" + url.PathEscape(p.Slug),
		UpdatedAt: p.UpdatedAt,
	}
}

func toProjectItems(list []models.Project) []view.ProjectItem {
	out := make([]view.ProjectItem, 0, len(list))
	for _, p := range list {
		out = append(out, toProjectItem(p))
	}
	return out
}

func toPostItem(p models.Post) view.PostItem {
	pub := p.PublishedAt
	if pub.IsZero() {
		pub = p.CreatedAt
	}
	rt := p.ReadingTimeMinutes
	if rt < 1 {
		rt = 1
	}
	return view.PostItem{
		ID:          p.ID,
		Slug:        p.Slug,
		Title:       p.Title,
		Excerpt:     postExcerpt(p),
		CoverImage:  p.CoverImage,
		Tags:        p.Tags,
		Status:      string(p.Status),
		ReadingTime: rt,
		PublishedAt: pub,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
		URL:         "/blog/" + url.PathEscape(p.Slug),
		EditURL:     "/admin/posts/" + strconv.FormatInt(p.ID, 10) + "/edit",
	}
}

func toPostItems(list []models.Post) []view.PostItem {
	out := make([]view.PostItem, 0, len(list))
	for _, p := range list {
		out = append(out, toPostItem(p))
	}
	return out
}

func toTagCounts(stats []models.TagStat, basePath string, queryParam string, active string) []view.TagCount {
	out := make([]view.TagCount, 0, len(stats))
	for _, st := range stats {
		var u string
		if queryParam != "" {
			u = basePath + "?" + queryParam + "=" + url.QueryEscape(st.Name)
		} else {
			u = strings.TrimRight(basePath, "/") + "/" + url.PathEscape(st.Name)
		}
		out = append(out, view.TagCount{
			Name:   st.Name,
			Slug:   models.Slugify(st.Name),
			Count:  st.Count,
			URL:    u,
			Active: active != "" && strings.EqualFold(st.Name, active),
		})
	}
	return out
}

func toTopTagCounts(stats []models.TagStat, limit int, basePath, queryParam, active string) []view.TagCount {
	all := toTagCounts(stats, basePath, queryParam, active)
	if limit <= 0 || len(all) <= limit {
		return all
	}
	top := make([]view.TagCount, 0, limit+1)
	activeIncluded := active == ""
	for i := 0; i < limit; i++ {
		if all[i].Active {
			activeIncluded = true
		}
		top = append(top, all[i])
	}
	if !activeIncluded {
		for _, tc := range all[limit:] {
			if tc.Active {
				top = append(top, tc)
				break
			}
		}
	}
	return top
}

func buildPagination(basePath string, q url.Values, page, pageSize, total int) view.Pagination {
	if pageSize <= 0 {
		pageSize = 9
	}
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}
	pageURL := func(p int) string {
		cp := url.Values{}
		for k, vs := range q {
			if k == "page" {
				continue
			}
			for _, v := range vs {
				if strings.TrimSpace(v) != "" {
					cp.Add(k, v)
				}
			}
		}
		if p > 1 {
			cp.Set("page", strconv.Itoa(p))
		}
		enc := cp.Encode()
		if enc == "" {
			return basePath
		}
		return basePath + "?" + enc
	}

	pages := make([]view.PageLink, 0, totalPages)
	for i := 1; i <= totalPages; i++ {
		pages = append(pages, view.PageLink{
			Number:  i,
			URL:     pageURL(i),
			Current: i == page,
		})
	}
	pg := view.Pagination{
		Page:       page,
		TotalPages: totalPages,
		Total:      total,
		HasPrev:    page > 1,
		HasNext:    page < totalPages,
		Pages:      pages,
	}
	if pg.HasPrev {
		pg.PrevURL = pageURL(page - 1)
	}
	if pg.HasNext {
		pg.NextURL = pageURL(page + 1)
	}
	return pg
}

func nowOrZero(s string) time.Time {
	if strings.TrimSpace(s) == "" {
		return time.Time{}
	}
	t, err := time.Parse("2006-01-02T15:04", s)
	if err != nil {
		return time.Time{}
	}
	return t
}
