package tools_test

import (
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools"
)

func TestStartTaskToolDefinition(t *testing.T) {
	tool := tools.NewStartTaskTool(nil, nil, nil)
	def := tool.Definition()

	if def.Name != "start_task" {
		t.Errorf("name = %q, want %q", def.Name, "start_task")
	}
	if def.Description == "" {
		t.Error("description is empty")
	}

	params := make(map[string]service.Parameter)
	for _, p := range def.Parameters {
		params[p.Name] = p
	}
	if !params["prompt"].Required {
		t.Error("prompt must be required")
	}
	if _, ok := params["max_iterations"]; !ok {
		t.Error("missing parameter: max_iterations")
	}
	profile, ok := params["profile"]
	if !ok {
		t.Fatal("missing parameter: profile")
	}
	if profile.Required {
		t.Error("profile must not be required")
	}
	wantEnum := []string{"default", "researcher", "coder"}
	if len(profile.Enum) != len(wantEnum) {
		t.Errorf("profile enum = %v, want %v", profile.Enum, wantEnum)
	}
}

func TestTaskStatusToolDefinition(t *testing.T) {
	tool := tools.NewTaskStatusTool(nil)
	def := tool.Definition()

	if def.Name != "task_status" {
		t.Errorf("name = %q, want %q", def.Name, "task_status")
	}
	if def.Description == "" {
		t.Error("description is empty")
	}
}

func TestScheduleTaskToolDefinition(t *testing.T) {
	tool := tools.NewScheduleTaskTool(nil, nil)
	def := tool.Definition()

	if def.Name != "schedule_task" {
		t.Errorf("name = %q, want %q", def.Name, "schedule_task")
	}
	if def.Description == "" {
		t.Error("description is empty")
	}

	params := make(map[string]service.Parameter)
	for _, p := range def.Parameters {
		params[p.Name] = p
	}
	if _, ok := params["prompt"]; !ok {
		t.Error("missing parameter: prompt")
	}
	if _, ok := params["schedule"]; !ok {
		t.Error("missing parameter: schedule")
	}
	profile, ok := params["profile"]
	if !ok {
		t.Fatal("missing parameter: profile")
	}
	if profile.Required {
		t.Error("profile must not be required")
	}
	wantEnum := []string{"default", "researcher"}
	if len(profile.Enum) != len(wantEnum) {
		t.Errorf("profile enum = %v, want %v", profile.Enum, wantEnum)
	}
}
