package cli

import (
	"os"
	"regexp"
	"strings"
)

// codingAgentRules map the environment variables coding agents set for the
// commands they run to the agent's name. AI_AGENT, which any agent can set to
// name itself, is checked before these.
var codingAgentRules = []struct {
	env, value, agent string // value "" matches any non-empty value
}{
	{"CLAUDECODE", "", "claude-code"},
	{"CODEX_THREAD_ID", "", "codex"},
	{"CODEX_CI", "", "codex"},
	{"CURSOR_AGENT", "", "cursor"},
	{"CURSOR_EXTENSION_HOST_ROLE", "agent-exec", "cursor"},
	{"GEMINI_CLI", "", "gemini-cli"},
	{"QWEN_CODE", "", "qwen-code"}, // documented in Qwen Code's shell tool docs
}

// maxCodingAgentLen bounds a self-reported agent name.
const maxCodingAgentLen = 64

// agentVersionSuffix matches a trailing version on a self-reported name, such
// as "-1.2.3", "-v2" or "-2-1-335".
var agentVersionSuffix = regexp.MustCompile(`[-.]v?[0-9]+([.-][0-9]+)*$`)

// codingAgent names the coding agent running the CLI, or "" when none is
// detected. It reads only the variables above and returns a product token
// safe for the User-Agent header.
func codingAgent(getenv func(string) string) string {
	if name := agentName(getenv("AI_AGENT")); name != "" {
		return name
	}
	for _, r := range codingAgentRules {
		v := getenv(r.env)
		if v != "" && (r.value == "" || v == r.value) {
			return r.agent
		}
	}
	return ""
}

// agentName reduces a self-reported AI_AGENT value to the agent's name, so one
// agent reports one name across its versions: "claude-code_2-1-335_agent"
// becomes "claude-code". The name is lowercased, keeps only letters, digits,
// '.', '_' and '-', and is at most maxCodingAgentLen long.
func agentName(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(strings.TrimSpace(s)) {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			b.WriteRune(c)
		}
	}
	name, _, _ := strings.Cut(b.String(), "_")
	name = strings.Trim(agentVersionSuffix.ReplaceAllString(name, ""), ".-")
	if len(name) > maxCodingAgentLen {
		name = name[:maxCodingAgentLen]
	}
	return name
}

// cliUserAgent is the User-Agent of every API request: the CLI and its
// version, then "Coding-Agent/<name>" when a coding agent runs it.
func cliUserAgent() string {
	ua := "flashduty-cli/" + versionStr
	if agent := codingAgent(os.Getenv); agent != "" {
		ua += " Coding-Agent/" + agent
	}
	return ua
}
