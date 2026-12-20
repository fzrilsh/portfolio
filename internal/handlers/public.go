package handlers

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/fzrilsh/portfolio/internal/db"
	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
)

const (
	blogPageSize      = 9
	conciseFilterCap  = 6
)

// Home serves GET /.
func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		a.renderNotFound(w, r)
		return
	}
	ctx := r.Context()
	profile := a.profiles.Get(ctx)
	projects, err := a.store.ListProjects(ctx, "", true, 4)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	posts, _, err := a.store.ListPosts(ctx, models.PostFilter{OnlyPublic: true, Limit: 3})
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}

	v := view.HomeView{
		Base: a.newBase(r, "home", view.SEO{
			Title:       profile.Name + " | " + profile.Role,
			Description: profile.Tagline,
			Canonical:   view.AbsURL(a.cfg.SiteURL, "/"),
			OGType:      "website",
			OGTitle:     profile.Name + " - " + profile.Role,
			OGImage:     profile.Avatar,
			OGImageAlt:  "Portrait of " + profile.Name,
			JSONLD:      []template.JS{personJSONLD(a.cfg.SiteURL, profile), websiteJSONLD(a.cfg.SiteURL, profile)},
		}),
		FeaturedProjects: toProjectItems(projects),
		LatestPosts:      toPostItems(posts),
	}
	a.render(w, r, http.StatusOK, "pages/home.html", v)
}

// About serves GET /about.
func (a *App) About(w http.ResponseWriter, r *http.Request) {
	profile := a.profiles.Get(r.Context())
	crumbs := []view.Breadcrumb{
		{Name: "Home", URL: "/"},
		{Name: "About"},
	}
	v := view.AboutView{
		Base: a.newBase(r, "about", view.SEO{
			Title:       "About | " + profile.Name,
			Description: "Background, work experience, education, certifications, and national/international Web Technologies awards of " + profile.Name + ".",
			Canonical:   view.AbsURL(a.cfg.SiteURL, "/about"),
			OGType:      "profile",
			OGTitle:     "About " + profile.Name,
			OGImage:     profile.Avatar,
			JSONLD:      []template.JS{personJSONLD(a.cfg.SiteURL, profile), breadcrumbJSONLD(a.cfg.SiteURL, crumbs)},
		}),
	}
	a.render(w, r, http.StatusOK, "pages/about.html", v)
}

// Projects serves GET /projects with optional ?tech= filter.
func (a *App) Projects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	profile := a.profiles.Get(ctx)
	activeTech := strings.TrimSpace(r.URL.Query().Get("tech"))

	projects, err := a.store.ListProjects(ctx, activeTech, false, 0)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	techStats, err := a.store.ListProjectTech(ctx)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}

	title := "Projects | " + profile.Name
	ogTitle := "Projects by " + profile.Name
	desc := "Selected software engineering projects across Go, Laravel, React, Next.js, and PostgreSQL."
	canonical := view.AbsURL(a.cfg.SiteURL, "/projects")
	if activeTech != "" {
		title = activeTech + " Projects | " + profile.Name
		ogTitle = activeTech + " Projects"
		desc = "Portfolio projects built with " + activeTech + " by " + profile.Name + "."
		canonical = view.AbsURL(a.cfg.SiteURL, "/projects?tech="+url.QueryEscape(activeTech))
	}

	crumbs := []view.Breadcrumb{
		{Name: "Home", URL: "/"},
		{Name: "Projects"},
	}
	v := view.ProjectsView{
		Base: a.newBase(r, "projects", view.SEO{
			Title:       title,
			Description: desc,
			Canonical:   canonical,
			OGType:      "website",
			OGTitle:     ogTitle,
			JSONLD:      []template.JS{breadcrumbJSONLD(a.cfg.SiteURL, crumbs)},
		}),
		Projects:    toProjectItems(projects),
		TechFilters: toTopTagCounts(techStats, conciseFilterCap, "/projects", "tech", activeTech),
		ActiveTech:  activeTech,
		ClearURL:    "/projects",
		Total:       len(projects),
	}
	a.render(w, r, http.StatusOK, "pages/projects.html", v)
}

