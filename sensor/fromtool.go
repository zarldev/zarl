package sensor

import (
	"context"
	"fmt"
	"time"

	"github.com/zarldev/zarl/service"
)

// FromTool wraps an arbitrary registered tool as a periodic Sensor. Each tick
// invokes tool.Execute with args and treats the result's Content as the
// observed value. Errors are bubbled up to the Runner, which logs and retries.
// If the tool reports an Error in its ToolResult, that's also treated as a
// poll failure.
//
// key is the sensor identifier used in notifications ("sensor:<key>") — it
// doubles as the change-detection key, so pick something stable and unique.
func FromTool(key string, tool service.Tool, args service.Arguments, interval time.Duration) *Func {
	return NewFunc(key, interval, func(ctx context.Context) (Observation, error) {
		result := tool.Execute(ctx, args)
		if result.Error != nil {
			return Observation{}, fmt.Errorf("%s: %w", tool.Definition().Name, result.Error)
		}
		return Observation{Value: result.Content}, nil
	})
}
