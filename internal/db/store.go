// Package db provides PostgreSQL connection pooling, embedded SQL migrations,
// idempotent seeding, and typed data access methods.
package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fzrilsh/portfolio/internal/data"
	"github.com/fzrilsh/portfolio/internal/models"
)

// ErrNotFound is returned when a requested record does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps a pgxpool.Pool.
type Store struct {
	pool *pgxpool.Pool
}

// NewPool creates a small pgxpool (MaxConns=5) and verifies connectivity.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 5
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// NewStore returns a Store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping checks database liveness.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// Close closes the underlying pool.
func (s *Store) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

// ---------- Posts ----------

func scanPost(row pgx.Row) (models.Post, error) {
	var p models.Post
	var pubAt *time.Time
	var tags []string
	err := row.Scan(
		&p.ID, &p.Slug, &p.Title, &p.Excerpt, &p.ContentMD, &p.CoverImage,
		&tags, &p.Status, &p.ReadingTimeMinutes, &pubAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.Post{}, ErrNotFound
		}
		return models.Post{}, err
	}
	if tags == nil {
		tags = []string{}
	}
	p.Tags = tags
	if pubAt != nil {
		p.PublishedAt = *pubAt
	}
	return p, nil
}

const postCols = `id, slug, title, excerpt, content_md, cover_image, tags, status, reading_time_minutes, published_at, created_at, updated_at`

func (s *Store) CountPosts(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM posts`).Scan(&n)
	return n, err
}

func (s *Store) UpsertPostSeed(ctx context.Context, p models.Post) error {
	var pubAt any
	if !p.PublishedAt.IsZero() {
		pubAt = p.PublishedAt
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO posts (slug, title, excerpt, content_md, cover_image, tags, status, reading_time_minutes, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (slug) DO NOTHING
	`, p.Slug, p.Title, p.Excerpt, p.ContentMD, p.CoverImage, p.Tags, string(p.Status), p.ReadingTimeMinutes, pubAt)
	return err
}

