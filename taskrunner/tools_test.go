package taskrunner_test

import (
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/taskrunner"
)

func TestRunnerToolsCount(t *testing.T) {
	tools := taskrunner.RunnerTools()
	if len(tools) != 3 {
		t.Errorf("RunnerTools() returned %d tools, want 3", len(tools))
	}
}

func TestRunnerToolNames(t *testing.T) {
	tools := taskrunner.RunnerTools()
	names := make(map[string]bool, len(tools))
	for _, tool := range tools {
		names[tool.Definition().Name] = true
	}

	for _, want := range []string{
		taskrunner.ToolCompleteTask,
		taskrunner.ToolReportProgress,
		taskrunner.ToolPauseTask,
	} {
		if !names[want] {
			t.Errorf("missing tool %q", want)
		}
	}
}

func TestRunnerToolDefinitions(t *testing.T) {
	for _, tool := range taskrunner.RunnerTools() {
		def := tool.Definition()
		t.Run(def.Name, func(t *testing.T) {
			if def.Description == "" {
				t.Error("description is empty")
			}
			if len(def.Parameters) == 0 {
				t.Error("no parameters defined")
			}
			hasRequired := false
			for _, p := range def.Parameters {
				if p.Required {
					hasRequired = true
					break
				}
			}
			if !hasRequired {
				t.Error("no required parameters")
			}
		})
	}
}

func TestCompleteTaskExecute(t *testing.T) {
	tools := taskrunner.RunnerTools()
	var tool service.Tool
	for _, candidate := range tools {
		if candidate.Definition().Name == taskrunner.ToolCompleteTask {
			tool = candidate
			break
		}
	}
	if tool == nil {
		t.Fatal("complete_task tool not found")
	}

	result := tool.Execute(t.Context(), service.Arguments{"summary": "all done"})
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if result.Content == "" {
		t.Error("content is empty")
	}
}

func TestReportProgressExecute(t *testing.T) {
	tools := taskrunner.RunnerTools()
	var tool service.Tool
	for _, candidate := range tools {
		if candidate.Definition().Name == taskrunner.ToolReportProgress {
			tool = candidate
			break
		}
	}
	if tool == nil {
		t.Fatal("report_progress tool not found")
	}

	result := tool.Execute(t.Context(), service.Arguments{"finding": "found something"})
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if result.Content == "" {
		t.Error("content is empty")
	}
}

func TestPauseTaskExecute(t *testing.T) {
	tools := taskrunner.RunnerTools()
	var tool service.Tool
	for _, candidate := range tools {
		if candidate.Definition().Name == taskrunner.ToolPauseTask {
			tool = candidate
			break
		}
	}
	if tool == nil {
		t.Fatal("pause_task tool not found")
	}

	result := tool.Execute(t.Context(), service.Arguments{"reason": "blocked on external API"})
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if result.Content == "" {
		t.Error("content is empty")
	}
}
