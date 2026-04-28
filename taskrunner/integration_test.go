package taskrunner_test

import (
	"context"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/taskrunner"
	"github.com/zarldev/zarl/taskrunner/taskrunnertest"
)

// TestIntegration_profile_drives_model_and_tools exercises ProfileRegistry
// end-to-end with BuiltinProfiles and an in-memory override store, then
// asserts the resolved profile reflects the merge.
func TestIntegration_profile_drives_model_and_tools(t *testing.T) {
	overrides := taskrunnertest.NewFakeOverrideStore()
	model := "gemma4:31b"
	overrides.Rows[taskrunner.ProfileResearcher] = taskrunner.Override{Model: &model}

	reg := taskrunner.NewProfileRegistry(
		taskrunner.BuiltinProfiles(),
		overrides,
		registryWithResearcherTools(t),
		nil,
		"gemma4:26b",
	)

	got, err := reg.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Model != "gemma4:31b" {
		t.Errorf("override should pin model, got %q", got.Model)
	}
	if got.Name != taskrunner.ProfileResearcher {
		t.Errorf("Name = %q, want researcher", got.Name)
	}
	if len(got.Tools) != 8 {
		t.Errorf("Tools len = %d, want 8", len(got.Tools))
	}

	// Unknown profile falls back to default.
	fallback, err := reg.Resolve(t.Context(), "nonsense")
	if err != nil {
		t.Fatalf("Resolve fallback: %v", err)
	}
	if fallback.Name != taskrunner.ProfileDefault {
		t.Errorf("fallback Name = %q, want default", fallback.Name)
	}
}

func registryWithResearcherTools(t *testing.T) *service.Registry {
	t.Helper()
	reg := service.NewRegistry()
	for _, name := range []string{"web_search", "search_youtube", "wiki_search", "recall", "current_time", "store_memory", "notify_user", "present_findings"} {
		reg.Register(integrationStubTool{name: name})
	}
	return reg
}

// integrationStubTool is a minimal Tool for the integration test.
// Named distinctly from stubTool (defined in profile_registry_test.go) to avoid collisions.
type integrationStubTool struct{ name string }

func (s integrationStubTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{Name: s.name}
}
func (s integrationStubTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	return service.ToolResult{}
}
