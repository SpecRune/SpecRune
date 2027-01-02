package cli

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/workflow"
)

func TestWorkflowDescribeJSON(t *testing.T) {
	tdd, _ := workflow.ResolveWorkflowTemplate("tdd")
	custom := "#### 90.10  发布 [required]  \r\n" + strings.Repeat("指南", 1000) +
		"\r\n---\r\n略过\r\n#### 2.03 改名\r\n最后"
	for _, tc := range []struct{ name, text, ids string }{
		{"native", workflow.DefaultWorkflowMD(), "1.0 1.1 1.2 1.3 1.4 1.5 2.1 2.2 2.3 2.4 3.1 3.2 3.3 3.4"},
		{"tdd", tdd.Content, "1.0 1.1 1.2 1.3 2.1 2.2 2.3 2.4 2.5 3.1 3.2 3.3"},
		{"custom", custom, "90.10 2.03"},
		{"BOM", "\ufeff#### 1.0 首步\r\n\ufeff正文\r\n#### 2.0 后续\r\n", "1.0 2.0"},
		{"double BOM", "\ufeff\ufeff#### 1.0 正文\n#### 2.0 首步\n", "2.0"},
		{"empty", "#### 没有编号\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, root := newInitApp(t)
			if err := disk.WriteFileAtomic(filepath.Join(root, workflowHashKey), []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{"workflow", "describe", "--json"}
			switch tc.name {
			case "native":
				app.Cwd = filepath.Join(root, "sub")
				if err := os.Mkdir(app.Cwd, 0o700); err != nil {
					t.Fatal(err)
				}
			case "tdd":
				app.Cwd = t.TempDir()
				t.Setenv("SPECRUNE_REPO", root)
			case "custom":
				app.Cwd = t.TempDir()
				t.Setenv("SPECRUNE_REPO", app.Cwd)
				args = append(args, "--repo", root)
			}
			before := treeFingerprint(t, root)
			got := jsonCLI(app, args...)
			if got.code != 0 || got.stderr != "" || treeFingerprint(t, root) != before {
				t.Fatalf("只读查询失败或改动了项目，退出码 %d，stderr=%q", got.code, got.stderr)
			}
			var def struct {
				Schema   int
				Revision string
				Steps    []map[string]string
			}
			if err := json.Unmarshal([]byte(got.stdout), &def); err != nil {
				t.Fatal(err)
			}
			ids := strings.Fields(tc.ids)
			if def.Schema != 1 || def.Revision != fmt.Sprintf("%x", sha256.Sum256([]byte(tc.text))) ||
				def.Steps == nil || len(def.Steps) != len(ids) {
				t.Fatalf("定义不符，schema=%d revision=%q steps=%d", def.Schema, def.Revision, len(def.Steps))
			}
			w := workflow.Workflow{Text: tc.text}
			for i, id := range ids {
				step, guide := def.Steps[i], w.Step(id)
				heading, _, _ := strings.Cut(guide, "\n")
				title := strings.TrimSpace(strings.TrimPrefix(heading, "#### "+id))
				if step["id"] != id || step["title"] != title || step["guide"] != guide || len(step) != 3 {
					t.Errorf("步骤 %d 应与 Step(%q) 一致，实际 id=%q title=%q", i, id, step["id"], step["title"])
				}
			}
		})
	}
}

func TestWorkflowDescribeErrors(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"missing", "", "workflow.md"},
		{"duplicate", "#### 2.1 首段\n#### 3.1 次段\n#### 2.1 重复", "2.1"},
		{"BOM duplicate", "\ufeff#### 2.1 首段\n#### 2.1 重复", "2.1"},
		{"invalid UTF-8", "#### 1.2 好的部分\n---\n\xff", "UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, root := newInitApp(t)
			if err := os.Mkdir(disk.WorkflowDir(root), 0o700); err != nil {
				t.Fatal(err)
			}
			if tc.text != "" {
				if err := os.WriteFile(filepath.Join(root, workflowHashKey), []byte(tc.text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got := jsonCLI(app, "workflow", "describe", "--json", "--repo", root)
			if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, tc.want) {
				t.Errorf("应报错且不得返回部分定义，退出码 %d，stdout %d 字节，stderr=%q", got.code, len(got.stdout), got.stderr)
			}
		})
	}
}

func TestWorkflowDescribeGroupHelp(t *testing.T) {
	app, root := newInitApp(t)
	t.Chdir(root)
	if err := disk.WriteFileAtomic(filepath.Join("help", workflowHashKey), []byte("#### 1.2 测试"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := treeFingerprint(t, root)
	group := jsonCLI(app, "workflow", "--help")
	if group.code != 0 || group.stderr != "" {
		t.Fatalf("组帮助异常：%+v", group)
	}
	for _, entry := range []string{
		"specrune workflow describe --json", "specrune workflow sync",
		"-list", "-template string", "-t string", "-force", "-create-new", "-repo string",
	} {
		if !strings.Contains(group.stdout, "\n  "+entry) {
			t.Errorf("组帮助缺少 %q：\n%s", entry, group.stdout)
		}
	}
	for _, token := range []string{"help", "-h", "--help"} {
		if got := jsonCLI(app, "workflow", "--repo", "help", "--template", "tdd", "--create-new", token); got != group {
			t.Errorf("workflow %s 与组帮助不一致：%+v", token, got)
		}
		got := jsonCLI(app, "workflow", "describe", token, "--json")
		if got != group {
			t.Errorf("workflow describe %s 与组帮助不一致：%+v", token, got)
		}
		sync := jsonCLI(app, "workflow", "sync", "--repo", "help", token)
		if sync.code != 0 || sync.stderr != "" || !strings.Contains(sync.stdout, "-check") ||
			!strings.Contains(sync.stdout, "-dry-run") || strings.Contains(sync.stdout, "-template") {
			t.Errorf("workflow sync %s 应展示同步选项：%+v", token, sync)
		}
	}
	got := jsonCLI(app, "workflow", "describe", "--json", "--repo", "help")
	if got.code != 0 || !json.Valid([]byte(got.stdout)) || !strings.Contains(got.stdout, "测试") {
		t.Errorf("--repo help 应读取名为 help 的项目：%+v", got)
	}
	if treeFingerprint(t, root) != before {
		t.Error("帮助和只读查询不应改动目录")
	}
}

func TestWorkflowDescribeUsage(t *testing.T) {
	for _, args := range [][]string{
		{}, {"--json", "extra"}, {"--json", "--repo"}, {"--json", "--repo="},
		{"--json", "--force"}, {"--json", "--template", "tdd"}, {"--json", "--", "help"},
	} {
		app, _ := newInitApp(t)
		cmd := append([]string{"describe"}, args...)
		err := app.cmdWorkflow(cmd)
		if _, ok := errors.AsType[*UsageError](err); !ok {
			t.Errorf("%v 应先报用法错误，得到 %v", cmd, err)
		}
		got := jsonCLI(app, append([]string{"workflow"}, cmd...)...)
		if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, "workflow describe --json") {
			t.Errorf("%v 应提示用法，得到 %+v", cmd, got)
		}
	}
}
