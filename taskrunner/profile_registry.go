package taskrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/zarldev/zarl/service"
)

// Override captures per-profile settings stored in the DB. All fields are
// optional pointers so the zero value means "no override set".
type Override struct {
	Model         *string
	PromptPrefix  *string
	MaxIterations *int32
	ToolNames     []service.ToolName
}

// ProfileOverrideStore loads stored per-profile overrides.
type ProfileOverrideStore interface {
	Get(ctx context.Context, name ProfileName) (Override, error)
}

// ProfileSource loads profiles from persistent storage.
type ProfileSource interface {
	Get(ctx context.Context, name ProfileName) (Profile, error)
	List(ctx context.Context) ([]Profile, error)
}

// staticProfileSource merges a fixed slice of builtin profiles with runtime
// overrides fetched from a ProfileOverrideStore.
type staticProfileSource struct {
	profiles  []Profile
	overrides ProfileOverrideStore
}

func (s *staticProfileSource) Get(ctx context.Context, name ProfileName) (Profile, error) {
	for _, p := range s.profiles {
		if p.Name != name {
			continue
		}
		if s.overrides != nil {
			o, err := s.overrides.Get(ctx, name)
			if err != nil {
				return Profile{}, fmt.Errorf("load override for %q: %w", name, err)
			}
			if o.Model != nil {
				p.Model = *o.Model
			}
			if o.PromptPrefix != nil {
				p.PromptPrefix = *o.PromptPrefix
			}
			if o.MaxIterations != nil && *o.MaxIterations > 0 {
				p.MaxIterations = int(*o.MaxIterations)
			}
			if len(o.ToolNames) > 0 {
				p.ToolWhitelist = o.ToolNames
			}
		}
		return p, nil
	}
	return Profile{}, ErrProfileNotFound
}

func (s *staticProfileSource) List(ctx context.Context) ([]Profile, error) {
	out := make([]Profile, 0, len(s.profiles))
	for _, p := range s.profiles {
		merged, err := s.Get(ctx, p.Name)
		if err != nil {
			return nil, err
		}
		out = append(out, merged)
	}
	return out, nil
}

// ProfileRegistry exposes profiles and resolves them on task start.
type ProfileRegistry interface {
	Resolve(ctx context.Context, name ProfileName) (ResolvedProfile, error)
	List(ctx context.Context) ([]Profile, error)
}

// profileRegistry implements ProfileRegistry by loading profiles from a
// ProfileSource and filtering a live tool registry.
type profileRegistry struct {
	source       ProfileSource
	toolRegistry *service.Registry
	actionTools  []service.Tool
	envModel     string

	warnedOnce sync.Map
}

// NewProfileRegistry constructs a ProfileRegistry from a static slice of
// profiles and an optional override store. Overrides are merged at resolve
// time so admin-panel changes take effect without a restart.
func NewProfileRegistry(
	profiles []Profile,
	overrides ProfileOverrideStore,
	tools *service.Registry,
	actionTools []service.Tool,
	envModel string,
) ProfileRegistry {
	return &profileRegistry{
		source:       &staticProfileSource{profiles: profiles, overrides: overrides},
		toolRegistry: tools,
		actionTools:  actionTools,
		envModel:     envModel,
	}
}

// Resolve loads the profile from the source and filters the tool set.
// On miss, logs a warning and falls back to ProfileDefault.
func (r *profileRegistry) Resolve(ctx context.Context, name ProfileName) (ResolvedProfile, error) {
	profile, err := r.source.Get(ctx, name)
	if errors.Is(err, ErrProfileNotFound) {
		slog.Warn("unknown profile, falling back to default", "requested", name)
		profile, err = r.source.Get(ctx, ProfileDefault)
		if err != nil {
			return ResolvedProfile{}, fmt.Errorf("load default profile: %w", err)
		}
		name = ProfileDefault
	} else if err != nil {
		return ResolvedProfile{}, fmt.Errorf("load profile %q: %w", name, err)
	}

	model := CoalesceStr(profile.Model, r.envModel)
	tools := r.filterTools(profile)
	if len(tools) == 0 {
		return ResolvedProfile{}, ErrProfileNoTools
	}

	maxIter := profile.MaxIterations
	if maxIter <= 0 || maxIter > 20 {
		maxIter = 20
	}

	return ResolvedProfile{
		Name:          name,
		Model:         model,
		PromptPrefix:  profile.PromptPrefix,
		Tools:         tools,
		MaxIterations: maxIter,
	}, nil
}

// List delegates to the source.
func (r *profileRegistry) List(ctx context.Context) ([]Profile, error) {
	return r.source.List(ctx)
}

// filterTools applies the profile's whitelist to the live tool set.
// len(ToolWhitelist)==0 AND len(ProviderWhitelist)==0: every registry tool
// except start_task/schedule_task, plus action tools (dynamic mode).
// Otherwise: union of named tools and every tool registered under a
// whitelisted provider. Unknown names are logged once and dropped.
func (r *profileRegistry) filterTools(p Profile) []service.Tool {
	// Dynamic mode: both whitelists empty. Treat the zero-length combination
	// as the trigger — nil and []string{} are equivalent here.
	if len(p.ToolWhitelist) == 0 && len(p.ProviderWhitelist) == 0 {
		return r.dynamicDefaultTools()
	}
	by := r.toolIndex()
	seen := make(map[string]bool)
	out := make([]service.Tool, 0, len(p.ToolWhitelist))
	var missing []string
	for _, name := range p.ToolWhitelist {
		tool, ok := by[name]
		if !ok {
			missing = append(missing, string(name))
			continue
		}
		if seen[tool.Definition().Name] {
			continue
		}
		seen[tool.Definition().Name] = true
		out = append(out, tool)
	}
	for _, provider := range p.ProviderWhitelist {
		for _, tool := range r.toolRegistry.ToolsByProvider(provider) {
			name := tool.Definition().Name
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, tool)
		}
	}
	if len(missing) > 0 {
		if _, warned := r.warnedOnce.LoadOrStore(p.Name, true); !warned {
			slog.Warn("profile whitelist contains tools not in registry, dropping", "profile", p.Name, "missing", missing)
		}
	}
	return out
}

func (r *profileRegistry) dynamicDefaultTools() []service.Tool {
	excluded := map[string]bool{"start_task": true, "schedule_task": true}
	registryTools := r.toolRegistry.All()
	out := make([]service.Tool, 0, len(registryTools)+len(r.actionTools))
	for _, t := range registryTools {
		if excluded[t.Definition().Name] {
			continue
		}
		out = append(out, t)
	}
	out = append(out, r.actionTools...)
	return out
}

func (r *profileRegistry) toolIndex() map[service.ToolName]service.Tool {
	by := map[service.ToolName]service.Tool{}
	for _, t := range r.toolRegistry.All() {
		by[service.ToolName(t.Definition().Name)] = t
	}
	for _, t := range r.actionTools {
		by[service.ToolName(t.Definition().Name)] = t
	}
	return by
}
