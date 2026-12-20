package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/fzrilsh/portfolio/internal/auth"
	"github.com/fzrilsh/portfolio/internal/db"
	"github.com/fzrilsh/portfolio/internal/markdown"
	"github.com/fzrilsh/portfolio/internal/models"
	"github.com/fzrilsh/portfolio/internal/view"
)

const maxUploadBytes = 10 << 20 // 10 MB

func (a *App) adminBase(r *http.Request, w http.ResponseWriter, activeNav, title string) view.Base {
	b := a.newBase(r, activeNav, view.SEO{
		Title:     title + " | Admin | Fazril Syaveral Hillaby",
		Canonical: view.AbsURL(a.cfg.SiteURL, r.URL.Path),
		OGType:    "website",
		OGTitle:   title,
		Robots:    "noindex,nofollow",
	})
	b.CSRFToken = a.auth.EnsureCSRF(w, r)
	b.AIEnabled = strings.TrimSpace(a.settings.Get(r.Context()).GeminiAPIKey) != ""
	if f := r.URL.Query().Get("flash"); f != "" {
		b.Flash = flashText(f)
	}
	return b
}

func flashText(code string) string {
	switch code {
	case "post_created":
		return "Post created."
	case "post_updated":
		return "Post updated."
	case "post_deleted":
		return "Post deleted."
	case "project_created":
		return "Project created."
	case "project_updated":
		return "Project updated."
	case "project_deleted":
		return "Project deleted."
	case "hero_updated":
		return "Hero, Contact, and CV settings saved."
	case "cv_reset":
		return "Custom CV removed. Reverted to default CV PDF."
	case "about_updated":
		return "About Me content saved."
	case "achievements_updated":
		return "Achievements and awards saved."
	case "settings_updated":
		return "AI Copywriter settings saved."
	default:
		return ""
	}
}

func (a *App) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.auth.CurrentSession(r); !ok {
			if r.Header.Get("X-Requested-With") == "fetch" ||
				r.URL.Path == "/admin/upload" ||
				r.URL.Path == "/admin/preview" ||
				r.URL.Path == "/admin/ai/copywrite" ||
				r.URL.Path == "/admin/settings/test-gemini" {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			nextURL := r.URL.RequestURI()
			http.Redirect(w, r, "/admin/login?next="+url.QueryEscape(nextURL), http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

// AdminLoginGET serves GET /admin/login.
func (a *App) AdminLoginGET(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.auth.CurrentSession(r); ok {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	v := view.AdminLoginView{
		Base: a.adminBase(r, w, "", "Admin Login"),
		Next: safeNextPath(r.URL.Query().Get("next")),
	}
	a.render(w, r, http.StatusOK, "admin/login.html", v)
}

// AdminLoginPOST handles POST /admin/login.
func (a *App) AdminLoginPOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form submission", http.StatusBadRequest)
		return
	}
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	nextPath := safeNextPath(r.FormValue("next"))

	token, _, err := a.auth.Authenticate(r.Context(), auth.ClientIP(r), username, password)
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, auth.ErrRateLimited) {
			status = http.StatusTooManyRequests
		}
		v := view.AdminLoginView{
			Base:     a.adminBase(r, w, "", "Admin Login"),
			Username: username,
			Error:    err.Error(),
			Next:     nextPath,
		}
		a.render(w, r, status, "admin/login.html", v)
		return
	}

	a.auth.SetSessionCookie(w, token)
	if nextPath == "" {
		nextPath = "/admin"
	}
	http.Redirect(w, r, nextPath, http.StatusSeeOther)
}

