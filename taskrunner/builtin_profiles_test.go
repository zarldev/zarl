package taskrunner_test

import (
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/taskrunner"
)

func TestBuiltinProfiles_contains_default_researcher_coder(t *testing.T) {
	profiles := taskrunner.BuiltinProfiles()
	names := map[taskrunner.ProfileName]bool{}
	for _, p := range profiles {
		names[p.Name] = true
	}
	for _, expected := range []taskrunner.ProfileName{
		taskrunner.ProfileDefault,
		taskrunner.ProfileResearcher,
		taskrunner.ProfileCoder,
	} {
		if !names[expected] {
			t.Errorf("BuiltinProfiles missing %q", expected)
		}
	}
}

func TestBuiltinProfiles_default_has_nil_whitelist(t *testing.T) {
	profile := findProfile(t, taskrunner.ProfileDefault)
	if profile.ToolWhitelist != nil {
		t.Errorf("default profile should have nil whitelist (dynamic), got %v", profile.ToolWhitelist)
	}
}

func TestBuiltinProfiles_researcher_whitelist_is_read_only(t *testing.T) {
	profile := findProfile(t, taskrunner.ProfileResearcher)
	expected := map[service.ToolName]bool{
		"web_search": true, "search_youtube": true, "wiki_search": true, "recall": true,
		"current_time": true, "store_memory": true, "notify_user": true, "present_findings": true,
	}
	if len(profile.ToolWhitelist) != len(expected) {
		t.Fatalf("researcher whitelist len = %d, want %d (%v)", len(profile.ToolWhitelist), len(expected), profile.ToolWhitelist)
	}
	for _, name := range profile.ToolWhitelist {
		if !expected[name] {
			t.Errorf("researcher whitelist contains unexpected tool %q", name)
		}
	}
}

func TestBuiltinProfiles_coder_whitelist_includes_code_tools(t *testing.T) {
	profile := findProfile(t, taskrunner.ProfileCoder)
	expected := map[service.ToolName]bool{
		"read":             true,
		"write":            true,
		"edit":             true,
		"grep":             true,
		"ls":               true,
		"bash":             true,
		"current_time":     true,
		"present_findings": true,
	}
	if len(profile.ToolWhitelist) != len(expected) {
		t.Fatalf("coder whitelist len = %d, want %d (%v)", len(profile.ToolWhitelist), len(expected), profile.ToolWhitelist)
	}
	for _, name := range profile.ToolWhitelist {
		if !expected[name] {
			t.Errorf("coder whitelist contains unexpected tool %q", name)
		}
	}
}

func TestBuiltinProfiles_max_iterations_are_positive(t *testing.T) {
	for _, p := range taskrunner.BuiltinProfiles() {
		if p.MaxIterations <= 0 {
			t.Errorf("profile %q has non-positive MaxIterations = %d", p.Name, p.MaxIterations)
		}
	}
}

func findProfile(t *testing.T, name taskrunner.ProfileName) taskrunner.Profile {
	t.Helper()
	for _, p := range taskrunner.BuiltinProfiles() {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("profile %q not found", name)
	return taskrunner.Profile{}
}
