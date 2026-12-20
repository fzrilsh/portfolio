// Package config loads runtime configuration from environment variables.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config is the runtime configuration.
type Config struct {
	Port          string
	DatabaseURL   string
	SiteURL       string // no trailing slash, e.g. "https://fazrilsh.com"
	SiteHost      string // host part of SiteURL, e.g. "fazrilsh.com"
	UploadsDir    string
	AdminUsername string
	AdminPassword string
	SessionSecret string
	SeedOnStartup bool
	SecureCookies bool // true when SiteURL is https
}

// Load reads configuration from the environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads configuration using the provided getenv (for tests).
func LoadFrom(getenv func(string) string) (Config, error) {
	c := Config{
		Port:          firstNonEmpty(getenv("PORT"), "8080"),
		DatabaseURL:   strings.TrimSpace(getenv("DATABASE_URL")),
		SiteURL:       strings.TrimRight(firstNonEmpty(getenv("SITE_URL"), "https://fazrilsh.com"), "/"),
		UploadsDir:    firstNonEmpty(getenv("UPLOADS_DIR"), "./uploads"),
		AdminUsername: strings.TrimSpace(getenv("ADMIN_USERNAME")),
		AdminPassword: getenv("ADMIN_PASSWORD"),
		SessionSecret: getenv("SESSION_SECRET"),
		SeedOnStartup: parseBool(getenv("SEED_ON_STARTUP"), true),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	u, err := url.Parse(c.SiteURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return c, errors.New("SITE_URL must be an absolute http(s) URL")
	}
	c.SiteHost = u.Host
	c.SecureCookies = u.Scheme == "https"
	if c.SessionSecret == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		c.SessionSecret = hex.EncodeToString(b)
		slog.Warn("SESSION_SECRET not set; using a random per-process secret")
	}
	return c, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseBool(s string, def bool) bool {
	if strings.TrimSpace(s) == "" {
		return def
	}
	b, err := strconv.ParseBool(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return b
}