// AdminLogout handles POST /admin/logout.
func (a *App) AdminLogout(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	a.auth.ClearSession(w, r)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// AdminDashboard serves GET /admin.
func (a *App) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, err := a.store.GetDashboardStats(ctx)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	posts, _, err := a.store.ListPosts(ctx, models.PostFilter{OnlyPublic: false})
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	projects, err := a.store.ListProjects(ctx, "", false, 0)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}

	v := view.AdminDashboardView{
		Base: a.adminBase(r, w, "dashboard", "Dashboard"),
		Stats: view.AdminStats{
			PublishedPosts:   stats.PublishedPosts,
			DraftPosts:       stats.DraftPosts,
			TotalPosts:       stats.TotalPosts,
			Projects:         stats.Projects,
			FeaturedProjects: stats.FeaturedProjects,
		},
		Posts:    toPostItems(posts),
		Projects: toProjectItems(projects),
	}
	a.render(w, r, http.StatusOK, "admin/dashboard.html", v)
}

// ---------- Posts CRUD ----------

// AdminPosts serves GET /admin/posts.
func (a *App) AdminPosts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	posts, _, err := a.store.ListPosts(ctx, models.PostFilter{OnlyPublic: false})
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	pubCount, draftCount := 0, 0
	for _, p := range posts {
		if p.Status == models.StatusPublished {
			pubCount++
		} else {
			draftCount++
		}
	}
	v := view.AdminPostsView{
		Base:           a.adminBase(r, w, "posts", "Blog Posts"),
		Posts:          toPostItems(posts),
		PublishedCount: pubCount,
		DraftCount:     draftCount,
		Total:          len(posts),
	}
	a.render(w, r, http.StatusOK, "admin/posts.html", v)
}

// AdminPostNewGET serves GET /admin/posts/new.
func (a *App) AdminPostNewGET(w http.ResponseWriter, r *http.Request) {
	v := view.AdminPostFormView{
		Base:   a.adminBase(r, w, "posts", "New Post"),
		IsNew:  true,
		Action: "/admin/posts/new",
		Form: view.PostForm{
			Status: string(models.StatusDraft),
		},
		Errors: map[string]string{},
	}
	a.render(w, r, http.StatusOK, "admin/post_form.html", v)
}

// AdminPostNewPOST handles POST /admin/posts/new.
func (a *App) AdminPostNewPOST(w http.ResponseWriter, r *http.Request) {
	a.savePostForm(w, r, 0, true)
}

// AdminPostEditGET serves GET /admin/posts/{id}/edit.
func (a *App) AdminPostEditGET(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.renderNotFound(w, r)
		return
	}
	p, err := a.store.GetPostByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		}
		a.renderServerError(w, r, err)
		return
	}
	pubStr := ""
	if !p.PublishedAt.IsZero() {
		pubStr = p.PublishedAt.Local().Format("2006-01-02T15:04")
	}
	pubURL := "/blog/" + url.PathEscape(p.Slug)
	if p.Status != models.StatusPublished {
		pubURL += "?preview=1"
	}

	v := view.AdminPostFormView{
		Base:      a.adminBase(r, w, "posts", "Edit Post"),
		IsNew:     false,
		Action:    fmt.Sprintf("/admin/posts/%d/edit", p.ID),
		DeleteURL: fmt.Sprintf("/admin/posts/%d/delete", p.ID),
		Form: view.PostForm{
			ID:          p.ID,
			Title:       p.Title,
			Slug:        p.Slug,
			Excerpt:     p.Excerpt,
			ContentMD:   p.ContentMD,
			CoverImage:  p.CoverImage,
			Tags:        strings.Join(p.Tags, ", "),
			Status:      string(p.Status),
			PublishedAt: pubStr,
			PublicURL:   pubURL,
		},
		Errors: map[string]string{},
	}
	a.render(w, r, http.StatusOK, "admin/post_form.html", v)
}

// AdminPostEditPOST handles POST /admin/posts/{id}/edit.
func (a *App) AdminPostEditPOST(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.renderNotFound(w, r)
		return
	}
	a.savePostForm(w, r, id, false)
}

