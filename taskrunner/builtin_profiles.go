package taskrunner

import "github.com/zarldev/zarl/service"

// BuiltinProfiles returns the code-defined profile set. Tool whitelists
// reference semantic ToolName values; names that don't resolve at runtime
// are silently dropped by the ProfileRegistry with a warn log.
func BuiltinProfiles() []Profile {
	return []Profile{
		{
			Name:          ProfileDefault,
			ToolWhitelist: nil, // dynamic: registry.All() minus task tools, plus action tools
			Model:         "",  // factory supplies the env fallback
			PromptPrefix:  "",
			MaxIterations: 20,
		},
		{
			Name: ProfileResearcher,
			ToolWhitelist: []service.ToolName{
				"web_search",
				"search_youtube",
				"wiki_search",
				"recall",
				"current_time",
				"store_memory",
				"notify_user",
				"present_findings",
			},
			// Every tool registered under the "obsidian" provider becomes
			// available to the researcher — letting it build a persistent
			// knowledge base in the vault without us enumerating tool names
			// here (and without breaking if the MCP server renames one).
			ProviderWhitelist: []string{"obsidian"},
			Model:             "", // factory supplies the env fallback
			PromptPrefix:      "You are a research agent. Gather facts, cite sources, avoid speculation. You have a persistent notes vault — consult it for prior work before starting, and record durable findings there before you finish.",
			MaxIterations:     20,
		},
		{
			Name: ProfileCoder,
			ToolWhitelist: []service.ToolName{
				"read",
				"write",
				"edit",
				"grep",
				"ls",
				"bash",
				"current_time",
				"present_findings",
			},
			Model:         "",
			PromptPrefix:  "You are a code assistant. You operate inside a single workspace; all file operations are scoped to it. Read before you edit, use grep/ls to orient, and make the smallest correct change. Prefer edit over write for existing files. Run commands through bash when you need to build, test, or inspect the environment.",
			MaxIterations: 20,
		},
	}
}
