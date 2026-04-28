package taskrunner

import (
	"context"
	"fmt"

	"github.com/zarldev/zarl/service"
)

// Runner tool names used for loop control detection.
const (
	ToolCompleteTask   = "complete_task"
	ToolReportProgress = "report_progress"
	ToolPauseTask      = "pause_task"
)

// RunnerTools returns the task lifecycle tools.
func RunnerTools() []service.Tool {
	return []service.Tool{
		&completeTaskTool{},
		&reportProgressTool{},
		&pauseTaskTool{},
	}
}

type completeTaskTool struct{}

func (t *completeTaskTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        ToolCompleteTask,
		Description: "Signal that the task is complete. YOU MUST CALL THIS to finish a task — it concatenates with any report_progress findings to form the markdown report the user sees. The summary argument should be a self-contained final report in markdown (with headings, bullets, links, tables as appropriate). A task that returns without calling this shows an empty report to the user.",
		Parameters: service.Parameters{
			{Name: "summary", Type: service.ParamString, Description: "Final findings in full markdown (headings, bullets, links). This is what the user reads — make it complete, not a one-liner.", Required: true},
		},
	}
}

func (t *completeTaskTool) Execute(_ context.Context, args service.Arguments) service.ToolResult {
	summary := service.Get[string](args, "summary")
	return service.ToolResult{Content: fmt.Sprintf("Task marked complete: %s", summary)}
}

type reportProgressTool struct{}

func (t *reportProgressTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        ToolReportProgress,
		Description: "Record an intermediate finding so it appears in the final report. Each call appends its finding to the report markdown the user sees at the end. Call this after any web_search, read, or inspection step that produced a durable insight — otherwise the reasoning is lost when the task completes.",
		Parameters: service.Parameters{
			{Name: "finding", Type: service.ParamString, Description: "Markdown-formatted finding (title + 1-3 sentences + any links). One self-contained note per call.", Required: true},
		},
	}
}

func (t *reportProgressTool) Execute(_ context.Context, args service.Arguments) service.ToolResult {
	finding := service.Get[string](args, "finding")
	return service.ToolResult{Content: fmt.Sprintf("Progress recorded: %s", finding)}
}

type pauseTaskTool struct{}

func (t *pauseTaskTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        ToolPauseTask,
		Description: "Pause the task because progress is blocked. Use this when you cannot continue without additional information or resources.",
		Parameters: service.Parameters{
			{Name: "reason", Type: service.ParamString, Description: "Why the task cannot continue.", Required: true},
		},
	}
}

func (t *pauseTaskTool) Execute(_ context.Context, args service.Arguments) service.ToolResult {
	reason := service.Get[string](args, "reason")
	return service.ToolResult{Content: fmt.Sprintf("Task paused: %s", reason)}
}