func (a *App) savePostForm(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := parseMultipartOrForm(w, r); err != nil {
		http.Error(w, "Invalid form request", http.StatusBadRequest)
		return
	}
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	form := view.PostForm{
		ID:          id,
		Title:       strings.TrimSpace(r.FormValue("title")),
		Slug:        strings.TrimSpace(r.FormValue("slug")),
		Excerpt:     strings.TrimSpace(r.FormValue("excerpt")),
		ContentMD:   r.FormValue("content_md"),
		CoverImage:  strings.TrimSpace(r.FormValue("cover_image")),
		Tags:        strings.TrimSpace(r.FormValue("tags")),
		Status:      strings.TrimSpace(r.FormValue("status")),
		PublishedAt: strings.TrimSpace(r.FormValue("published_at")),
	}
	if form.Status != string(models.StatusPublished) {
		form.Status = string(models.StatusDraft)
	}

	errs := map[string]string{}
	if form.Title == "" {
		errs["title"] = "Title is required."
	}
	if strings.TrimSpace(form.ContentMD) == "" {
		errs["content_md"] = "Content is required."
	}

	if form.Slug == "" && form.Title != "" {
		form.Slug = models.Slugify(form.Title)
	} else if form.Slug != "" {
		form.Slug = models.Slugify(form.Slug)
	}

	// Optional direct cover file upload in the post form.
	if uploadedURL, err := a.saveUploadedFormFile(r, "cover_file"); err != nil {
		errs["cover_image"] = err.Error()
	} else if uploadedURL != "" {
		form.CoverImage = uploadedURL
	}

	action := "/admin/posts/new"
	deleteURL := ""
	titleLabel := "New Post"
	if !isNew {
		action = fmt.Sprintf("/admin/posts/%d/edit", id)
		deleteURL = fmt.Sprintf("/admin/posts/%d/delete", id)
		titleLabel = "Edit Post"
		if form.Slug != "" {
			form.PublicURL = "/blog/" + url.PathEscape(form.Slug)
			if form.Status != string(models.StatusPublished) {
				form.PublicURL += "?preview=1"
			}
		}
	}

	if len(errs) > 0 {
		v := view.AdminPostFormView{
			Base:      a.adminBase(r, w, "posts", titleLabel),
			IsNew:     isNew,
			Action:    action,
			DeleteURL: deleteURL,
			Form:      form,
			Errors:    errs,
		}
		a.render(w, r, http.StatusUnprocessableEntity, "admin/post_form.html", v)
		return
	}

	pubAt := nowOrZero(form.PublishedAt)
	if pubAt.IsZero() && form.Status == string(models.StatusPublished) {
		if !isNew {
			if existing, err := a.store.GetPostByID(r.Context(), id); err == nil && !existing.PublishedAt.IsZero() {
				pubAt = existing.PublishedAt
			}
		}
		if pubAt.IsZero() {
			pubAt = time.Now().UTC()
		}
	}

	post := models.Post{
		ID:                 id,
		Slug:               form.Slug,
		Title:              form.Title,
		Excerpt:            form.Excerpt,
		ContentMD:          form.ContentMD,
		CoverImage:         form.CoverImage,
		Tags:               models.ParseCSVList(form.Tags),
		Status:             models.PostStatus(form.Status),
		ReadingTimeMinutes: markdown.ReadingTime(form.ContentMD),
		PublishedAt:        pubAt,
	}

	var saveErr error
	if isNew {
		saveErr = a.store.CreatePost(r.Context(), &post)
	} else {
		saveErr = a.store.UpdatePost(r.Context(), &post)
	}
	if saveErr != nil {
		if isUniqueViolation(saveErr) {
			errs["slug"] = "A post with this slug already exists."
		} else if errors.Is(saveErr, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		} else {
			errs["_form"] = "Failed to save post: " + saveErr.Error()
		}
		v := view.AdminPostFormView{
			Base:      a.adminBase(r, w, "posts", titleLabel),
			IsNew:     isNew,
			Action:    action,
			DeleteURL: deleteURL,
			Form:      form,
			Errors:    errs,
		}
		a.render(w, r, http.StatusUnprocessableEntity, "admin/post_form.html", v)
		return
	}

	a.md.Invalidate(post.ID)
	flash := "post_updated"
	if isNew {
		flash = "post_created"
	}
	http.Redirect(w, r, "/admin/posts?flash="+flash, http.StatusSeeOther)
}

