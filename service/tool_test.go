package service_test

import (
	"context"
	"testing"

	"github.com/zarldev/zarl/service"
)

func TestGet(t *testing.T) {
	tests := []struct {
		name string
		args service.Arguments
		key  string
		want any
		fn   func(service.Arguments, string) any
	}{
		{
			name: "string hit",
			args: service.Arguments{"name": "living_room"},
			key:  "name",
			want: "living_room",
			fn:   func(a service.Arguments, k string) any { return service.Get[string](a, k) },
		},
		{
			name: "string miss",
			args: service.Arguments{},
			key:  "name",
			want: "",
			fn:   func(a service.Arguments, k string) any { return service.Get[string](a, k) },
		},
		{
			name: "string wrong type",
			args: service.Arguments{"name": 42},
			key:  "name",
			want: "",
			fn:   func(a service.Arguments, k string) any { return service.Get[string](a, k) },
		},
		{
			name: "float64 hit",
			args: service.Arguments{"brightness": 0.75},
			key:  "brightness",
			want: 0.75,
			fn:   func(a service.Arguments, k string) any { return service.Get[float64](a, k) },
		},
		{
			name: "bool hit",
			args: service.Arguments{"on": true},
			key:  "on",
			want: true,
			fn:   func(a service.Arguments, k string) any { return service.Get[bool](a, k) },
		},
		{
			name: "bool miss returns false",
			args: service.Arguments{},
			key:  "on",
			want: false,
			fn:   func(a service.Arguments, k string) any { return service.Get[bool](a, k) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.fn(tt.args, tt.key)
			if got != tt.want {
				t.Errorf("Get() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParametersToJSONSchema(t *testing.T) {
	params := service.Parameters{
		{Name: "entity_id", Type: service.ParamString, Description: "The entity ID", Required: true},
		{Name: "brightness", Type: service.ParamNumber, Description: "Brightness level", Required: false},
		{Name: "mode", Type: service.ParamString, Description: "Operating mode", Required: false, Enum: []string{"heat", "cool", "auto"}},
	}

	schema := params.ToJSONSchema()

	// Check type
	if schema["type"] != "object" {
		t.Fatalf("type = %v, want object", schema["type"])
	}

	// Check properties
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("properties not a map")
	}
	if len(props) != 3 {
		t.Fatalf("len(properties) = %d, want 3", len(props))
	}

	entityProp, ok := props["entity_id"].(map[string]any)
	if !ok {
		t.Fatal("entity_id property not a map")
	}
	if entityProp["type"] != "string" {
		t.Errorf("entity_id type = %v, want string", entityProp["type"])
	}
	if entityProp["description"] != "The entity ID" {
		t.Errorf("entity_id description = %v", entityProp["description"])
	}

	modeProp, ok := props["mode"].(map[string]any)
	if !ok {
		t.Fatal("mode property not a map")
	}
	enumVal, ok := modeProp["enum"].([]string)
	if !ok {
		t.Fatal("mode enum not []string")
	}
	if len(enumVal) != 3 {
		t.Fatalf("len(enum) = %d, want 3", len(enumVal))
	}

	// Check required
	required, ok := schema["required"].([]string)
	if !ok {
		t.Fatal("required not []string")
	}
	if len(required) != 1 || required[0] != "entity_id" {
		t.Errorf("required = %v, want [entity_id]", required)
	}
}

type fakeTool struct {
	def    service.ToolDefinition
	result service.ToolResult
}

func (f *fakeTool) Definition() service.ToolDefinition { return f.def }
func (f *fakeTool) Execute(_ context.Context, _ service.Arguments) service.ToolResult {
	return f.result
}

type simpleToolDefinition struct{ name, desc string }

func (s simpleToolDefinition) Definition() service.ToolDefinition {
	return service.ToolDefinition{Name: s.name, Description: s.desc}
}
func (s simpleToolDefinition) Execute(_ context.Context, _ service.Arguments) service.ToolResult {
	return service.ToolResult{}
}

func TestRegistry(t *testing.T) {
	r := service.NewRegistry()

	tool := &fakeTool{
		def: service.ToolDefinition{
			Name:        "test_tool",
			Description: "A test tool",
			Parameters: service.Parameters{
				{Name: "input", Type: service.ParamString, Description: "Input value", Required: true},
			},
		},
		result: service.ToolResult{Content: "ok"},
	}

	r.Register(tool)

	t.Run("get existing", func(t *testing.T) {
		got, ok := r.Get("test_tool")
		if !ok {
			t.Fatal("tool not found")
		}
		if got.Definition().Name != "test_tool" {
			t.Errorf("name = %s, want test_tool", got.Definition().Name)
		}
	})

	t.Run("get missing", func(t *testing.T) {
		_, ok := r.Get("nope")
		if ok {
			t.Fatal("should not find missing tool")
		}
	})

	t.Run("all", func(t *testing.T) {
		all := r.All()
		if len(all) != 1 {
			t.Fatalf("len(all) = %d, want 1", len(all))
		}
	})

	t.Run("tool specs format", func(t *testing.T) {
		tools := r.ToolSpecs()
		if len(tools) != 1 {
			t.Fatalf("len(tools) = %d, want 1", len(tools))
		}
		if tools[0].Type != "function" {
			t.Errorf("type = %s, want function", tools[0].Type)
		}
		if tools[0].Function.Name != "test_tool" {
			t.Errorf("name = %s, want test_tool", tools[0].Function.Name)
		}
	})

	t.Run("empty registry returns nil", func(t *testing.T) {
		empty := service.NewRegistry()
		if tools := empty.ToolSpecs(); tools != nil {
			t.Errorf("ToolSpecs() = %v, want nil", tools)
		}
	})
}

func TestRegistryVersionBumpsOnMutation(t *testing.T) {
	r := service.NewRegistry()
	// Seed so Unregister/UnregisterProvider have something to remove.
	r.Register(simpleToolDefinition{name: "seed-a", desc: "seed"})
	r.RegisterWithProvider(simpleToolDefinition{name: "seed-b", desc: "seed"}, "seed-p")

	tests := []struct {
		name string
		fn   func()
	}{
		{"Register", func() { r.Register(simpleToolDefinition{name: "a", desc: "alpha"}) }},
		{"RegisterWithProvider", func() { r.RegisterWithProvider(simpleToolDefinition{name: "b", desc: "bravo"}, "p") }},
		{"Unregister", func() { r.Unregister("seed-a") }},
		{"UnregisterProvider", func() { r.UnregisterProvider("seed-p") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prev := r.Version()
			tt.fn()
			if r.Version() == prev {
				t.Fatalf("expected version bump, still %d", prev)
			}
		})
	}
}

func TestRegistryVersionStableOnNoOpMutation(t *testing.T) {
	r := service.NewRegistry()
	v := r.Version()
	r.Unregister("never-registered")
	r.UnregisterProvider("never-seen")
	if r.Version() != v {
		t.Fatalf("no-op mutations bumped version from %d to %d", v, r.Version())
	}
}
