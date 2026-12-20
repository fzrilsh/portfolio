package handlers

import (
	"context"
	"sync"

	"github.com/fzrilsh/portfolio/internal/data"
)

// ProfileStore caches the DB-backed Site Profile in memory with thread-safe invalidation.
type ProfileStore struct {
	mu      sync.RWMutex
	loaded  bool
	profile data.Profile
	loader  func(context.Context) (data.Profile, error)
	saver   func(context.Context, data.Profile) error
}

// NewProfileStore builds a cached ProfileStore backed by DataStore.
func NewProfileStore(store DataStore) *ProfileStore {
	return &ProfileStore{
		profile: data.Owner,
		loader:  store.GetSiteProfile,
		saver:   store.SaveSiteProfile,
	}
}

// Get returns the current cached profile, loading from DB on first access or after invalidation.
func (ps *ProfileStore) Get(ctx context.Context) data.Profile {
	ps.mu.RLock()
	if ps.loaded {
		p := ps.profile
		ps.mu.RUnlock()
		return p
	}
	ps.mu.RUnlock()

	p, err := ps.loader(ctx)
	if err != nil {
		return data.Owner
	}

	ps.mu.Lock()
	ps.profile = p
	ps.loaded = true
	ps.mu.Unlock()
	return p
}

// Save persists p to PostgreSQL and updates the in-memory cache.
func (ps *ProfileStore) Save(ctx context.Context, p data.Profile) error {
	if err := ps.saver(ctx, p); err != nil {
		return err
	}
	ps.mu.Lock()
	ps.profile = p
	ps.loaded = true
	ps.mu.Unlock()
	return nil
}

// Invalidate clears the cached profile so the next read reloads from PostgreSQL.
func (ps *ProfileStore) Invalidate() {
	ps.mu.Lock()
	ps.loaded = false
	ps.mu.Unlock()
}
