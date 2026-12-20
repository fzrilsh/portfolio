package config

import "testing"

func TestLoadFrom(t *testing.T) {
	t.Run("missing DATABASE_URL fails", func(t *testing.T) {
		_, err := LoadFrom(func(string) string { return "" })
		if err == nil {
			t.Fatal("expected error when DATABASE_URL missing")
		}
	})

	t.Run("invalid SITE_URL fails", func(t *testing.T) {
		env := map[string]string{
			"DATABASE_URL": "postgres://u:p@localhost:5432/db",
			"SITE_URL":     "not-a-url",
		}
		if _, err := LoadFrom(func(k string) string { return env[k] }); err == nil {
			t.Fatal("expected error for invalid SITE_URL")
		}
	})

	t.Run("defaults and https flags", func(t *testing.T) {
		env := map[string]string{
			"DATABASE_URL": "postgres://u:p@localhost:5432/db",
		}
		cfg, err := LoadFrom(func(k string) string { return env[k] })
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if cfg.Port != "8080" {
			t.Fatalf("expected default port 8080, got %q", cfg.Port)
		}
		if cfg.SiteURL != "https://fazrilsh.com" || cfg.SiteHost != "fazrilsh.com" {
			t.Fatalf("unexpected site config: %+v", cfg)
		}
		if !cfg.SecureCookies {
			t.Fatal("expected SecureCookies=true for https")
		}
		if !cfg.SeedOnStartup {
			t.Fatal("expected SeedOnStartup=true by default")
		}
		if cfg.SessionSecret == "" {
			t.Fatal("expected generated SessionSecret")
		}
	})

	t.Run("http local disables SecureCookies", func(t *testing.T) {
		env := map[string]string{
			"DATABASE_URL":    "postgres://u:p@localhost:5432/db",
			"SITE_URL":        "http://127.0.0.1:8080/",
			"SEED_ON_STARTUP": "false",
		}
		cfg, err := LoadFrom(func(k string) string { return env[k] })
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if cfg.SecureCookies {
			t.Fatal("expected SecureCookies=false for http")
		}
		if cfg.SeedOnStartup {
			t.Fatal("expected SeedOnStartup=false")
		}
		if cfg.SiteURL != "http://127.0.0.1:8080" {
			t.Fatalf("expected trailing slash trimmed, got %q", cfg.SiteURL)
		}
	})
}
