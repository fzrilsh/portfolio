package db

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"golang.org/x/crypto/bcrypt"

	"github.com/fzrilsh/portfolio/internal/data"
)

// SeedOptions configures idempotent startup seeding.
type SeedOptions struct {
	SeedContent   bool
	AdminUsername string
	AdminPassword string
}

// Seed populates initial projects, blog posts, and admin user if empty.
func (s *Store) Seed(ctx context.Context, opts SeedOptions) error {
	if opts.SeedContent {
		pCount, err := s.CountProjects(ctx)
		if err != nil {
			return fmt.Errorf("count projects: %w", err)
		}
		if pCount == 0 {
			for _, p := range seedProjects() {
				if err := s.UpsertProjectSeed(ctx, p); err != nil {
					return fmt.Errorf("seed project %s: %w", p.Slug, err)
				}
			}
			slog.Info("seeded initial portfolio projects", "count", len(seedProjects()))
		}
	}

	if err := s.SeedSiteProfile(ctx); err != nil {
		return fmt.Errorf("seed site profile: %w", err)
	}

	userCount, err := s.CountAdminUsers(ctx)
	if err != nil {
		return fmt.Errorf("count admin users: %w", err)
	}
	if userCount == 0 {
		if opts.AdminUsername == "" || opts.AdminPassword == "" {
			slog.Warn("no admin_users exist and ADMIN_USERNAME/ADMIN_PASSWORD are not set; /admin login disabled until bootstrapped")
		} else {
			hash, err := bcrypt.GenerateFromPassword([]byte(opts.AdminPassword), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("hash admin password: %w", err)
			}
			if _, err := s.CreateAdminUser(ctx, opts.AdminUsername, string(hash)); err != nil {
				return fmt.Errorf("bootstrap admin user: %w", err)
			}
			slog.Info("bootstrapped initial admin user", "username", opts.AdminUsername)
		}
	}
	return nil
}

// SeedSiteProfile inserts data.Owner into site_profile id=1 if not already present.
func (s *Store) SeedSiteProfile(ctx context.Context) error {
	raw, err := json.Marshal(data.Owner)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO site_profile (id, profile_json)
		VALUES (1, $1::jsonb)
		ON CONFLICT (id) DO NOTHING
	`, raw)
	return err
}
