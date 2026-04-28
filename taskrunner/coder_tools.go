package taskrunner

import (
	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/code"
)

// CoderToolFactory produces the slice of file-editing tools bound to a
// given workspace. Each invocation returns fresh tool instances — the
// runner calls the factory once per task so tools never leak state
// between tasks.
type CoderToolFactory func(ws code.Workspace) []service.Tool

// NewCoderToolFactory returns a factory that emits the canonical six code
// tools (read/write/edit/grep/ls/bash) bound to the supplied workspace.
func NewCoderToolFactory() CoderToolFactory {
	return func(ws code.Workspace) []service.Tool {
		return []service.Tool{
			code.NewReadTool(ws),
			code.NewWriteTool(ws),
			code.NewEditTool(ws),
			code.NewGrepTool(ws),
			code.NewLsTool(ws),
			code.NewBashTool(ws),
		}
	}
}