// ProjectDetail serves GET /projects/{slug}.
func (a *App) ProjectDetail(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		a.renderNotFound(w, r)
		return
	}
	ctx := r.Context()
	profile := a.profiles.Get(ctx)
	pr, err := a.store.GetProjectBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		}
		a.renderServerError(w, r, err)
		return
	}

	var descHTML template.HTML
	var toc []view.TOCItem
	if strings.TrimSpace(pr.DescriptionMD) != "" {
		res, err := a.md.Render(pr.DescriptionMD)
		if err == nil {
			descHTML = res.HTML
			toc = res.TOC
		}
	}

	allProjects, err := a.store.ListProjects(ctx, "", false, 0)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	var prevPtr, nextPtr *view.ProjectItem
	var related []view.ProjectItem
	for i, cand := range allProjects {
		if cand.ID == pr.ID {
			if i > 0 {
				it := toProjectItem(allProjects[i-1])
				prevPtr = &it
			}
			if i+1 < len(allProjects) {
				it := toProjectItem(allProjects[i+1])
				nextPtr = &it
			}
			continue
		}
		if len(related) < 3 && sharesAny(pr.TechStack, cand.TechStack) {
			related = append(related, toProjectItem(cand))
		}
	}

	crumbs := []view.Breadcrumb{
		{Name: "Home", URL: "/"},
		{Name: "Projects", URL: "/projects"},
		{Name: pr.Title},
	}
	ogImage := pr.ImageURL
	if ogImage == "" {
		ogImage = profile.Avatar
		if ogImage == "" {
			ogImage = defaultOGImage
		}
	}

	v := view.ProjectDetailView{
		Base: a.newBase(r, "projects", view.SEO{
			Title:       pr.Title + " | Projects | " + profile.Name,
			Description: view.Truncate(pr.Summary, 160),
			Canonical:   view.AbsURL(a.cfg.SiteURL, "/projects/"+url.PathEscape(pr.Slug)),
			OGType:      "website",
			OGTitle:     pr.Title,
			OGImage:     ogImage,
			OGImageAlt:  pr.Title + " project screenshot",
			JSONLD:      []template.JS{projectJSONLD(a.cfg.SiteURL, pr, profile), breadcrumbJSONLD(a.cfg.SiteURL, crumbs)},
		}),
		Project:         toProjectItem(pr),
		DescriptionHTML: descHTML,
		TOC:             toc,
		Breadcrumbs:     crumbs,
		PrevProject:     prevPtr,
		NextProject:     nextPtr,
		Related:         related,
	}
	a.render(w, r, http.StatusOK, "pages/project_detail.html", v)
}

// BlogList serves GET /blog with optional ?q=, ?tag=, and ?page=.
func (a *App) BlogList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	profile := a.profiles.Get(ctx)
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	activeTag := strings.TrimSpace(r.URL.Query().Get("tag"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	posts, total, err := a.store.ListPosts(ctx, models.PostFilter{
		Query:      query,
		Tag:        activeTag,
		OnlyPublic: true,
		Limit:      blogPageSize,
		Offset:     (page - 1) * blogPageSize,
	})
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	tagStats, err := a.store.ListPublicTags(ctx)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}

	title := "Blog | " + profile.Name
	ogTitle := "Blog | " + profile.Name
	desc := "Technical articles on Go, Laravel, React, PostgreSQL, Docker, and system architecture."
	robots := "index,follow"
	canonical := view.AbsURL(a.cfg.SiteURL, "/blog")
	if activeTag != "" {
		title = "#" + activeTag + " Articles | Blog | " + profile.Name
		ogTitle = "#" + activeTag + " Articles"
		canonical = view.AbsURL(a.cfg.SiteURL, "/blog/tags/"+url.PathEscape(strings.ToLower(activeTag)))
	} else if query != "" {
		title = "Search: " + query + " | Blog | " + profile.Name
		ogTitle = "Search: " + query
		robots = "noindex,follow"
	} else if page > 1 {
		title = "Blog - Page " + strconv.Itoa(page) + " | " + profile.Name
		canonical = view.AbsURL(a.cfg.SiteURL, "/blog?page="+strconv.Itoa(page))
	}

	crumbs := []view.Breadcrumb{
		{Name: "Home", URL: "/"},
		{Name: "Blog"},
	}
	v := view.BlogListView{
		Base: a.newBase(r, "blog", view.SEO{
			Title:       title,
			Description: desc,
			Canonical:   canonical,
			OGType:      "website",
			OGTitle:     ogTitle,
			Robots:      robots,
			JSONLD:      []template.JS{breadcrumbJSONLD(a.cfg.SiteURL, crumbs)},
		}),
		Posts:      toPostItems(posts),
		Tags:       toTopTagCounts(tagStats, conciseFilterCap, "/blog/tags", "", activeTag),
		Query:      query,
		ActiveTag:  activeTag,
		Total:      total,
		Pagination: buildPagination("/blog", r.URL.Query(), page, blogPageSize, total),
	}
	a.render(w, r, http.StatusOK, "pages/blog_list.html", v)
}