func (s *Store) ListPosts(ctx context.Context, f models.PostFilter) ([]models.Post, int, error) {
	var conds []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if f.OnlyPublic {
		conds = append(conds, `status = 'published'`)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		ph := addArg("%" + q + "%")
		conds = append(conds, fmt.Sprintf(`(title ILIKE %s OR excerpt ILIKE %s OR content_md ILIKE %s)`, ph, ph, ph))
	}
	if tag := strings.TrimSpace(f.Tag); tag != "" {
		ph := addArg(strings.ToLower(tag))
		conds = append(conds, fmt.Sprintf(`EXISTS (SELECT 1 FROM unnest(tags) t WHERE lower(t) = %s)`, ph))
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM posts `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limitClause := ""
	if f.Limit > 0 {
		limitClause = fmt.Sprintf(" LIMIT %s OFFSET %s", addArg(f.Limit), addArg(max(0, f.Offset)))
	}

	query := fmt.Sprintf(`
		SELECT %s FROM posts %s
		ORDER BY COALESCE(published_at, created_at) DESC, id DESC
		%s
	`, postCols, where, limitClause)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []models.Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, p)
	}
	return list, total, rows.Err()
}

func (s *Store) GetPostBySlug(ctx context.Context, slug string, includeDrafts bool) (models.Post, error) {
	q := `SELECT ` + postCols + ` FROM posts WHERE slug = $1`
	if !includeDrafts {
		q += ` AND status = 'published'`
	}
	return scanPost(s.pool.QueryRow(ctx, q, slug))
}

func (s *Store) GetPostByID(ctx context.Context, id int64) (models.Post, error) {
	return scanPost(s.pool.QueryRow(ctx, `SELECT `+postCols+` FROM posts WHERE id = $1`, id))
}

func (s *Store) CreatePost(ctx context.Context, p *models.Post) error {
	var pubAt any
	if !p.PublishedAt.IsZero() {
		pubAt = p.PublishedAt
	} else if p.Status == models.StatusPublished {
		pubAt = time.Now().UTC()
	}
	var resPub *time.Time
	err := s.pool.QueryRow(ctx, `
		INSERT INTO posts (slug, title, excerpt, content_md, cover_image, tags, status, reading_time_minutes, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, published_at, created_at, updated_at
	`, p.Slug, p.Title, p.Excerpt, p.ContentMD, p.CoverImage, p.Tags, string(p.Status), p.ReadingTimeMinutes, pubAt).
		Scan(&p.ID, &resPub, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return err
	}
	if resPub != nil {
		p.PublishedAt = *resPub
	}
	return nil
}

func (s *Store) UpdatePost(ctx context.Context, p *models.Post) error {
	var pubAt any
	if !p.PublishedAt.IsZero() {
		pubAt = p.PublishedAt
	} else if p.Status == models.StatusPublished {
		pubAt = time.Now().UTC()
	}
	var resPub *time.Time
	err := s.pool.QueryRow(ctx, `
		UPDATE posts
		SET slug = $2, title = $3, excerpt = $4, content_md = $5, cover_image = $6,
		    tags = $7, status = $8, reading_time_minutes = $9, published_at = $10, updated_at = NOW()
		WHERE id = $1
		RETURNING published_at, updated_at
	`, p.ID, p.Slug, p.Title, p.Excerpt, p.ContentMD, p.CoverImage, p.Tags, string(p.Status), p.ReadingTimeMinutes, pubAt).
		Scan(&resPub, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if resPub != nil {
		p.PublishedAt = *resPub
	}
	return nil
}

func (s *Store) DeletePost(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM posts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListPublicTags(ctx context.Context) ([]models.TagStat, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT lower(t) AS tag_name, COUNT(*) AS cnt
		FROM posts, unnest(tags) AS t
		WHERE status = 'published' AND trim(t) <> ''
		GROUP BY lower(t)
		ORDER BY cnt DESC, tag_name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.TagStat
	for rows.Next() {
		var ts models.TagStat
		if err := rows.Scan(&ts.Name, &ts.Count); err != nil {
			return nil, err
		}
		out = append(out, ts)
	}
	return out, rows.Err()
}

func (s *Store) ListRelatedPosts(ctx context.Context, post models.Post, limit int) ([]models.Post, error) {
	if limit <= 0 {
		limit = 3
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+postCols+`
		FROM posts
		WHERE status = 'published' AND id <> $1 AND tags && $2::text[]
		ORDER BY COALESCE(published_at, created_at) DESC
		LIMIT $3
	`, post.ID, post.Tags, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPrevNextPosts returns (olderPost, newerPost) relative to the given published post.
func (s *Store) GetPrevNextPosts(ctx context.Context, post models.Post) (*models.Post, *models.Post, error) {
	refTime := post.PublishedAt
	if refTime.IsZero() {
		refTime = post.CreatedAt
	}
	var prevPtr, nextPtr *models.Post
	prev, err := scanPost(s.pool.QueryRow(ctx, `
		SELECT `+postCols+` FROM posts
		WHERE status = 'published' AND id <> $1
		  AND (COALESCE(published_at, created_at), id) < ($2, $1)
		ORDER BY COALESCE(published_at, created_at) DESC, id DESC
		LIMIT 1
	`, post.ID, refTime))
	if err == nil {
		prevPtr = &prev
	} else if !errors.Is(err, ErrNotFound) {
		return nil, nil, err
	}

	next, err := scanPost(s.pool.QueryRow(ctx, `
		SELECT `+postCols+` FROM posts
		WHERE status = 'published' AND id <> $1
		  AND (COALESCE(published_at, created_at), id) > ($2, $1)
		ORDER BY COALESCE(published_at, created_at) ASC, id ASC
		LIMIT 1
	`, post.ID, refTime))
	if err == nil {
		nextPtr = &next
	} else if !errors.Is(err, ErrNotFound) {
		return nil, nil, err
	}
	return prevPtr, nextPtr, nil
}

// ---------- Projects ----------

const projectCols = `id, slug, title, summary, description_md, tech_stack, image_url, live_url, repo_url, featured, sort_order, created_at, updated_at`

func scanProject(row pgx.Row) (models.Project, error) {
	var p models.Project
	var tech []string
	err := row.Scan(
		&p.ID, &p.Slug, &p.Title, &p.Summary, &p.DescriptionMD, &tech,
		&p.ImageURL, &p.LiveURL, &p.RepoURL, &p.Featured, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.Project{}, ErrNotFound
		}
		return models.Project{}, err
	}
	if tech == nil {
		tech = []string{}
	}
	p.TechStack = tech
	return p, nil
}

func (s *Store) CountProjects(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM projects`).Scan(&n)
	return n, err
}

func (s *Store) UpsertProjectSeed(ctx context.Context, p models.Project) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO projects (slug, title, summary, description_md, tech_stack, image_url, live_url, repo_url, featured, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (slug) DO NOTHING
	`, p.Slug, p.Title, p.Summary, p.DescriptionMD, p.TechStack, p.ImageURL, p.LiveURL, p.RepoURL, p.Featured, p.SortOrder)
	return err
}

func (s *Store) ListProjects(ctx context.Context, tech string, featuredOnly bool, limit int) ([]models.Project, error) {
	var conds []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if featuredOnly {
		conds = append(conds, `featured = TRUE`)
	}
	if t := strings.TrimSpace(tech); t != "" {
		ph := addArg(strings.ToLower(t))
		conds = append(conds, fmt.Sprintf(`EXISTS (SELECT 1 FROM unnest(tech_stack) x WHERE lower(x) = %s)`, ph))
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	limitClause := ""
	if limit > 0 {
		limitClause = "LIMIT " + addArg(limit)
	}
	q := fmt.Sprintf(`
		SELECT %s FROM projects %s
		ORDER BY sort_order ASC, id ASC
		%s
	`, projectCols, where, limitClause)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetProjectBySlug(ctx context.Context, slug string) (models.Project, error) {
	return scanProject(s.pool.QueryRow(ctx, `SELECT `+projectCols+` FROM projects WHERE slug = $1`, slug))
}

func (s *Store) GetProjectByID(ctx context.Context, id int64) (models.Project, error) {
	return scanProject(s.pool.QueryRow(ctx, `SELECT `+projectCols+` FROM projects WHERE id = $1`, id))
}

func (s *Store) CreateProject(ctx context.Context, p *models.Project) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `SELECT id, sort_order FROM projects ORDER BY sort_order ASC, id ASC FOR UPDATE`)
	if err != nil {
		return err
	}
	maxOrder := 0
	occupied := false
	for rows.Next() {
		var rowID int64
		var ord int
		if err := rows.Scan(&rowID, &ord); err != nil {
			rows.Close()
			return err
		}
		if ord > maxOrder {
			maxOrder = ord
		}
		if p.SortOrder > 0 && ord == p.SortOrder {
			occupied = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if p.SortOrder <= 0 {
		p.SortOrder = maxOrder + 1
	} else if occupied {
		if _, err := tx.Exec(ctx, `
			UPDATE projects
			SET sort_order = sort_order + 1, updated_at = NOW()
			WHERE sort_order >= $1
		`, p.SortOrder); err != nil {
			return err
		}
	}

	if err := tx.QueryRow(ctx, `
		INSERT INTO projects (slug, title, summary, description_md, tech_stack, image_url, live_url, repo_url, featured, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at
	`, p.Slug, p.Title, p.Summary, p.DescriptionMD, p.TechStack, p.ImageURL, p.LiveURL, p.RepoURL, p.Featured, p.SortOrder).
		Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) UpdateProject(ctx context.Context, p *models.Project) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `SELECT id, sort_order FROM projects ORDER BY sort_order ASC, id ASC FOR UPDATE`)
	if err != nil {
		return err
	}
	type orderRow struct {
		id    int64
		order int
	}
	var current []orderRow
	found := false
	oldOrder := 0
	maxOtherOrder := 0
	for rows.Next() {
		var r orderRow
		if err := rows.Scan(&r.id, &r.order); err != nil {
			rows.Close()
			return err
		}
		current = append(current, r)
		if r.id == p.ID {
			found = true
			oldOrder = r.order
		} else if r.order > maxOtherOrder {
			maxOtherOrder = r.order
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if !found {
		return ErrNotFound
	}

	if p.SortOrder <= 0 {
		p.SortOrder = maxOtherOrder + 1
	}

	if p.SortOrder != oldOrder {
		targetOccupied := false
		oldShared := false
		for _, r := range current {
			if r.id == p.ID {
				continue
			}
			if r.order == p.SortOrder {
				targetOccupied = true
			}
			if r.order == oldOrder {
				oldShared = true
			}
		}

		if targetOccupied {
			if oldShared {
				if _, err := tx.Exec(ctx, `
					UPDATE projects
					SET sort_order = sort_order + 1, updated_at = NOW()
					WHERE id <> $1 AND sort_order >= $2
				`, p.ID, p.SortOrder); err != nil {
					return err
				}
			} else if p.SortOrder < oldOrder {
				if _, err := tx.Exec(ctx, `
					UPDATE projects
					SET sort_order = sort_order + 1, updated_at = NOW()
					WHERE id <> $1 AND sort_order >= $2 AND sort_order < $3
				`, p.ID, p.SortOrder, oldOrder); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `
					UPDATE projects
					SET sort_order = sort_order - 1, updated_at = NOW()
					WHERE id <> $1 AND sort_order > $2 AND sort_order <= $3
				`, p.ID, oldOrder, p.SortOrder); err != nil {
					return err
				}
			}
		}
	}

	err = tx.QueryRow(ctx, `
		UPDATE projects
		SET slug = $2, title = $3, summary = $4, description_md = $5, tech_stack = $6,
		    image_url = $7, live_url = $8, repo_url = $9, featured = $10, sort_order = $11, updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at
	`, p.ID, p.Slug, p.Title, p.Summary, p.DescriptionMD, p.TechStack, p.ImageURL, p.LiveURL, p.RepoURL, p.Featured, p.SortOrder).
		Scan(&p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return tx.Commit(ctx)
}

// NextProjectSortOrder returns COALESCE(MAX(sort_order), 0) + 1.
func (s *Store) NextProjectSortOrder(ctx context.Context) (int, error) {
	var next int
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), 0) + 1 FROM projects`).Scan(&next)
	return next, err
}

func (s *Store) DeleteProject(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListProjectTech(ctx context.Context) ([]models.TagStat, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT trim(t) AS tech_name, COUNT(*) AS cnt
		FROM projects, unnest(tech_stack) AS t
		WHERE trim(t) <> ''
		GROUP BY trim(t)
		ORDER BY cnt DESC, tech_name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.TagStat
	for rows.Next() {
		var ts models.TagStat
		if err := rows.Scan(&ts.Name, &ts.Count); err != nil {
			return nil, err
		}
		out = append(out, ts)
	}
	return out, rows.Err()
}

// ---------- Admin & Stats ----------

func (s *Store) GetDashboardStats(ctx context.Context) (models.DashboardStats, error) {
	var st models.DashboardStats
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM posts WHERE status = 'published'),
			(SELECT COUNT(*) FROM posts WHERE status = 'draft'),
			(SELECT COUNT(*) FROM posts),
			(SELECT COUNT(*) FROM projects),
			(SELECT COUNT(*) FROM projects WHERE featured = TRUE)
	`).Scan(&st.PublishedPosts, &st.DraftPosts, &st.TotalPosts, &st.Projects, &st.FeaturedProjects)
	return st, err
}

func (s *Store) CountAdminUsers(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM admin_users`).Scan(&n)
	return n, err
}

