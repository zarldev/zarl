package taskrunner_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/taskrunner"
	"github.com/zarldev/zarl/taskrunner/taskrunnertest"
)

// stubTool is a minimal Tool for whitelist-filtering tests.
type stubTool struct{ name string }

func (s stubTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{Name: s.name}
}
func (s stubTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	return service.ToolResult{}
}

func newRegistryWithTools(names ...string) *service.Registry {
	reg := service.NewRegistry()
	for _, n := range names {
		reg.Register(stubTool{name: n})
	}
	return reg
}

func TestResolve_no_override_uses_profile_defaults(t *testing.T) {
	reg := newRegistryWithTools("web_search", "search_youtube", "wiki_search", "recall", "current_time", "store_memory", "notify_user", "present_findings")
	overrides := taskrunnertest.NewFakeOverrideStore()

	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), overrides, reg, nil, "gemma4:26b")
	got, err := pr.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Model != "gemma4:26b" {
		t.Errorf("Model = %q, want env fallback", got.Model)
	}
	if got.PromptPrefix == "" {
		t.Errorf("PromptPrefix should be the researcher default, got empty")
	}
	if got.MaxIterations != 20 {
		t.Errorf("MaxIterations = %d, want 20", got.MaxIterations)
	}
	if len(got.Tools) != 8 {
		t.Errorf("Tools len = %d, want 8", len(got.Tools))
	}
}

func TestResolve_override_replaces_model(t *testing.T) {
	reg := newRegistryWithTools("web_search", "search_youtube", "wiki_search", "recall", "current_time", "store_memory", "notify_user", "present_findings")
	overrides := taskrunnertest.NewFakeOverrideStore()
	model := "gemma4:31b"
	overrides.Rows[taskrunner.ProfileResearcher] = taskrunner.Override{Model: &model}

	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), overrides, reg, nil, "gemma4:26b")
	got, err := pr.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Model != "gemma4:31b" {
		t.Errorf("Model = %q, want override", got.Model)
	}
}

func TestResolve_unknown_profile_falls_back_to_default(t *testing.T) {
	reg := newRegistryWithTools("time", "recall")
	actionTools := []service.Tool{stubTool{name: "store_memory"}}

	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), taskrunnertest.NewFakeOverrideStore(), reg, actionTools, "gemma4:26b")
	got, err := pr.Resolve(t.Context(), "ghost")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Name != taskrunner.ProfileDefault {
		t.Errorf("Name = %q, want %q", got.Name, taskrunner.ProfileDefault)
	}
}

func TestResolve_empty_whitelist_after_filter_is_hard_fail(t *testing.T) {
	reg := newRegistryWithTools()
	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), taskrunnertest.NewFakeOverrideStore(), reg, nil, "gemma4:26b")
	_, err := pr.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if !errors.Is(err, taskrunner.ErrProfileNoTools) {
		t.Errorf("err = %v, want ErrProfileNoTools", err)
	}
}

func TestResolve_missing_tool_in_whitelist_is_dropped_silently(t *testing.T) {
	reg := newRegistryWithTools("web_search")
	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), taskrunnertest.NewFakeOverrideStore(), reg, nil, "gemma4:26b")
	got, err := pr.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(got.Tools) != 1 {
		t.Errorf("Tools len = %d, want 1 (others dropped)", len(got.Tools))
	}
}

func TestResolve_max_iterations_override_clamps_to_default(t *testing.T) {
	reg := newRegistryWithTools("web_search", "wiki_search", "recall", "time", "store_memory", "notify")
	overrides := taskrunnertest.NewFakeOverrideStore()
	bigIter := int32(999)
	overrides.Rows[taskrunner.ProfileResearcher] = taskrunner.Override{MaxIterations: &bigIter}

	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), overrides, reg, nil, "gemma4:26b")
	got, err := pr.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.MaxIterations != 20 {
		t.Errorf("MaxIterations = %d, want 20 (capped at default)", got.MaxIterations)
	}
}

func TestResolve_store_error_propagates(t *testing.T) {
	reg := newRegistryWithTools("web_search", "wiki_search", "recall", "time", "store_memory", "notify")
	overrides := taskrunnertest.NewFakeOverrideStore()
	overrides.Err = errors.New("db down")

	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), overrides, reg, nil, "gemma4:26b")
	_, err := pr.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if err == nil || !errors.Is(err, overrides.Err) {
		t.Errorf("err = %v, want wrap of %v", err, overrides.Err)
	}
}

func TestList_returns_all_builtin_profiles(t *testing.T) {
	pr := taskrunner.NewProfileRegistry(taskrunner.BuiltinProfiles(), taskrunnertest.NewFakeOverrideStore(), service.NewRegistry(), nil, "")
	got, err := pr.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("len = %d, want 3", len(got))
	}
}
