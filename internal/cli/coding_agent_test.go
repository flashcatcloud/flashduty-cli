package cli

import (
	"strings"
	"testing"
)

func TestCodingAgent(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"none", nil, ""},
		{"claude code", map[string]string{"CLAUDECODE": "1"}, "claude-code"},
		{"codex thread", map[string]string{"CODEX_THREAD_ID": "t-1"}, "codex"},
		{"codex ci", map[string]string{"CODEX_CI": "1"}, "codex"},
		{"cursor agent", map[string]string{"CURSOR_AGENT": "1"}, "cursor"},
		{"cursor agent exec", map[string]string{"CURSOR_EXTENSION_HOST_ROLE": "agent-exec"}, "cursor"},
		{"cursor other role", map[string]string{"CURSOR_EXTENSION_HOST_ROLE": "user"}, ""},
		{"gemini", map[string]string{"GEMINI_CLI": "1"}, "gemini-cli"},
		{"qwen code", map[string]string{"QWEN_CODE": "1"}, "qwen-code"},
		{"AI_AGENT wins", map[string]string{"AI_AGENT": "My-Agent", "CLAUDECODE": "1"}, "my-agent"},
		{"AI_AGENT claude code format", map[string]string{"AI_AGENT": "claude-code_2-1-335_agent"}, "claude-code"},
		{"AI_AGENT other version", map[string]string{"AI_AGENT": "claude-code_2-2-0_agent"}, "claude-code"},
		{"AI_AGENT dotted version", map[string]string{"AI_AGENT": "devin-desktop-3.14"}, "devin-desktop"},
		{"AI_AGENT v version", map[string]string{"AI_AGENT": "opencode-v1.2"}, "opencode"},
		{"AI_AGENT keeps digits in name", map[string]string{"AI_AGENT": "v0"}, "v0"},
		{"AI_AGENT sanitized", map[string]string{"AI_AGENT": " a/b (c);d\r\nX-Evil: 1"}, "abcdx-evil1"},
		{"AI_AGENT only junk falls through", map[string]string{"AI_AGENT": "/ ()", "CODEX_CI": "1"}, "codex"},
		{"AI_AGENT underscore in name", map[string]string{"AI_AGENT": "claude_code"}, "claude_code"},
		{"AI_AGENT name ending in _agent", map[string]string{"AI_AGENT": "my_agent"}, "my_agent"},
		{"AI_AGENT underscore name with version", map[string]string{"AI_AGENT": "my_agent_1.2"}, "my_agent"},
		{"AI_AGENT only version falls through", map[string]string{"AI_AGENT": "_1-2_agent", "CODEX_CI": "1"}, "codex"},
		{"AI_AGENT truncated", map[string]string{"AI_AGENT": strings.Repeat("a", 100)}, strings.Repeat("a", maxCodingAgentLen)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := codingAgent(func(k string) string { return tt.env[k] })
			if got != tt.want {
				t.Errorf("codingAgent() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCLIUserAgent(t *testing.T) {
	for _, k := range []string{"AI_AGENT", "CLAUDECODE", "CODEX_THREAD_ID", "CODEX_CI", "CURSOR_AGENT", "CURSOR_EXTENSION_HOST_ROLE", "GEMINI_CLI", "QWEN_CODE"} {
		t.Setenv(k, "")
	}
	if got, want := cliUserAgent(), "flashduty-cli/"+versionStr; got != want {
		t.Errorf("without agent: %q, want %q", got, want)
	}
	t.Setenv("CLAUDECODE", "1")
	if got, want := cliUserAgent(), "flashduty-cli/"+versionStr+" Coding-Agent/claude-code"; got != want {
		t.Errorf("with agent: %q, want %q", got, want)
	}
}
