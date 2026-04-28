package taskrunner

import (
	"github.com/zarldev/zarl/service"
)

// ProfileName is the identifier for a subagent execution profile.
type ProfileName string

const (
	ProfileDefault    ProfileName = "default"
	ProfileResearcher ProfileName = "researcher"
	ProfileCoder      ProfileName = "coder"
)

// Profile is a code-defined skeleton: tool whitelists + the baseline
// settings that ResolvedProfile inherits when no DB override exists.
// Override is defined in profile_registry.go (the single source of truth
// for the runtime override flow).
type Profile struct {
	Name ProfileName
	// ToolWhitelist names individual tools by semantic name. nil => "all
	// registry tools minus task tools, plus action tools".
	ToolWhitelist []service.ToolName
	// ProviderWhitelist opts the profile into every tool registered under a
	// provider (e.g. "obsidian", "home_assistant"). The union of individual
	// whitelist and provider whitelist is what the profile actually gets.
	// Useful when an MCP provider exposes many tools we don't want to
	// enumerate by name — and shields the profile from breakage when the
	// provider renames a tool.
	ProviderWhitelist []string
	Model             string // empty => factory's env fallback
	PromptPrefix      string
	MaxIterations     int
}

// ResolvedProfile is the merge of a Profile with its TaskProfileOverride,
// ready for the Runner to execute against.
type ResolvedProfile struct {
	Name          ProfileName
	Model         string
	PromptPrefix  string
	Tools         []service.Tool
	MaxIterations int
}

// CoalesceStr returns the first non-empty string from the arguments, or "".
func CoalesceStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// Deref returns *p, or the zero value of T when p is nil.
func Deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// ClampDown interprets requested <= 0 as "use cap" and clamps values
// over cap to cap itself. Cap <= 0 is invalid (returns 0).
func ClampDown(requested int32, cap int) int {
	if cap <= 0 {
		return 0
	}
	if requested <= 0 {
		return cap
	}
	r := int(requested)
	if r > cap {
		return cap
	}
	return r
}
