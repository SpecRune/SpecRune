package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestGoalInputOnlyReadsProvidedDocument(t *testing.T) {
	const prd = "## 验收标准\r\n- [x] 交付\r\n  文档\r\n"
	for _, tc := range []struct {
		kind, text, field string
		want              any
	}{
		{"criteria", prd, "criteria", []any{"交付 文档"}},
		{"criteria", "# Notes\n", "criteria", []any{}},
		{"scope", prd, "scope", fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Replace(prd, "[x]", "[ ]", 1))))},
		{"review", "Verdict: green\nCandidate: green\n", "approved", false},
		{"review", "Verdict: green\n", "approved", true},
		{"workflow", "[workflow-state:in_progress]\nStep 2.1\n[/workflow-state:in_progress]\n#### 2.1 Work\n", "valid", true},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			app, root := jsonFreshApp(t)
			app.Stdin = strings.NewReader(tc.text)
			result := jsonCLI(app, "task", "goal-input", tc.kind, "--stdin", "--json")
			var data map[string]any
			if result.code != 0 || json.Unmarshal([]byte(result.stdout), &data) != nil {
				t.Fatalf("%+v", result)
			}
			want := map[string]any{"kind": tc.kind, "version": float64(1), "digest": fmt.Sprintf("%x", sha256.Sum256([]byte(tc.text))), tc.field: tc.want}
			if !reflect.DeepEqual(data, want) {
				t.Fatalf("got %v, want %v", data, want)
			}
			if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
				t.Fatalf("不应产生项目文件: %v %v", files, err)
			}
		})
	}
}

func TestGoalInputSizeBoundary(t *testing.T) {
	const prefix = "## 验收标准\n- [x] "
	text := prefix + strings.Repeat("a", (4<<20)-len(prefix))
	app, _ := jsonFreshApp(t)
	app.Stdin = strings.NewReader(text)
	if got := jsonCLI(app, "task", "goal-input", "scope", "--stdin"); got.code != 0 ||
		!strings.Contains(got.stdout, fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Replace(text, "[x]", "[ ]", 1))))) {
		t.Fatalf("4 MiB 范围读取失败: %+v", got)
	}
}

func TestGoalInputRejectsBadInput(t *testing.T) {
	const marker = "PrivateText"
	for _, tc := range []struct {
		args, text string
		code       int
	}{
		{"criteria", marker, 2},
		{"criteria --stdin extra", marker, 2},
		{"--stdin", marker, 2},
		{"other --stdin", marker, 2},
		{"scope --stdin --file missing", marker, 2},
		{"scope --stdin", "", 1},
		{"criteria --stdin", " \t\n", 1},
		{"workflow --stdin", marker + "\xff", 1},
		{"review --stdin", marker + "\x00Verdict: green", 1},
		{"review --stdin", marker + strings.Repeat("x", 4<<20), 1},
		{"criteria --stdin", "## 验收标准\n- [ ]\n", 1},
		{"workflow --stdin", "[workflow-state:in_progress]\nStep 9.1\n[/workflow-state:in_progress]\n", 1},
	} {
		for _, jsonOut := range []bool{false, true} {
			app, _ := jsonFreshApp(t)
			app.Stdin = strings.NewReader(tc.text)
			args := append([]string{"task", "goal-input"}, strings.Fields(tc.args)...)
			if jsonOut {
				args = append(args, "--json")
			}
			res := jsonCLI(app, args...)
			if res.code != tc.code || res.stdout != "" || res.stderr == "" || strings.Contains(res.stderr, marker) {
				t.Errorf("%v: got %d, want %d, stdout %d bytes, stderr %.120s", args, res.code, tc.code, len(res.stdout), res.stderr)
			}
		}
	}
}
