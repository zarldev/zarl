package service

import (
	"context"
	"sync"
)

// Arguments is the decoded arguments from an LLM tool call.
type Arguments map[string]any

// Get extracts a typed argument, returns zero value if missing or wrong type.
func Get[T any](a Arguments, key string) T {
	v, ok := a[key].(T)
	if !ok {
		var zero T
		return zero
	}
	return v
}

// ParameterType represents a JSON Schema type.
type ParameterType string

const (
	ParamString  ParameterType = "string"
	ParamNumber  ParameterType = "number"
	ParamBool    ParameterType = "boolean"
	ParamInteger ParameterType = "integer"
)

// ToolName is a semantic identifier for a registered Tool.
type ToolName string

// String returns the raw name.
func (n ToolName) String() string { return string(n) }

// Parameter describes a single tool parameter.
type Parameter struct {
	Name        string
	Type        ParameterType
	Description string
	Required    bool
	Enum        []string
}

// Parameters is the schema definition for a tool's arguments.
type Parameters []Parameter

// ToJSONSchema converts to the format Ollama expects.
func (p Parameters) ToJSONSchema() map[string]any {
	properties := make(map[string]any, len(p))
	var required []string

	for _, param := range p {
		prop := map[string]any{
			"type":        string(param.Type),
			"description": param.Description,
		}
		if len(param.Enum) > 0 {
			prop["enum"] = param.Enum
		}
		properties[param.Name] = prop
		if param.Required {
			required = append(required, param.Name)
		}
	}

	schema := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// ToolDefinition describes a tool for the LLM.
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  Parameters
	// RawSchema overrides Parameters when set — carries an arbitrary JSON
	// Schema object (e.g. from an MCP server) so features like anyOf, array
	// items, minimum/maximum survive the round-trip to the LLM.
	RawSchema map[string]any
}

// ToolResult is what comes back from execution.
type ToolResult struct {
	Content string
	Error   error
}

// Tool is a single callable function the LLM can invoke.
type Tool interface {
	Definition() ToolDefinition
	Execute(ctx context.Context, args Arguments) ToolResult
}

// Registry holds all available tools, keyed by name.
type Registry struct {
	mu            sync.RWMutex
	tools         map[string]Tool
	toolProvider  map[string]string   // tool name → provider name
	providerTools map[string][]string // provider name → tool names
	version       int
	// descriptions, when non-nil, swaps each tool's code-default
	// Description for the admin-authored override on every Get / All /
	// ToolSpecs boundary. nil means "pass through" — tests can leave it
	// unset and get vanilla registry behaviour.
	descriptions DescriptionStore
}

// NewRegistry creates an empty tool registry.
func NewRegistry() *Registry {
	return &Registry{
		tools:         make(map[string]Tool),
		toolProvider:  make(map[string]string),
		providerTools: make(map[string][]string),
	}
}

// SetDescriptionStore attaches an override source. Call once at startup
// after loading overrides from the repo; subsequent mutations to the
// store should also call BumpVersion (the MemoryDescriptionStore does
// this automatically via registered InvalidationBumpers).
func (r *Registry) SetDescriptionStore(s DescriptionStore) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.descriptions = s
}

// BumpVersion increments the registry version without mutating the tool
// set. Used by the description-override store on admin writes so
// downstream caches (the tool-selector's embedding index) rebuild
// against the new text.
func (r *Registry) BumpVersion() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.version++
}

// Version returns a counter that increments on every registry mutation.
// Callers caching derived data (embedding indexes, tool-spec slices) read
// this value at build time and rebuild when it changes.
func (r *Registry) Version() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.version
}

// Register adds a tool to the registry without provider tracking.
func (r *Registry) Register(t Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.version++
	r.tools[t.Definition().Name] = t
}

// RegisterWithProvider adds a tool and tracks which provider it belongs to.
func (r *Registry) RegisterWithProvider(t Tool, provider string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.version++
	name := t.Definition().Name
	r.tools[name] = t
	r.toolProvider[name] = provider
	r.providerTools[provider] = append(r.providerTools[provider], name)
}