// BlogPost serves GET /blog/{slug}.
func (a *App) BlogPost(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		a.renderNotFound(w, r)
		return
	}

	isAdmin := false
	if _, ok := a.auth.CurrentSession(r); ok {
		isAdmin = true
	}
	isPreview := isAdmin && r.URL.Query().Get("preview") == "1"

	ctx := r.Context()
	profile := a.profiles.Get(ctx)
	post, err := a.store.GetPostBySlug(ctx, slug, isPreview)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		}
		a.renderServerError(w, r, err)
		return
	}

	rendered, err := a.md.RenderCached(post.ID, post.UpdatedAt, post.ContentMD)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	if post.ReadingTimeMinutes <= 0 {
		post.ReadingTimeMinutes = rendered.ReadingTime
	}

	var prevView, nextView *view.PostItem
	if post.Status == models.StatusPublished {
		prevP, nextP, err := a.store.GetPrevNextPosts(ctx, post)
		if err != nil {
			a.renderServerError(w, r, err)
			return
		}
		if prevP != nil {
			it := toPostItem(*prevP)
			prevView = &it
		}
		if nextP != nil {
			it := toPostItem(*nextP)
			nextView = &it
		}
	}

	relatedModels, err := a.store.ListRelatedPosts(ctx, post, 3)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}

	desc := postExcerpt(post)
	ogImg := post.CoverImage
	if ogImg == "" {
		ogImg = profile.Avatar
		if ogImg == "" {
			ogImg = defaultOGImage
		}
	}
	pub := post.PublishedAt
	if pub.IsZero() {
		pub = post.CreatedAt
	}
	mod := post.UpdatedAt
	if mod.IsZero() {
		mod = pub
	}
	canonical := view.AbsURL(a.cfg.SiteURL, "/blog/"+url.PathEscape(post.Slug))
	crumbs := []view.Breadcrumb{
		{Name: "Home", URL: "/"},
		{Name: "Blog", URL: "/blog"},
		{Name: post.Title},
	}

	robots := "index,follow"
	if post.Status != models.StatusPublished {
		robots = "noindex,nofollow"
	}

	v := view.BlogPostView{
		Base: a.newBase(r, "blog", view.SEO{
			Title:         post.Title + " | " + profile.Name,
			Description:   desc,
			Canonical:     canonical,
			OGType:        "article",
			OGTitle:       post.Title,
			OGImage:       ogImg,
			OGImageAlt:    post.Title,
			PublishedTime: pub.UTC().Format(time.RFC3339),
			ModifiedTime:  mod.UTC().Format(time.RFC3339),
			ArticleTags:   post.Tags,
			Robots:        robots,
			JSONLD:        []template.JS{blogPostingJSONLD(a.cfg.SiteURL, post, desc, ogImg, profile), breadcrumbJSONLD(a.cfg.SiteURL, crumbs)},
		}),
		Post:        toPostItem(post),
		ContentHTML: rendered.HTML,
		TOC:         rendered.TOC,
		Breadcrumbs: crumbs,
		PrevPost:    prevView,
		NextPost:    nextView,
		Related:     toPostItems(relatedModels),
		IsPreview:   isPreview && post.Status != models.StatusPublished,
	}
	a.render(w, r, http.StatusOK, "pages/blog_post.html", v)
}

// TagList serves GET /blog/tags/{tag}.
func (a *App) TagList(w http.ResponseWriter, r *http.Request) {
	tag := strings.TrimSpace(r.PathValue("tag"))
	if tag == "" {
		a.renderNotFound(w, r)
		return
	}
	ctx := r.Context()
	profile := a.profiles.Get(ctx)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}

	posts, total, err := a.store.ListPosts(ctx, models.PostFilter{
		Tag:        tag,
		OnlyPublic: true,
		Limit:      blogPageSize,
		Offset:     (page - 1) * blogPageSize,
	})
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	tagStats, err := a.store.ListPublicTags(ctx)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}

	crumbs := []view.Breadcrumb{
		{Name: "Home", URL: "/"},
		{Name: "Blog", URL: "/blog"},
		{Name: "#" + tag},
	}
	v := view.TagListView{
		Base: a.newBase(r, "blog", view.SEO{
			Title:       "#" + tag + " | Blog | " + profile.Name,
			Description: "Articles tagged with #" + tag + " by " + profile.Name + ".",
			Canonical:   view.AbsURL(a.cfg.SiteURL, "/blog/tags/"+url.PathEscape(strings.ToLower(tag))),
			OGType:      "website",
			OGTitle:     "#" + tag + " Articles",
			JSONLD:      []template.JS{breadcrumbJSONLD(a.cfg.SiteURL, crumbs)},
		}),
		Tag:        tag,
		Posts:      toPostItems(posts),
		Tags:       toTopTagCounts(tagStats, conciseFilterCap, "/blog/tags", "", tag),
		Total:      total,
		Pagination: buildPagination("/blog/tags/"+url.PathEscape(tag), r.URL.Query(), page, blogPageSize, total),
	}
	a.render(w, r, http.StatusOK, "pages/tag_list.html", v)
}

func sharesAny(a, b []string) bool {
	set := make(map[string]struct{}, len(a))
	for _, s := range a {
		set[strings.ToLower(strings.TrimSpace(s))] = struct{}{}
	}
	for _, s := range b {
		if _, ok := set[strings.ToLower(strings.TrimSpace(s))]; ok {
			return true
		}
	}
	return false
}
