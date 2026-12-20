// Package models defines the PostgreSQL domain types and slug helpers.
package models

import (
	"regexp"
	"strings"
	"time"
)

// PostStatus represents a blog post publication state.
type PostStatus string

const (
	StatusDraft     PostStatus = "draft"
	StatusPublished PostStatus = "published"
)

// Post represents a row in the `posts` table.
type Post struct {
	ID                 int64
	Slug               string
	Title              string
	Excerpt            string
	ContentMD          string
	CoverImage         string
	Tags               []string
	Status             PostStatus
	ReadingTimeMinutes int
	PublishedAt        time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Project represents a row in the `projects` table.
type Project struct {
	ID            int64
	Slug          string
	Title         string
	Summary       string
	DescriptionMD string
	TechStack     []string
	ImageURL      string
	LiveURL       string
	RepoURL       string
	Featured      bool
	SortOrder     int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// AdminUser represents a row in `admin_users`.
type AdminUser struct {
	ID           int64
	Username     string
	PasswordHash string
	CreatedAt    time.Time
}

// AdminSession represents a row in `admin_sessions`.
type AdminSession struct {
	TokenHash string
	UserID    int64
	Username  string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// PostFilter filters blog post queries.
type PostFilter struct {
	Query      string
	Tag        string
	OnlyPublic bool
	Limit      int
	Offset     int
}

// TagStat represents a tag or technology with its item count.
type TagStat struct {
	Name  string
	Count int
}

// DashboardStats holds aggregate counts for the admin dashboard.
type DashboardStats struct {
	PublishedPosts   int
	DraftPosts       int
	TotalPosts       int
	Projects         int
	FeaturedProjects int
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify converts an arbitrary title or tag into a URL-safe lowercase slug.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonAlnumRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "untitled"
	}
	return s
}

// ParseCSVList splits a comma-separated string into trimmed, deduplicated items.
func ParseCSVList(raw string) []string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, p)
	}
	return out
}
