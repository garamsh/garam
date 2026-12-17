package pluginregistry

import (
	"context"
	"sync"
	"time"
)

// DefaultCacheTTL is how long a repository's versions are answered from the cache before they are
// read again.
const DefaultCacheTTL = 5 * time.Minute

// Source reads a repository's versions; a Registry is one.
type Source interface {
	Versions(ctx context.Context, repository string) ([]Version, error)
}

// Listing is a repository's versions as the cache answers them.
type Listing struct {
	Versions []Version
	// ReadAt is when the versions were read from the registry.
	ReadAt time.Time
	// Stale is whether the registry could not be read just now, so these are the last versions read.
	Stale bool
}

// Cache answers a repository's versions from a short-lived copy, and the last copy, marked stale,
// where the registry cannot be reached (garam#3002).
type Cache struct {
	source Source
	ttl    time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[string]Listing
}

// NewCache returns a Cache over source that keeps a read for ttl, DefaultCacheTTL where ttl is not
// above zero.
func NewCache(source Source, ttl time.Duration) *Cache {
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	return &Cache{source: source, ttl: ttl, now: time.Now, entries: map[string]Listing{}}
}

// Versions answers the repository's versions: the copy where it is younger than the cache's ttl, a new
// read otherwise, and the last copy marked Stale where that read fails. With no copy, the read's error
// is answered.
func (c *Cache) Versions(ctx context.Context, repository string) (Listing, error) {
	now := c.now()
	c.mu.Lock()
	held, ok := c.entries[repository]
	c.mu.Unlock()
	if ok && now.Sub(held.ReadAt) < c.ttl {
		return held, nil
	}
	versions, err := c.source.Versions(ctx, repository)
	if err != nil {
		if ok {
			held.Stale = true
			return held, nil
		}
		return Listing{}, err
	}
	read := Listing{Versions: versions, ReadAt: now}
	c.mu.Lock()
	c.entries[repository] = read
	c.mu.Unlock()
	return read, nil
}
