package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fzrilsh/portfolio/internal/auth"
	"github.com/fzrilsh/portfolio/internal/config"
	"github.com/fzrilsh/portfolio/internal/db"
	"github.com/fzrilsh/portfolio/internal/handlers"
	"github.com/fzrilsh/portfolio/internal/markdown"
	"github.com/fzrilsh/portfolio/internal/view"
	"github.com/fzrilsh/portfolio/web"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "err", err)
		os.Exit(1)
	}

	if err := os.MkdirAll(cfg.UploadsDir, 0o755); err != nil {
		slog.Error("create uploads directory", "dir", cfg.UploadsDir, "err", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		slog.Error("database connection failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	migCtx, migCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := db.Migrate(migCtx, pool); err != nil {
		migCancel()
		slog.Error("database migration failed", "err", err)
		os.Exit(1)
	}
	migCancel()

	store := db.NewStore(pool)

	seedCtx, seedCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := store.Seed(seedCtx, db.SeedOptions{
		SeedContent:   cfg.SeedOnStartup,
		AdminUsername: cfg.AdminUsername,
		AdminPassword: cfg.AdminPassword,
	}); err != nil {
		seedCancel()
		slog.Error("database seed failed", "err", err)
		os.Exit(1)
	}
	_ = store.PurgeExpiredSessions(seedCtx)
	seedCancel()

	assetVer := computeAssetVersion(web.StaticFS)
	renderer, err := view.NewRenderer(web.TemplatesFS, cfg.SiteURL, assetVer)
	if err != nil {
		slog.Error("load templates failed", "err", err)
		os.Exit(1)
	}

	authMgr := auth.NewManager(store, cfg.SessionSecret, cfg.SecureCookies)
	mdEngine := markdown.New()
	app := handlers.NewApp(cfg, store, authMgr, mdEngine, renderer, web.StaticFS, assetVer)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		slog.Info("shutting down server")
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutCancel()
		_ = srv.Shutdown(shutCtx)
	}()

	slog.Info("server listening", "port", cfg.Port, "site_url", cfg.SiteURL)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}

func computeAssetVersion(fsys fs.FS) string {
	h := sha256.New()
	for _, p := range []string{"static/css/app.css", "static/js/app.js"} {
		if b, err := fs.ReadFile(fsys, p); err == nil {
			h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:10]
}
