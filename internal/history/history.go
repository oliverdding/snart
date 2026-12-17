// Package history keeps a bounded, persisted list of processed results.
package history

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/oliverdding/snart/internal/config"
)

// Entry is one processed selection.
type Entry struct {
	ID            string    `json:"id"`
	Time          time.Time `json:"time"`
	SkillID       string    `json:"skillId"`
	SkillName     string    `json:"skillName"`
	Provider      string    `json:"provider,omitempty"`
	Model         string    `json:"model,omitempty"`
	Output        string    `json:"output,omitempty"`
	Input         string    `json:"input"`
	Result        string    `json:"result,omitempty"`
	Error         string    `json:"error,omitempty"`
	Delivery      string    `json:"delivery,omitempty"`
	DeliveryError string    `json:"deliveryError,omitempty"`
}

// Store is a thread-safe, newest-first list of entries saved as JSON.
type Store struct {
	mu      sync.Mutex
	path    string // empty for memory-only stores (tests)
	limit   int
	entries []Entry
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// Open loads the history at path. A missing file is an empty history.
func Open(path string, limit int) (*Store, error) {
	s := &Store{path: path, limit: normalizeLimit(limit)}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &s.entries); err != nil {
			backup := path + ".bak"
			_ = os.WriteFile(backup, b, 0o600)
			s.entries = nil
			return s, fmt.Errorf("history was unreadable (%v); kept a copy at %s", err, backup)
		}
	}
	if s.limit > 0 && len(s.entries) > s.limit {
		s.entries = s.entries[:s.limit]
	}
	return s, nil
}

// NewMemory returns a store that is never written to disk.
func NewMemory(limit int) *Store {
	return &Store{limit: normalizeLimit(limit)}
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return config.DefaultHistoryLimit
	}
	if limit > config.MaxHistoryLimit {
		return config.MaxHistoryLimit
	}
	return limit
}

// SetLimit changes how many entries are kept, trimming older ones.
func (s *Store) SetLimit(limit int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limit = normalizeLimit(limit)
	s.trimLocked()
}

func (s *Store) trimLocked() {
	if len(s.entries) > s.limit {
		s.entries = append([]Entry(nil), s.entries[:s.limit]...)
	}
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return config.WriteFileAtomic(s.path, b, 0o600)
}

// Add prepends e as the newest entry, assigning an ID and time when empty,
// trims to the limit and persists the history.
func (s *Store) Add(e Entry) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == "" {
		e.ID = newID()
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	next := make([]Entry, 0, len(s.entries)+1)
	next = append(next, e)
	next = append(next, s.entries...)
	s.entries = next
	s.trimLocked()
	return e, s.saveLocked()
}

// List returns a copy of the entries, newest first.
func (s *Store) List() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry(nil), s.entries...)
}

// Delete removes the entry with id.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.entries[:0:0]
	found := false
	for _, e := range s.entries {
		if e.ID == id && !found {
			found = true
			continue
		}
		out = append(out, e)
	}
	if !found {
		return nil
	}
	s.entries = out
	return s.saveLocked()
}

// Clear removes every entry.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = nil
	return s.saveLocked()
}
