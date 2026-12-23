package account

import (
	"crypto/sha256"
	"sync"
)

// documentKey tells one chosen document from another.
type documentKey struct {
	name string
	sum  [sha256.Size]byte
}

// keptDocument is a document the platform holds, by its ID.
type keptDocument struct {
	key documentKey
	id  string
}

// unplaced holds, while the app runs, the documents uploaded for orders
// that were not placed, so a next try does not upload them again and
// fill the person's waiting files.
type unplaced struct {
	mu  sync.Mutex
	ids map[documentKey][]string
}

// take removes and answers one copy of the document.
func (u *unplaced) take(key documentKey) (string, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	ids := u.ids[key]
	if len(ids) == 0 {
		return "", false
	}
	u.ids[key] = ids[1:]
	return ids[0], true
}

func (u *unplaced) put(documents []keptDocument) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.ids == nil {
		u.ids = map[documentKey][]string{}
	}
	for _, one := range documents {
		u.ids[one.key] = append(u.ids[one.key], one.id)
	}
}
