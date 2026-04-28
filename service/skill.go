package service

import (
	"sync"
	"sync/atomic"
)

// Skill is the selector-facing shape of a capability guide that gets
// injected into the LLM's system prompt. Slim on purpose — the
// repository owns the full row (timestamps, enabled flag, etc.);
// the selector only needs what semantic routing + prompt construction
// actually use.
type Skill struct {
	ID             string
	Name           string
	Description    string
	Markdown       string
	ProfileBinding string // empty = global (any profile)
}

// SkillSource reads the current set of enabled skills. Used by the
// SkillSelector to rebuild its embedding index on mutation. Version
// increments on any admin-driven change so the selector knows when to
// re-embed.
type SkillSource interface {
	EnabledSkills() []Skill
	Version() int64
}

// MemorySkillStore is the in-memory cache backing SkillSource. Loaded
// once at startup from the repository; admin writes replace the cache
// and bump the version. Not goroutine-safe on the write path beyond
// the mutex here — admin mutations are expected to be serial.
type MemorySkillStore struct {
	mu      sync.RWMutex
	skills  []Skill
	version atomic.Int64
	bumpers []InvalidationBumper
}

// NewMemorySkillStore creates an empty store. Call Load to populate.
func NewMemorySkillStore() *MemorySkillStore {
	return &MemorySkillStore{}
}

// AddBumper registers a cache that must be invalidated on any skill
// set change (e.g. the SkillSelector's index). Safe to call multiple
// times.
func (s *MemorySkillStore) AddBumper(b InvalidationBumper) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bumpers = append(s.bumpers, b)
}

// Load replaces the store contents with a fresh snapshot — called on
// startup after repo load and again on each admin write (the admin
// handler re-reads from the repo and calls Load with the new set).
func (s *MemorySkillStore) Load(skills []Skill) {
	s.mu.Lock()
	s.skills = append(s.skills[:0], skills...)
	bumpers := append([]InvalidationBumper(nil), s.bumpers...)
	s.mu.Unlock()
	s.version.Add(1)
	for _, b := range bumpers {
		b.BumpVersion()
	}
}

// EnabledSkills returns a copy of the current skill set. Selector
// callers iterate freely without holding the store's lock.
func (s *MemorySkillStore) EnabledSkills() []Skill {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Skill, len(s.skills))
	copy(out, s.skills)
	return out
}

// Version returns the monotonically-increasing cache version. Used by
// the SkillSelector to avoid re-embedding when nothing has changed.
func (s *MemorySkillStore) Version() int64 { return s.version.Load() }
