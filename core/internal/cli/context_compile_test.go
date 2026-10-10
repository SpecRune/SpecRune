package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis"
)

// 本文件锁住 `specrune context compile` 的 stdout 契约（req:injection-chain#subagent-dispatch）：
//
//	单行 JSON，四个键 role / task / context / snapshotId 恒在；
//	快照在编译成功处落盘，snapshotId 可回查；
//	research 无 task 走规范目录树概览，implement / check 无 task 报错。
//
// 消费方是扩展的 specrune_subagent（execFile 异步读一行、解析一行），
// 输出形态的任何漂移都会让派发链路第一跳就断。

// runCompile 跑一次 context compile 并解析 stdout 的单行 JSON。
func runCompile(t *testing.T, app *App, args ...string) (string, map[string]any) {
	t.Helper()
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdContext(append([]string{"compile"}, args...)); err != nil {
		t.Fatalf("context compile %v 失败: %v", args, err)
	}
	raw := out.String()
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout 必须是单行 JSON，实际 %d 行:\n%s", len(lines), raw)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &parsed); err != nil {
		t.Fatalf("stdout 不是合法 JSON: %v\n%s", err, raw)
	}
	return raw, parsed
}

func requireKeys(t *testing.T, parsed map[string]any) (role, task, context, snapshotID string) {
	t.Helper()
	for _, k := range []string{"role", "task", "context", "snapshotId"} {
		if _, ok := parsed[k]; !ok {
			t.Fatalf("契约键 %q 缺失: %v", k, parsed)
		}
	}
	role, _ = parsed["role"].(string)
	task, _ = parsed["task"].(string)
	context, _ = parsed["context"].(string)
	snapshotID, _ = parsed["snapshotId"].(string)
	return role, task, context, snapshotID
}

// seedSpec 铺一个最小规范树，让 research 概览与 implement 注入有东西可编译。
func seedSpec(t *testing.T, root string) {
	t.Helper()
	specDir := filepath.Join(root, ".specrune", "spec", "backend")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(specDir, "index.md"),
		[]byte("# Backend\n\n示例规范：所有函数必须有错误处理。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestContextCompileResearchWithoutTask(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)

	_, parsed := runCompile(t, app, "--role", "research", "--json")
	role, _, context, snapshotID := requireKeys(t, parsed)

	if role != "research" {
		t.Fatalf("role 应为 research，实际 %q", role)
	}
	if strings.TrimSpace(context) == "" {
		t.Fatal("research 无 task 也应产出规范目录树概览，实际 context 为空")
	}
	if snapshotID == "" {
		t.Fatal("编译成功必须回传 snapshotId")
	}
	// 快照必须真的落盘且 id 对得上：这是「看板看到的」与「编译产出的」
	// 是同一份的可观测性根基（req:injection-chain#injection-snapshot）。
	found := false
	for _, meta := range trellis.ListSnapshots(root) {
		if meta.ID == snapshotID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("快照 %s 未落盘到 %s", snapshotID, filepath.Join(root, ".specrune", ".state"))
	}
}

// TestContextCompileResearchPackageFlag 锁 req:injection-chain#research-package-priority 的 CLI 接线：--package
// 传进 CompileParams 生效（优先包的规范进 context），与 dispatch
// --package 同 flag 同语义（两本账对称传参）。
func TestContextCompileResearchPackageFlag(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)
	// 第二个包做对照：--package backend 后它的条目排在后面（吞吐×2）。
	desktop := filepath.Join(root, ".specrune", "spec", "desktop")
	if err := os.MkdirAll(desktop, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(desktop, "index.md"),
		[]byte("# Desktop\n\n示例规范。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, parsed := runCompile(t, app, "--role", "research", "--package", "backend")
	_, _, context, _ := requireKeys(t, parsed)
	bi := strings.Index(context, ".specrune/spec/backend/index.md")
	di := strings.Index(context, ".specrune/spec/desktop/index.md")
	if bi < 0 || di < 0 {
		t.Fatalf("两包 index 都应在 context 里（backend@%d desktop@%d）", bi, di)
	}
	if bi > di {
		t.Fatalf("优先包 backend 应先行装配（backend@%d > desktop@%d）", bi, di)
	}
	// 合法包不告警：warnings 键省略（四键老契约不变）。
	if _, has := parsed["warnings"]; has {
		t.Fatalf("合法 --package 不应产生 warnings: %v", parsed["warnings"])
	}

	// 拼错的包名进 warnings 键（req:injection-chain#research-package-priority 不静默）：机器读单行 JSON 即可得。
	_, parsed = runCompile(t, app, "--role", "research", "--package", "no-such-pkg")
	if ws, _ := parsed["warnings"].([]any); len(ws) == 0 {
		t.Fatalf("拼错的 --package 应出现在 warnings 键，parsed: %v", parsed)
	}
}

func TestContextCompileImplementWithoutTaskFails(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)
	_ = root

	err := app.cmdContext([]string{"compile", "--role", "implement", "--json"})
	if err == nil {
		t.Fatal("implement 无 task 应当报错（research 豁免不适用于其余角色）")
	}
	if !strings.Contains(err.Error(), "活跃任务") {
		t.Fatalf("错误应说明缺少活跃任务，实际: %v", err)
	}
}

func TestContextCompileUnknownRoleIsUsageError(t *testing.T) {
	_, app := initProject(t)

	err := app.cmdContext([]string{"compile", "--role", "writer", "--json"})
	if err == nil {
		t.Fatal("未知角色应当报错")
	}
	if _, ok := errors.AsType[*UsageError](err); !ok {
		t.Fatalf("角色写错属调用方式有误（退出码 2），实际: %T %v", err, err)
	}
}

func TestContextCompileImplementWithTask(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)

	// 造一个任务：目录名是 MM-DD-slug 形态，用 glob 找回，不猜日期。
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdTask([]string{"create", "编译契约", "--slug", "compilex", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(root, ".specrune", "tasks", "*-compilex"))
	if len(matches) != 1 {
		t.Fatalf("应恰好找到一个任务目录，实际 %v", matches)
	}
	dirName := filepath.Base(matches[0])

	_, parsed := runCompile(t, app, "--role", "implement", "--task", dirName, "--json")
	role, task, context, snapshotID := requireKeys(t, parsed)

	if role != "implement" {
		t.Fatalf("role 应为 implement，实际 %q", role)
	}
	// task 键回传的是 NormalizeTaskRef 规范化后的引用；裸目录名原样保留。
	if task != dirName {
		t.Fatalf("task 应为 %q，实际 %q", dirName, task)
	}
	if strings.TrimSpace(context) == "" {
		t.Fatal("implement 编译结果不应为空（含清单为空的显式说明）")
	}
	if snapshotID == "" {
		t.Fatal("编译成功必须回传 snapshotId")
	}
}
