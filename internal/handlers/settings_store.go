package handlers

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/fzrilsh/portfolio/internal/ai"
)

const (
	settingGeminiKeyEnc  = "gemini_api_key_enc"
	settingGeminiModel   = "gemini_model"
	settingAIDefaultLang = "ai_default_language"
	settingAIAuthorVoice = "ai_author_voice"
)

// AppSettings is the decrypted, in-memory representation of app_settings.
type AppSettings struct {
	GeminiAPIKey      string
	GeminiModel       string
	AIDefaultLanguage string
	AIAuthorVoice     string
}

// SettingsStore loads, caches, and AES-256-GCM encrypts sensitive app_settings.
type SettingsStore struct {
	mu     sync.RWMutex
	loaded bool
	cached AppSettings
	encKey [32]byte
	loader func(context.Context) (map[string]string, error)
	saver  func(context.Context, map[string]string) error
}

// NewSettingsStore builds a cached SettingsStore using SessionSecret for AES-GCM key derivation.
func NewSettingsStore(store DataStore, sessionSecret string) *SettingsStore {
	return &SettingsStore{
		encKey: sha256.Sum256([]byte(sessionSecret)),
		loader: store.GetAppSettings,
		saver:  store.SaveAppSettings,
	}
}

// Get returns the current cached AppSettings, loading from DB on first read or after invalidation.
func (ss *SettingsStore) Get(ctx context.Context) AppSettings {
	ss.mu.RLock()
	if ss.loaded {
		s := ss.cached
		ss.mu.RUnlock()
		return s
	}
	ss.mu.RUnlock()

	raw, err := ss.loader(ctx)
	if err != nil {
		return defaultAppSettings()
	}
	s := ss.decodeMap(raw)

	ss.mu.Lock()
	ss.cached = s
	ss.loaded = true
	ss.mu.Unlock()
	return s
}

// Save encrypts and persists settings to PostgreSQL and refreshes the cache.
func (ss *SettingsStore) Save(ctx context.Context, s AppSettings) error {
	if strings.TrimSpace(s.GeminiModel) == "" {
		s.GeminiModel = ai.DefaultModel
	}
	switch s.AIDefaultLanguage {
	case "en", "id", "auto":
	default:
		s.AIDefaultLanguage = "en"
	}

	encKey := ""
	if strings.TrimSpace(s.GeminiAPIKey) != "" {
		var err error
		encKey, err = encryptSecret(ss.encKey[:], strings.TrimSpace(s.GeminiAPIKey))
		if err != nil {
			return err
		}
	}

	kv := map[string]string{
		settingGeminiKeyEnc:  encKey,
		settingGeminiModel:   strings.TrimSpace(s.GeminiModel),
		settingAIDefaultLang: s.AIDefaultLanguage,
		settingAIAuthorVoice: strings.TrimSpace(s.AIAuthorVoice),
	}
	if err := ss.saver(ctx, kv); err != nil {
		return err
	}

	ss.mu.Lock()
	ss.cached = s
	ss.loaded = true
	ss.mu.Unlock()
	return nil
}

// Invalidate clears the in-memory settings cache.
func (ss *SettingsStore) Invalidate() {
	ss.mu.Lock()
	ss.loaded = false
	ss.mu.Unlock()
}

func defaultAppSettings() AppSettings {
	return AppSettings{
		GeminiModel:       ai.DefaultModel,
		AIDefaultLanguage: "en",
	}
}

func (ss *SettingsStore) decodeMap(raw map[string]string) AppSettings {
	s := defaultAppSettings()
	if raw == nil {
		return s
	}
	if enc := strings.TrimSpace(raw[settingGeminiKeyEnc]); enc != "" {
		if plain, err := decryptSecret(ss.encKey[:], enc); err == nil {
			s.GeminiAPIKey = plain
		}
	}
	if v := strings.TrimSpace(raw[settingGeminiModel]); v != "" {
		s.GeminiModel = v
	}
	if v := strings.TrimSpace(raw[settingAIDefaultLang]); v == "en" || v == "id" || v == "auto" {
		s.AIDefaultLanguage = v
	}
	s.AIAuthorVoice = strings.TrimSpace(raw[settingAIAuthorVoice])
	return s
}

// MaskAPIKey returns a safe preview like "AIza••••1234" without exposing the raw secret.
func MaskAPIKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) <= 8 {
		return "••••••••"
	}
	return key[:4] + "••••" + key[len(key)-4:]
}

func encryptSecret(key []byte, plaintext string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func decryptSecret(key []byte, encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
