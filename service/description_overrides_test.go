package service_test

import (
	"context"
	"testing"

	"github.com/zarldev/zarl/service"
)

type stubTool struct {
	name        string
	description string
}

func (s stubTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{Name: s.name, Description: s.description}
}

func (s stubTool) Execute(context.Context, service.Arguments) service.ToolResult {
	return service.ToolResult{Content: "ok"}
}

func TestMemoryDescriptionStore_LiveOverride(t *testing.T) {
	store := service.NewMemoryDescriptionStore()
	tool := stubTool{name: "x", description: "default"}
	wrapped := service.WrapDescriptionOverrides([]service.Tool{tool}, store)[0]

	if got := wrapped.Definition().Description; got != "default" {
		t.Fatalf("pre-override description = %q, want %q", got, "default")
	}

	store.Set("x", "override-1")
	if got := wrapped.Definition().Description; got != "override-1" {
		t.Errorf("after set, description = %q, want %q", got, "override-1")
	}

	store.Set("x", "override-2")
	if got := wrapped.Definition().Description; got != "override-2" {
		t.Errorf("after re-set, description = %q, want %q", got, "override-2")
	}

	store.Delete("x")
	if got := wrapped.Definition().Description; got != "default" {
		t.Errorf("after delete, description = %q, want %q", got, "default")
	}
}

type recordingBumper struct{ bumps int }

func (r *recordingBumper) BumpVersion() { r.bumps++ }

func TestMemoryDescriptionStore_BumpsOnWrite(t *testing.T) {
	store := service.NewMemoryDescriptionStore()
	b := &recordingBumper{}
	store.AddBumper(b)

	store.Set("x", "a")
	if b.bumps != 1 {
		t.Errorf("bumps after set = %d, want 1", b.bumps)
	}
	store.Set("x", "b")
	if b.bumps != 2 {
		t.Errorf("bumps after 2nd set = %d, want 2", b.bumps)
	}
	// Delete of existing key bumps; delete of absent key does not.
	store.Delete("x")
	if b.bumps != 3 {
		t.Errorf("bumps after delete = %d, want 3", b.bumps)
	}
	store.Delete("x") // absent now
	if b.bumps != 3 {
		t.Errorf("bumps after no-op delete = %d, want 3 (unchanged)", b.bumps)
	}
	// Load bumps exactly once regardless of entry count.
	store.Load(map[string]string{"p": "1", "q": "2", "r": "3"})
	if b.bumps != 4 {
		t.Errorf("bumps after load = %d, want 4", b.bumps)
	}
}

func TestRegistry_DescriptionOverrideAppliesToToolSpecs(t *testing.T) {
	store := service.NewMemoryDescriptionStore()
	reg := service.NewRegistry()
	reg.SetDescriptionStore(store)
	store.AddBumper(reg)

	reg.Register(stubTool{name: "foo", description: "default-foo"})

	specs := reg.ToolSpecs()
	if len(specs) != 1 || specs[0].Function.Description != "default-foo" {
		t.Fatalf("pre-override spec description = %+v, want default-foo", specs)
	}

	versionBefore := reg.Version()
	store.Set("foo", "custom-foo")
	if reg.Version() <= versionBefore {
		t.Error("Registry.Version did not bump on description override write")
	}

	specs = reg.ToolSpecs()
	if specs[0].Function.Description != "custom-foo" {
		t.Errorf("post-override spec description = %q, want custom-foo", specs[0].Function.Description)
	}
}