// AdminPostDelete handles POST /admin/posts/{id}/delete.
func (a *App) AdminPostDelete(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.renderNotFound(w, r)
		return
	}
	if err := a.store.DeletePost(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		}
		a.renderServerError(w, r, err)
		return
	}
	a.md.Invalidate(id)
	http.Redirect(w, r, "/admin/posts?flash=post_deleted", http.StatusSeeOther)
}

// ---------- Markdown Preview & Image Upload ----------

// AdminPreview handles POST /admin/preview and returns an HTML fragment.
func (a *App) AdminPreview(w http.ResponseWriter, r *http.Request) {
	ct := r.Header.Get("Content-Type")
	var contentMD string
	if strings.Contains(ct, "application/json") {
		if !a.auth.ValidateCSRF(r) {
			http.Error(w, "Invalid CSRF token", http.StatusForbidden)
			return
		}
		var payload struct {
			ContentMD string `json:"content_md"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&payload); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		contentMD = payload.ContentMD
	} else {
		if err := parseMultipartOrForm(w, r); err != nil {
			http.Error(w, "Invalid form", http.StatusBadRequest)
			return
		}
		if !a.auth.ValidateCSRF(r) {
			http.Error(w, "Invalid CSRF token", http.StatusForbidden)
			return
		}
		contentMD = r.FormValue("content_md")
	}

	res, err := a.md.Render(contentMD)
	if err != nil {
		http.Error(w, "Render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, string(res.HTML))
}

// AdminUpload handles POST /admin/upload (max 10MB, image MIME validation) -> JSON {"url":"/uploads/..."}.
func (a *App) AdminUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Upload exceeds 10MB limit or is malformed.")
		return
	}
	if !a.auth.ValidateCSRF(r) {
		writeJSONError(w, http.StatusForbidden, "Invalid CSRF token.")
		return
	}

	urlPath, err := a.saveUploadedFormFile(r, "image", "file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if urlPath == "" {
		writeJSONError(w, http.StatusBadRequest, "No image file provided.")
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]string{"url": urlPath})
}

func (a *App) saveUploadedFormFile(r *http.Request, fieldNames ...string) (string, error) {
	if r.MultipartForm == nil {
		return "", nil
	}
	var file io.ReadCloser
	var found bool
	for _, name := range fieldNames {
		f, _, err := r.FormFile(name)
		if err == nil {
			file = f
			found = true
			break
		}
	}
	if !found {
		return "", nil
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil {
		return "", fmt.Errorf("read upload: %w", err)
	}
	if len(data) == 0 {
		return "", nil
	}
	if len(data) > maxUploadBytes {
		return "", errors.New("image exceeds 10MB limit")
	}

	mime := http.DetectContentType(data)
	var ext string
	switch mime {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	default:
		return "", fmt.Errorf("unsupported image type %q (allowed: png, jpeg, webp, gif)", mime)
	}

	if err := os.MkdirAll(a.cfg.UploadsDir, 0o755); err != nil {
		return "", fmt.Errorf("create uploads dir: %w", err)
	}
	randBytes := make([]byte, 8)
	_, _ = rand.Read(randBytes)
	filename := fmt.Sprintf("%d-%s%s", time.Now().UTC().Unix(), hex.EncodeToString(randBytes), ext)
	dst := filepath.Join(a.cfg.UploadsDir, filename)
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return "", fmt.Errorf("write uploaded file: %w", err)
	}
	return "/uploads/" + filename, nil
}

// ---------- Projects CRUD ----------

// AdminProjects serves GET /admin/projects.
func (a *App) AdminProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := a.store.ListProjects(r.Context(), "", false, 0)
	if err != nil {
		a.renderServerError(w, r, err)
		return
	}
	v := view.AdminProjectsView{
		Base:     a.adminBase(r, w, "projects", "Projects"),
		Projects: toProjectItems(projects),
	}
	a.render(w, r, http.StatusOK, "admin/projects.html", v)
}

// AdminProjectNewGET serves GET /admin/projects/new.
func (a *App) AdminProjectNewGET(w http.ResponseWriter, r *http.Request) {
	nextOrder, err := a.store.NextProjectSortOrder(r.Context())
	if err != nil || nextOrder <= 0 {
		nextOrder = 1
	}
	v := view.AdminProjectFormView{
		Base:   a.adminBase(r, w, "projects", "New Project"),
		IsNew:  true,
		Action: "/admin/projects/new",
		Form:   view.ProjectForm{SortOrder: nextOrder},
		Errors: map[string]string{},
	}
	a.render(w, r, http.StatusOK, "admin/project_form.html", v)
}

// AdminProjectNewPOST handles POST /admin/projects/new.
func (a *App) AdminProjectNewPOST(w http.ResponseWriter, r *http.Request) {
	a.saveProjectForm(w, r, 0, true)
}

// AdminProjectEditGET serves GET /admin/projects/{id}/edit.
func (a *App) AdminProjectEditGET(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.renderNotFound(w, r)
		return
	}
	pr, err := a.store.GetProjectByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		}
		a.renderServerError(w, r, err)
		return
	}
	v := view.AdminProjectFormView{
		Base:      a.adminBase(r, w, "projects", "Edit Project"),
		IsNew:     false,
		Action:    fmt.Sprintf("/admin/projects/%d/edit", pr.ID),
		DeleteURL: fmt.Sprintf("/admin/projects/%d/delete", pr.ID),
		Form: view.ProjectForm{
			ID:            pr.ID,
			Title:         pr.Title,
			Slug:          pr.Slug,
			Summary:       pr.Summary,
			DescriptionMD: pr.DescriptionMD,
			TechStack:     strings.Join(pr.TechStack, ", "),
			ImageURL:      pr.ImageURL,
			LiveURL:       pr.LiveURL,
			RepoURL:       pr.RepoURL,
			Featured:      pr.Featured,
			SortOrder:     pr.SortOrder,
			PublicURL:     "/projects/" + url.PathEscape(pr.Slug),
		},
		Errors: map[string]string{},
	}
	a.render(w, r, http.StatusOK, "admin/project_form.html", v)
}

// AdminProjectEditPOST handles POST /admin/projects/{id}/edit.
func (a *App) AdminProjectEditPOST(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.renderNotFound(w, r)
		return
	}
	a.saveProjectForm(w, r, id, false)
}

func (a *App) saveProjectForm(w http.ResponseWriter, r *http.Request, id int64, isNew bool) {
	if err := parseMultipartOrForm(w, r); err != nil {
		http.Error(w, "Invalid form request", http.StatusBadRequest)
		return
	}
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}

	sortOrder, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("sort_order")))
	featuredVal := strings.ToLower(strings.TrimSpace(r.FormValue("featured")))
	form := view.ProjectForm{
		ID:            id,
		Title:         strings.TrimSpace(r.FormValue("title")),
		Slug:          strings.TrimSpace(r.FormValue("slug")),
		Summary:       strings.TrimSpace(r.FormValue("summary")),
		DescriptionMD: r.FormValue("description_md"),
		TechStack:     strings.TrimSpace(r.FormValue("tech_stack")),
		ImageURL:      strings.TrimSpace(r.FormValue("image_url")),
		LiveURL:       strings.TrimSpace(r.FormValue("live_url")),
		RepoURL:       strings.TrimSpace(r.FormValue("repo_url")),
		Featured:      featuredVal == "on" || featuredVal == "true" || featuredVal == "1",
		SortOrder:     sortOrder,
	}

	errs := map[string]string{}
	if form.Title == "" {
		errs["title"] = "Title is required."
	}
	if form.Summary == "" {
		errs["summary"] = "Summary is required."
	}
	if form.Slug == "" && form.Title != "" {
		form.Slug = models.Slugify(form.Title)
	} else if form.Slug != "" {
		form.Slug = models.Slugify(form.Slug)
	}

	if uploadedURL, err := a.saveUploadedFormFile(r, "image_file"); err != nil {
		errs["image_url"] = err.Error()
	} else if uploadedURL != "" {
		form.ImageURL = uploadedURL
	}

	action := "/admin/projects/new"
	deleteURL := ""
	titleLabel := "New Project"
	if !isNew {
		action = fmt.Sprintf("/admin/projects/%d/edit", id)
		deleteURL = fmt.Sprintf("/admin/projects/%d/delete", id)
		titleLabel = "Edit Project"
		if form.Slug != "" {
			form.PublicURL = "/projects/" + url.PathEscape(form.Slug)
		}
	}

	if len(errs) > 0 {
		v := view.AdminProjectFormView{
			Base:      a.adminBase(r, w, "projects", titleLabel),
			IsNew:     isNew,
			Action:    action,
			DeleteURL: deleteURL,
			Form:      form,
			Errors:    errs,
		}
		a.render(w, r, http.StatusUnprocessableEntity, "admin/project_form.html", v)
		return
	}

	pr := models.Project{
		ID:            id,
		Slug:          form.Slug,
		Title:         form.Title,
		Summary:       form.Summary,
		DescriptionMD: form.DescriptionMD,
		TechStack:     models.ParseCSVList(form.TechStack),
		ImageURL:      form.ImageURL,
		LiveURL:       form.LiveURL,
		RepoURL:       form.RepoURL,
		Featured:      form.Featured,
		SortOrder:     form.SortOrder,
	}

	var saveErr error
	if isNew {
		saveErr = a.store.CreateProject(r.Context(), &pr)
	} else {
		saveErr = a.store.UpdateProject(r.Context(), &pr)
	}
	if saveErr != nil {
		if isUniqueViolation(saveErr) {
			errs["slug"] = "A project with this slug already exists."
		} else if errors.Is(saveErr, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		} else {
			errs["_form"] = "Failed to save project: " + saveErr.Error()
		}
		v := view.AdminProjectFormView{
			Base:      a.adminBase(r, w, "projects", titleLabel),
			IsNew:     isNew,
			Action:    action,
			DeleteURL: deleteURL,
			Form:      form,
			Errors:    errs,
		}
		a.render(w, r, http.StatusUnprocessableEntity, "admin/project_form.html", v)
		return
	}

	flash := "project_updated"
	if isNew {
		flash = "project_created"
	}
	http.Redirect(w, r, "/admin/projects?flash="+flash, http.StatusSeeOther)
}

// AdminProjectDelete handles POST /admin/projects/{id}/delete.
func (a *App) AdminProjectDelete(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if !a.auth.ValidateCSRF(r) {
		http.Error(w, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.renderNotFound(w, r)
		return
	}
	if err := a.store.DeleteProject(r.Context(), id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			a.renderNotFound(w, r)
			return
		}
		a.renderServerError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/projects?flash=project_deleted", http.StatusSeeOther)
}

// ---------- Helpers ----------

func parseMultipartOrForm(w http.ResponseWriter, r *http.Request) error {
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
		return r.ParseMultipartForm(maxUploadBytes)
	}
	return r.ParseForm()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func safeNextPath(next string) string {
	next = strings.TrimSpace(next)
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return ""
	}
	return next
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