// Unregister removes a tool by name and cleans up provider tracking.
func (r *Registry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tools[name]; !ok {
		return
	}
	r.version++
	delete(r.tools, name)
	provider, ok := r.toolProvider[name]
	if !ok {
		return
	}
	delete(r.toolProvider, name)
	names := r.providerTools[provider]
	filtered := names[:0]
	for _, n := range names {
		if n != name {
			filtered = append(filtered, n)
		}
	}
	if len(filtered) == 0 {
		delete(r.providerTools, provider)
	} else {
		r.providerTools[provider] = filtered
	}
}

// UnregisterProvider removes all tools belonging to a provider.
func (r *Registry) UnregisterProvider(provider string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.providerTools[provider]) == 0 {
		return
	}
	r.version++
	names := r.providerTools[provider]
	for _, name := range names {
		delete(r.tools, name)
		delete(r.toolProvider, name)
	}
	delete(r.providerTools, provider)
}

// ProviderFor returns the provider name for a tool, or empty string if untracked.
func (r *Registry) ProviderFor(name string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.toolProvider[name]
}

// ToolCountForProvider returns the number of tools registered for a provider.
func (r *Registry) ToolCountForProvider(provider string) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.providerTools[provider])
}

// ToolsByProvider returns all tools registered under the given provider name,
// or nil if the provider isn't registered. The returned slice is a fresh copy
// so callers can mutate it freely.
func (r *Registry) ToolsByProvider(provider string) []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := r.providerTools[provider]
	if len(names) == 0 {
		return nil
	}
	out := make([]Tool, 0, len(names))
	for _, n := range names {
		if t, ok := r.tools[n]; ok {
			out = append(out, t)
		}
	}
	return out
}

// Get returns a tool by name. When a description override is in effect
// the returned Tool has the overridden Definition.Description and
// forwards Execute unchanged.
func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	if !ok {
		return nil, false
	}
	return applyDescriptionOverride(t, r.descriptions), true
}

// GetUnwrapped returns the underlying registered tool without applying
// description overrides. The admin service uses this to expose the
// code-default description alongside the effective one.
func (r *Registry) GetUnwrapped(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// GetByName returns a tool by its typed ToolName.
func (r *Registry) GetByName(name ToolName) (Tool, bool) {
	return r.Get(string(name))
}

// All returns all registered tools with description overrides applied.
func (r *Registry) All() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tools := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		tools = append(tools, applyDescriptionOverride(t, r.descriptions))
	}
	return tools
}

// AllUnwrapped returns every registered tool without applying overrides.
// Used by the admin surface to present both the default and the
// effective description per tool.
func (r *Registry) AllUnwrapped() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tools := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		tools = append(tools, t)
	}
	return tools
}

// Len returns the number of registered tools. Cheap O(1) read — used
// by observability code that would otherwise allocate the full []Tool
// slice from All() just to count.
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.tools)
}

// ToolSpec is the JSON structure for a tool in a chat request.
type ToolSpec struct {
	Type     string       `json:"type"`
	Function FunctionSpec `json:"function"`
}

// FunctionSpec describes a function within a ToolSpec.
type FunctionSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ToolSpecs converts all registered tools to their spec representation.
func (r *Registry) ToolSpecs() []ToolSpec {
	return r.ToolSpecsExcluding(nil)
}

// ToolSpecsExcluding converts registered tools to their spec representation,
// skipping any tool whose name appears in the exclude set.
func (r *Registry) ToolSpecsExcluding(exclude map[string]bool) []ToolSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.tools) == 0 {
		return nil
	}
	tools := make([]ToolSpec, 0, len(r.tools))
	for _, t := range r.tools {
		def := t.Definition()
		if exclude[def.Name] {
			continue
		}
		description := def.Description
		if r.descriptions != nil {
			if override, ok := r.descriptions.Description(def.Name); ok {
				description = override
			}
		}
		params := def.RawSchema
		if params == nil {
			params = def.Parameters.ToJSONSchema()
		}
		tools = append(tools, ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        def.Name,
				Description: description,
				Parameters:  params,
			},
		})
	}
	return tools
}