func (s *Store) CreateAdminUser(ctx context.Context, username, passwordHash string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO admin_users (username, password_hash)
		VALUES ($1, $2)
		RETURNING id
	`, username, passwordHash).Scan(&id)
	return id, err
}

func (s *Store) GetAdminByUsername(ctx context.Context, username string) (models.AdminUser, error) {
	var u models.AdminUser
	err := s.pool.QueryRow(ctx, `
		SELECT id, username, password_hash, created_at
		FROM admin_users
		WHERE username = $1
	`, username).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.AdminUser{}, ErrNotFound
	}
	return u, err
}

func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO admin_sessions (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, tokenHash, userID, expiresAt)
	return err
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (models.AdminSession, error) {
	var sess models.AdminSession
	err := s.pool.QueryRow(ctx, `
		SELECT s.token_hash, s.user_id, u.username, s.expires_at, s.created_at
		FROM admin_sessions s
		JOIN admin_users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()
	`, tokenHash).Scan(&sess.TokenHash, &sess.UserID, &sess.Username, &sess.ExpiresAt, &sess.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.AdminSession{}, ErrNotFound
	}
	return sess, err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM admin_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *Store) PurgeExpiredSessions(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM admin_sessions WHERE expires_at <= NOW()`)
	return err
}

// ---------- Site Profile ----------

