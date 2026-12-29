package goalguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHookCommandPositions(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{"specrune task finish --json", "finish"},
		{"specrune goal status --ref demo && specrune task finish", "finish"},
		{"'/path with spaces/specrune' goal finish --ref demo", ""},
		{"specrune task finish>result.json", "finish"},
		{"specrune task finish</dev/null", "finish"},
		{"specrune task finish --help>help.txt", ""},
		{"echo 'specrune task finish>result.json'", ""},
		{"'/path with spaces/specrune' task finish --force --json", "finish"},
		{"true&&specrune task archive demo --no-commit", "archive"},
		{"specrune task current --json; specrune task finish -- --help", "finish"},
		{"echo ok # comment\nspecrune task start other", "start"},
		{"env EXAMPLE='a b' specrune task set-status demo completed", "set-status"},
		{"command specrune task create 'another task' --slug another", "create"},
		{"false || /bin/specrune task rebind other", "rebind"},
		{"specrune task archive demo --json | cat", "archive"},
		{"./specrune-goal status && specrune task finish", "finish"},
		{"(exec specrune.js task rename demo next)", "rename"},
		{"env A=1 command specrune.exe task set-branch 'branch'", "set-branch"},
		{"specrune task set-base-branch main", "set-base-branch"},
		{"echo '#' ; specrune task fin\\\nish", "finish"},
		{"specrune task current --json && specrune task list --all", ""},
		{"specrune task finish --help", ""},
		{"specrune task archive demo -h", ""},
		{"specrune task create help", ""},
		{"printf '%s' 'example; specrune task finish'", ""},
		{"grep -F \"specrune task finish\" workflow.md", ""},
		{"echo specrune task finish # comment; specrune task archive", ""},
		{"echo ';' specrune task archive", ""},
		{"echo \\; specrune task finish", ""},
		{"cat <<'DOC'\nspecrune task finish\nDOC", ""},
		{"'/path with spaces/specrune-goal' finish --ref demo", ""},
		{"my-specrune task finish", ""},
		{"'/custom/selected tool' task finish", "finish"},
		{"env A=1 '/npm/selected tool' task archive demo", "archive"},
		{"'/npm/selected tool' task finish --help", ""},
		{"'/npm/other/selected tool' task finish", ""},
		{"'/unrelated/selected tool' task finish", ""},
		{"specrune task finish 'unterminated", ""},
	} {
		if got := hookAction(tc.command, "/custom/selected tool", "/npm/selected tool"); got != tc.want {
			t.Errorf("hookAction(%q) = %q, want %q", tc.command, got, tc.want)
		}
	}
}

func TestHookThreadScopeAndLimits(t *testing.T) {
	root := t.TempDir()
	cwd := filepath.Join(root, "nested")
	dir := filepath.Join(root, ".specrune", ".runtime", "codex-goal")
	for _, path := range []string{cwd, dir} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	const session = "test-thread"
	path := filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(session))))
	pin := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	event := func(overrides doc) string {
		t.Helper()
		v := doc{
			"hook_event_name": "PreToolUse", "tool_name": "Bash", "session_id": session,
			"cwd": cwd, "tool_input": doc{"command": "specrune task finish --json"},
		}
		maps.Copy(v, overrides)
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	checkReply := func(raw string, deny bool) {
		t.Helper()
		var out bytes.Buffer
		RunHook([]byte(raw), &out)
		if !deny {
			if out.Len() != 0 {
				t.Fatalf("expected no output, got %q", out.String())
			}
			return
		}
		var response map[string]map[string]string
		if err := json.Unmarshal(out.Bytes(), &response); err != nil {
			t.Fatalf("missing or invalid denial %q: %v", out.String(), err)
		}
		result := response["hookSpecificOutput"]
		if result["hookEventName"] != "PreToolUse" || result["permissionDecision"] != "deny" ||
			!strings.Contains(result["permissionDecisionReason"], " goal status --ref") ||
			!strings.Contains(result["permissionDecisionReason"], "Direct task finish") {
			t.Fatalf("unexpected decision: %v", result)
		}
	}
	raw := event(nil)
	checkReply(raw, false)
	for _, phase := range []string{"running", "finishing", "finished", "archiving", "uncertain"} {
		pin(fmt.Sprintf(`{"phase":%q,"contextKey":"codex_test-thread"}`, phase))
		checkReply(raw, true)
	}
	for _, phase := range []string{`"released"`, `"archived"`, "null", "[]", `"unknown"`} {
		pin(fmt.Sprintf(`{"phase":%s,"contextKey":"codex_test-thread"}`, phase))
		checkReply(raw, false)
	}
	for _, bad := range []string{"", "{", "[]", "null", `{"phase":"running","contextKey":"codex_other"}`,
		`{"phase":"released","phase":"running","contextKey":"codex_test-thread"}`} {
		pin(bad)
		checkReply(raw, false)
	}
	const active = `{"phase":"running","contextKey":"codex_test-thread"}`
	padded := active + strings.Repeat(" ", hookLimit-len(active))
	pin(padded)
	checkReply(raw, true)
	pin(padded + " ")
	checkReply(raw, false)
	pin(active + "{}")
	checkReply(raw, false)
	pin(active)
	checkReply(strings.Replace(raw, `"session_id":`, `"session_id":"other","session_id":`, 1), false)
	padded = raw + strings.Repeat(" ", hookLimit-len(raw))
	checkReply(padded, true)
	for _, bad := range []string{"", "{", "[]", "null", raw + "{}", padded + " "} {
		checkReply(bad, false)
	}
	for _, other := range []doc{
		{"hook_event_name": "PostToolUse"}, {"tool_name": "Read"}, {"session_id": "other-thread"},
		{"session_id": ""}, {"cwd": "."}, {"tool_input": nil}, {"tool_input": doc{"command": []string{"specrune"}}},
		{"tool_input": doc{"command": "specrune task current"}},
	} {
		checkReply(event(other), false)
	}
	if err := os.Mkdir(filepath.Join(cwd, ".specrune"), 0700); err != nil {
		t.Fatal(err)
	}
	checkReply(raw, false)
	raw = event(doc{"cwd": root})
	checkReply(raw, true)
	if b, err := os.ReadFile(path); err != nil || string(b) != active {
		t.Fatalf("hook changed the receipt: %v %q", err, b)
	}
	if err := os.Rename(path, path+".other"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".other", path); err != nil {
		t.Fatal(err)
	}
	checkReply(raw, false)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	checkReply(raw, false)
}
