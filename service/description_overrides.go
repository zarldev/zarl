package service

import (
	"context"
	"maps"
	"sync"
	"sync/atomic"
)

// DescriptionStore maps tool names to human-authored override
// descriptions. Lookup is hot-path (fires on every LLM call that builds
// ToolSpecs) so implementations MUST be in-memory; the repo loads
// overrides into the store once at startup and the store is mutated in
// place on admin writes.
//
// The zero-value lookup semantics: (description "", ok=false) means "no
// override — use the tool's code-default description."
type DescriptionStore interface {
	Description(toolName string) (description string, ok bool)
}

// InvalidationBumper is whatever signals downstream caches (the
// tool-selector embedding index, in particular) that descriptions have
// changed and their derived state is stale. The Registry implements
// this via BumpVersion; stores that drive Registry updates take it as a
// dependency.
type InvalidationBumper interface {
	BumpVersion()
}

// MemoryDescriptionStore is a thread-safe map of name→description
// overrides. Populated at startup from the repository; mutated in place
// by admin writes which also trigger a version bump so tool-selector
// embeddings regenerate against the new text.
type MemoryDescriptionStore struct {
	mu      sync.RWMutex
	entries map[string]string
	bumpers []InvalidationBumper
	// Monotonic counter — lets callers that want to cache "what I saw
	// last" detect changes without rescanning the full map.
	revision atomic.Int64
}

// NewMemoryDescriptionStore creates an empty store. Seed with Load.
func NewMemoryDescriptionStore() *MemoryDescriptionStore {
	return &MemoryDescriptionStore{entries: make(map[string]string)}
}

// AddBumper registers a cache that must be invalidated on any change.
// Safe to call multiple times; order of bumps is the order added.
func (s *MemoryDescriptionStore) AddBumper(b InvalidationBumper) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bumpers = append(s.bumpers, b)
}

// Load replaces the store contents with the given set — used at startup
// after a full repo read. Triggers one bump (cheaper than one-per-row).
func (s *MemoryDescriptionStore) Load(entries map[string]string) {
	s.mu.Lock()
	s.entries = make(map[string]string, len(entries))
	maps.Copy(s.entries, entries)
	bumpers := append([]InvalidationBumper(nil), s.bumpers...)
	s.mu.Unlock()
	s.revision.Add(1)
	for _, b := range bumpers {
		b.BumpVersion()
	}
}

// Set records or replaces an override and bumps invalidation hooks.
func (s *MemoryDescriptionStore) Set(name, description string) {
	s.mu.Lock()
	s.entries[name] = description
	bumpers := append([]InvalidationBumper(nil), s.bumpers...)
	s.mu.Unlock()
	s.revision.Add(1)
	for _, b := range bumpers {
		b.BumpVersion()
	}
}

// Delete removes an override; subsequent Description lookups return
// ok=false and the caller falls back to the code default.
func (s *MemoryDescriptionStore) Delete(name string) {
	s.mu.Lock()
	_, present := s.entries[name]
	if present {
		delete(s.entries, name)
	}
	bumpers := append([]InvalidationBumper(nil), s.bumpers...)
	s.mu.Unlock()
	if !present {
		return
	}
	s.revision.Add(1)
	for _, b := range bumpers {
		b.BumpVersion()
	}
}

// Description satisfies DescriptionStore.
func (s *MemoryDescriptionStore) Description(toolName string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.entries[toolName]
	return d, ok
}

// Revision returns a monotonically-increasing counter that bumps on any
// mutation. Useful for tests or observers that want to detect "did any
// override change since I last looked?" without holding the mutex.
func (s *MemoryDescriptionStore) Revision() int64 { return s.revision.Load() }

// overriddenTool wraps a Tool so its Definition()'s Description is
// replaced by the store's current override each time Definition() is
// called. Looking up *per call* (rather than freezing at wrap time) is
// what makes live admin edits take effect without re-wiring — the next
// LLM turn that builds the tool spec sees the new description
// immediately. Execute is forwarded verbatim; only the LLM-facing text
// changes.
type overriddenTool struct {
	inner Tool
	store DescriptionStore
	name  string // cached so Definition() doesn't unwrap inner twice
}

func (o overriddenTool) Definition() ToolDefinition {
	def := o.inner.Definition()
	if desc, ok := o.store.Description(o.name); ok {
		def.Description = desc
	}
	return def
}

func (o overriddenTool) Execute(ctx context.Context, args Arguments) ToolResult {
	return o.inner.Execute(ctx, args)
}

// applyDescriptionOverride returns a live-looking-up wrapper around t.
// No override is required to exist *now* — the wrapper consults the
// store on every Definition() call, so a description added via the
// admin UI after wrap time takes effect on the next tool-spec build.
func applyDescriptionOverride(t Tool, store DescriptionStore) Tool {
	if t == nil || store == nil {
		return t
	}
	return overriddenTool{inner: t, store: store, name: t.Definition().Name}
}

// WrapDescriptionOverrides returns a new slice where each tool is
// wrapped with a live-looking-up override wrapper. Used by the
// transport layer to apply overrides on out-of-Registry tool
// collections such as the taskrunner's action-tool bundle.
func WrapDescriptionOverrides(tools []Tool, store DescriptionStore) []Tool {
	if store == nil || len(tools) == 0 {
		return tools
	}
	out := make([]Tool, len(tools))
	for i, t := range tools {
		out[i] = applyDescriptionOverride(t, store)
	}
	return out
}

// UnwrapDescriptionOverride returns the original tool if t is an
// override wrapper, else t itself. Admin surfaces use this to read a
// tool's code-default description without going through the override.
func UnwrapDescriptionOverride(t Tool) Tool {
	if o, ok := t.(overriddenTool); ok {
		return o.inner
	}
	return t
}
