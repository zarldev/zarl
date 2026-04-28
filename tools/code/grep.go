package code

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/zarldev/zarl/service"
)

const grepDefaultMaxResults = 100

// GrepTool wraps ripgrep and returns structured matches.
type GrepTool struct{ ws Workspace }

func NewGrepTool(ws Workspace) *GrepTool { return &GrepTool{ws: ws} }

func (t *GrepTool) Definition() service.ToolDefinition {
	return service.ToolDefinition{
		Name:        "grep",
		Description: "Search workspace contents with ripgrep. Returns JSON [{file, line, text}]. Honors .gitignore by default.",
		Parameters: service.Parameters{
			{Name: "pattern", Type: service.ParamString, Description: "Regular expression.", Required: true},
			{Name: "path", Type: service.ParamString, Description: "Subpath inside workspace (default = workspace root).", Required: false},
			{Name: "glob", Type: service.ParamString, Description: "Glob filter (e.g. *.go).", Required: false},
			{Name: "case_insensitive", Type: service.ParamBool, Description: "Case-insensitive match.", Required: false},
			{Name: "max_results", Type: service.ParamInteger, Description: "Cap on returned matches (default 100).", Required: false},
		},
	}
}

type grepHit struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

func (t *GrepTool) Execute(ctx context.Context, args service.Arguments) service.ToolResult {
	if _, err := exec.LookPath("rg"); err != nil {
		return service.ToolResult{Error: fmt.Errorf("grep: ripgrep (rg) not installed: %w", err)}
	}
	pattern := service.Get[string](args, "pattern")
	if pattern == "" {
		return service.ToolResult{Error: fmt.Errorf("grep: pattern required")}
	}
	target := t.ws.Root()
	if sub := service.Get[string](args, "path"); sub != "" {
		abs, err := t.ws.Resolve(sub)
		if err != nil {
			return service.ToolResult{Error: err}
		}
		target = abs
	}
	max := intArg(args, "max_results", grepDefaultMaxResults)
	if max <= 0 {
		max = grepDefaultMaxResults
	}

	rgArgs := []string{"--json", "--no-messages"}
	if service.Get[bool](args, "case_insensitive") {
		rgArgs = append(rgArgs, "-i")
	}
	if g := service.Get[string](args, "glob"); g != "" {
		rgArgs = append(rgArgs, "--glob", g)
	}
	rgArgs = append(rgArgs, "--", pattern, target)

	cmd := exec.CommandContext(ctx, "rg", rgArgs...)
	out, _ := cmd.Output() // rg exits 1 when no matches; ignore the error

	var hits []grepHit
	for line := range bytes.SplitSeq(out, []byte("\n")) {
		if len(line) == 0 || len(hits) >= max {
			continue
		}
		var ev struct {
			Type string `json:"type"`
			Data struct {
				Path       struct{ Text string } `json:"path"`
				LineNumber int                   `json:"line_number"`
				Lines      struct{ Text string } `json:"lines"`
			} `json:"data"`
		}
		if err := json.Unmarshal(line, &ev); err != nil || ev.Type != "match" {
			continue
		}
		hits = append(hits, grepHit{
			File: strings.TrimPrefix(ev.Data.Path.Text, t.ws.Root()+"/"),
			Line: ev.Data.LineNumber,
			Text: strings.TrimRight(ev.Data.Lines.Text, "\n"),
		})
	}

	body, err := json.Marshal(hits)
	if err != nil {
		return service.ToolResult{Error: fmt.Errorf("grep marshal: %w", err)}
	}
	return service.ToolResult{Content: string(body)}
}
