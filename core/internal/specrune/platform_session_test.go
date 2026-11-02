package specrune

import (
	"strings"
	"testing"
)

func TestResolveSessionEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name     string
		env      map[string]string
		explicit string
		want     string
		conflict bool
	}{
		{name: "no identity"},
		{name: "codex", env: map[string]string{"CODEX_THREAD_ID": "inner"}, want: "codex_inner"},
		{name: "claude shared alias", env: map[string]string{"CLAUDE_CODE_SESSION_ID": "one"}, want: "claude_one"},
		{name: "generic only", env: map[string]string{EnvContextID: "custom"}, want: "custom"},
		{name: "generic agrees after normalization", env: map[string]string{EnvContextID: " codex_a b ", "CODEX_THREAD_ID": "a b"}, want: "codex_a_b"},
		{name: "native conflict", env: map[string]string{"DSH_SESSION_ID": "outer", "CODEX_THREAD_ID": "inner"}, conflict: true},
		{name: "claude conflict", env: map[string]string{"CLAUDE_CODE_SESSION_ID": "outer", "CODEX_THREAD_ID": "inner"}, conflict: true},
		{name: "generic override", env: map[string]string{EnvContextID: "pi_inner", "CODEX_THREAD_ID": "outer", "CLAUDE_CODE_SESSION_ID": "outer"}, want: "pi_inner"},
		{name: "same raw id different platforms", env: map[string]string{"DSH_SESSION_ID": "one", "CODEX_THREAD_ID": "one"}, conflict: true},
		{name: "native aliases agree", env: map[string]string{"COPILOT_SESSION_ID": "one", "COPILOT_SESSIONID": "one"}, want: "copilot_one"},
		{name: "native aliases conflict", env: map[string]string{"COPILOT_SESSION_ID": "one", "COPILOT_SESSIONID": "two"}, conflict: true},
		{name: "conversation beats transcript", env: map[string]string{"CURSOR_CONVERSATION_ID": "one", "CURSOR_TRANSCRIPT_PATH": "/session.jsonl"}, want: "cursor_one"},
		{name: "session beats transcript", env: map[string]string{"GEMINI_SESSION_ID": "one", "GEMINI_TRANSCRIPT_PATH": "/session.jsonl"}, want: "gemini_one"},
		{name: "cross platform transcript conflict", env: map[string]string{"CODEX_THREAD_ID": "one", "CURSOR_TRANSCRIPT_PATH": "/session.jsonl"}, conflict: true},
		{name: "explicit recovers", env: map[string]string{EnvContextID: "outer", "DSH_SESSION_ID": "outer", "CODEX_THREAD_ID": "inner"}, explicit: "codex_inner", want: "codex_inner"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, got, err := ResolveSessionFor(ResolveOptions{ContextKeyOverride: tc.explicit, Env: func(k string) string { return tc.env[k] }})
			if tc.conflict {
				if err == nil || got != "" || !strings.Contains(err.Error(), "--context-key") {
					t.Fatalf("expected actionable conflict, got key=%q err=%v", got, err)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("key=%q want=%q err=%v", got, tc.want, err)
			}
		})
	}
}