// GetSiteProfile loads the JSON profile row id=1, falling back to data.Owner if missing.
func (s *Store) GetSiteProfile(ctx context.Context) (data.Profile, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT profile_json FROM site_profile WHERE id = 1`).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return data.Owner, nil
		}
		return data.Owner, err
	}
	p := data.Owner
	if err := json.Unmarshal(raw, &p); err != nil {
		return data.Owner, err
	}
	if p.CVURL == "" {
		p.CVURL = data.Owner.CVURL
	}
	if p.AvatarWidth == 0 {
		p.AvatarWidth = data.Owner.AvatarWidth
	}
	if p.AvatarHeight == 0 {
		p.AvatarHeight = data.Owner.AvatarHeight
	}
	return p, nil
}

// SaveSiteProfile upserts the JSON profile row id=1.
func (s *Store) SaveSiteProfile(ctx context.Context, p data.Profile) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO site_profile (id, profile_json, updated_at)
		VALUES (1, $1::jsonb, NOW())
		ON CONFLICT (id) DO UPDATE
		SET profile_json = EXCLUDED.profile_json, updated_at = NOW()
	`, raw)
	return err
}

// ---------- App Settings ----------

// GetAppSettings returns all persisted key-value pairs from app_settings.
func (s *Store) GetAppSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SaveAppSettings upserts the provided settings atomically inside a transaction.
func (s *Store) SaveAppSettings(ctx context.Context, kv map[string]string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	for k, v := range kv {
		if _, err := tx.Exec(ctx, `
			INSERT INTO app_settings (key, value, updated_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (key) DO UPDATE
			SET value = EXCLUDED.value, updated_at = NOW()
		`, k, v); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
	}
	return tx.Commit(ctx)
}
