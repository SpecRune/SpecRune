package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

// 本文件锁住 `specrune context compile` 的 stdout 契约（req:subagent-dispatch#subagent-dispatch）：
//
//	单行 JSON，四个键 role / task / context / snapshotId 恒在；
//	快照在编译成功处落盘，snapshotId 可回查；
//	research 无 task 走规范目录树概览，implement / check 无 task 报错。
//
// 消费方是子代理自己（agent 定义要求它在开工前跑这条命令、解析一行 JSON），
// 输出形态的任何漂移都会让派发链路第一跳就断。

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
	for _, meta := range specrune.ListSnapshots(root) {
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

// TestContextCompilePackageIgnoredForOtherRoles：--package 只对 research 生效，其他角色静默忽略——
// 不因它多出告警、编译块与不传时逐字节相同。包名刻意拼错：角色若误消费了它，
// 「拼错的包名必须告警」会把 warnings 顶出差异。
func TestContextCompilePackageIgnoredForOtherRoles(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)
	task := createBudgetTask(t, app, root, "pkgrole")
	for _, role := range []string{"implement", "check"} {
		_, plain := runCompile(t, app, "--role", role, "--task", task)
		_, withPkg := runCompile(t, app, "--role", role, "--task", task, "--package", "no-such-pkg")
		if fmt.Sprint(withPkg["warnings"]) != fmt.Sprint(plain["warnings"]) {
			t.Fatalf("%s 角色应静默忽略 --package，实际 warnings 不同:\n不带: %v\n带: %v", role, plain["warnings"], withPkg["warnings"])
		}
		if plain["context"] != withPkg["context"] {
			t.Fatalf("%s 角色带不带 --package 的编译块应逐字节相同", role)
		}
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

// createBudgetTask 建一个任务目录并返回目录名（不猜日期，用 glob 找回）。
// 与 TestContextCompileImplementWithTask 同一写法：日期前缀由产品决定，测试不复制。
func createBudgetTask(t *testing.T, app *App, root, slug string) string {
	t.Helper()
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdTask([]string{"create", "预算契约", "--slug", slug, "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(root, ".specrune", "tasks", "*-"+slug))
	if len(matches) != 1 {
		t.Fatalf("应恰好找到一个任务目录，实际 %v", matches)
	}
	return filepath.Base(matches[0])
}

// seedBudgetFixture 铺「清单里三条各约 3.6KB 的规范」：2048 预算必然丢条目，
// 默认 128KB 预算全收。两侧都要真的走到对应分支，断言才有信息量。
func seedBudgetFixture(t *testing.T, root, taskDirName string) {
	t.Helper()
	var lines []string
	for i := range 3 {
		rel := fmt.Sprintf(".specrune/spec/backend/budget-%d.md", i)
		body := fmt.Sprintf("# 预算规范 %d\n\n%s\n", i, strings.Repeat("内容", 600))
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf(`{"file": %q, "reason": "预算候选 %d"}`, rel, i))
	}
	manifest := filepath.Join(root, ".specrune", "tasks", taskDirName, "implement.jsonl")
	if err := os.WriteFile(manifest, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// loadCompileSnapshot 按 snapshotId 读回落盘记录：--budget 是否真的传到了
// CompileParams.Budget，只有快照的 limits 能证明——只看 context 变短可能是巧合。
func loadCompileSnapshot(t *testing.T, root, snapshotID string) *specrune.SnapshotRecord {
	t.Helper()
	rec, err := specrune.LoadSnapshot(root, snapshotID)
	if err != nil {
		t.Fatalf("读取快照 %s 失败: %v", snapshotID, err)
	}
	return rec
}

// TestContextCompileBudgetFlag 锁 --budget 的透传与硬顶（req:core/injection-chain-impl#byte-budget-table）：
// 显式预算必须成为本次编译的 maxTotalBytes，且正文不越过它。
func TestContextCompileBudgetFlag(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)
	dirName := createBudgetTask(t, app, root, "budgetflag")
	seedBudgetFixture(t, root, dirName)

	_, parsed := runCompile(t, app, "--role", "implement", "--task", dirName, "--budget", "2048")
	_, _, context, snapshotID := requireKeys(t, parsed)
	if got := len(context); got > 2048 {
		t.Fatalf("--budget 2048 未生效：context %d 字节", got)
	}
	rec := loadCompileSnapshot(t, root, snapshotID)
	if got := rec.Limits["maxTotalBytes"]; got != 2048 {
		t.Fatalf("--budget 未传到 CompileParams.Budget：快照 maxTotalBytes=%d，期望 2048", got)
	}
	// 小预算必须真的丢东西，否则「被硬顶裁过」这一侧没被覆盖。
	if len(rec.Dropped) == 0 {
		t.Fatalf("2048 预算放不下三条 3.6KB 规范，Dropped 不应为空: %+v", rec.Entries)
	}
}

// TestContextCompileDefaultBudgetUnchanged 锁「不传 --budget 时默认值不变」。
// 默认从 128KB 降到 64KB 会让所有派发少拿上下文，这不许由一次 CLI 改动顺带发生。
func TestContextCompileDefaultBudgetUnchanged(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)
	dirName := createBudgetTask(t, app, root, "budgetdefault")
	seedBudgetFixture(t, root, dirName)

	_, parsed := runCompile(t, app, "--role", "implement", "--task", dirName)
	_, _, context, snapshotID := requireKeys(t, parsed)
	rec := loadCompileSnapshot(t, root, snapshotID)
	if got := rec.Limits["maxTotalBytes"]; got != config.DefaultContextInjectionMaxTotalBytes {
		t.Fatalf("默认预算被改动：maxTotalBytes=%d，期望 %d", got, config.DefaultContextInjectionMaxTotalBytes)
	}
	// 默认预算下三条规范全收、零丢弃：这是「默认值没变小」的行为侧证据。
	if len(rec.Dropped) != 0 {
		t.Fatalf("默认预算下不应有丢弃: %+v", rec.Dropped)
	}
	if len(context) == 0 {
		t.Fatal("默认预算下 context 不应为空")
	}
	// stdout 契约不变：仍是四键（+ 可选 warnings），内部量不得混进机器输出。
	for _, k := range []string{"bytes", "budget", "budgetDrops"} {
		if _, has := parsed[k]; has {
			t.Fatalf("stdout 契约被扩张：多出键 %q: %v", k, parsed)
		}
	}
	// 预算充裕时不写预算诊断：告警每轮都响就等于没有告警。只比对「预算」字样，
	// 不比对整段 stderr——建任务等前置步骤本来就会写自己的告警。
	if got := app.Stderr.(*strings.Builder).String(); strings.Contains(got, "条因总预算未注入") {
		t.Fatalf("预算充裕时不得产生超预算告警，实际: %q", got)
	}
}

// TestContextCompileGhostManifestEntryWarns 锁「清单条目指向不存在的文件」的端到端形态：
// stdout 单行 JSON 的 `warnings` 键点名该路径，快照 Dropped 的原因说「不存在」。
//
// 只记快照 Dropped 时 warnings 是 omitempty、键直接消失——解析 stdout 的一方看到的是
// 一份「看起来完整」的四键结果，只能去翻快照文件才知道少了一条规范。
// 同一用例锁住反面：清单全部存在时 `warnings` 键仍不出现（已存在文件的行为不变）。
func TestContextCompileGhostManifestEntryWarns(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)
	dirName := createBudgetTask(t, app, root, "ghostentry")

	real := ".specrune/spec/backend/index.md"
	ghost := ".specrune/spec/backend/ghost.md"
	manifest := filepath.Join(root, ".specrune", "tasks", dirName, "implement.jsonl")
	write := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(manifest, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(
		fmt.Sprintf(`{"file": %q, "reason": "后端规范"}`, real),
		fmt.Sprintf(`{"file": %q, "reason": "不存在的规范"}`, ghost),
	)

	_, parsed := runCompile(t, app, "--role", "implement", "--task", dirName)
	_, _, _, snapshotID := requireKeys(t, parsed)
	ws, _ := parsed["warnings"].([]any)
	named := false
	for _, w := range ws {
		if strings.Contains(fmt.Sprint(w), ghost) {
			named = true
		}
	}
	if !named {
		t.Fatalf("ghost 条目应在 stdout 的 warnings 键里点名 %s，实际 warnings=%v", ghost, ws)
	}
	rec := loadCompileSnapshot(t, root, snapshotID)
	if len(rec.Dropped) != 1 || rec.Dropped[0].File != ghost {
		t.Fatalf("快照 Dropped 应恰有 %s 一条，实际 %+v", ghost, rec.Dropped)
	}
	if !strings.Contains(rec.Dropped[0].Reason, "不存在") {
		t.Fatalf("Dropped 原因应说明路径不存在，实际 %q", rec.Dropped[0].Reason)
	}

	write(fmt.Sprintf(`{"file": %q, "reason": "后端规范"}`, real))
	_, parsed = runCompile(t, app, "--role", "implement", "--task", dirName)
	requireKeys(t, parsed)
	if _, has := parsed["warnings"]; has {
		t.Fatalf("清单全部存在时不应有 warnings 键: %v", parsed["warnings"])
	}
}

// TestContextCompileBudgetWarning 锁超预算告警：报告字节、预算、丢弃条数与可执行提示，
// 且只走 stderr——stdout 仍是单行 JSON（runCompile 已断言单行与可解析）。
func TestContextCompileBudgetWarning(t *testing.T) {
	root, app := initProject(t)
	seedSpec(t, root)
	dirName := createBudgetTask(t, app, root, "budgetwarn")
	seedBudgetFixture(t, root, dirName)

	_, parsed := runCompile(t, app, "--role", "implement", "--task", dirName, "--budget", "2048")
	_, _, context, snapshotID := requireKeys(t, parsed)
	rec := loadCompileSnapshot(t, root, snapshotID)

	stderr := app.Stderr.(*strings.Builder).String()
	for _, want := range []string{"预算", "2048", "--budget", "条因总预算未注入"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("stderr 告警缺少 %q，实际: %q", want, stderr)
		}
	}
	// 报告的是真实字节数，不是占位符。
	if !strings.Contains(stderr, strconv.Itoa(rec.Meta.Bytes)) {
		t.Fatalf("告警应含本次注入块字节数 %d，实际: %q", rec.Meta.Bytes, stderr)
	}
	// 告警不得混进 stdout（机器输出只能有一个 JSON 值）。
	if strings.Contains(parsed["context"].(string), "条因总预算未注入") {
		t.Fatal("告警不得写进 context 正文或 stdout")
	}
	if len(context) == 0 {
		t.Fatal("context 不应为空")
	}
}

// TestCompileBudgetWarningRule 单测告警判据本身：什么时候响、响什么，比跑一次完整编译
// 更容易把边界（触顶 vs 未触顶、有丢 vs 无丢）逐条覆盖。
func TestCompileBudgetWarningRule(t *testing.T) {
	cases := []struct {
		name string
		res  *ipc.CompileResult
		want bool
	}{
		{"nil", nil, false},
		{"无预算上限", &ipc.CompileResult{Bytes: 999999, Budget: 0}, false},
		{"预算充裕", &ipc.CompileResult{Bytes: 100, Budget: 1000, Agent: "implement"}, false},
		{"恰好触顶", &ipc.CompileResult{Bytes: 1000, Budget: 1000, Agent: "implement"}, true},
		{"未触顶但有预算丢弃", &ipc.CompileResult{Bytes: 100, Budget: 1000, BudgetDrops: 2, Agent: "implement"}, true},
	}
	for _, c := range cases {
		got := compileBudgetWarning(c.res) != ""
		if got != c.want {
			t.Fatalf("%s：告警=%v，期望 %v（文案 %q）", c.name, got, c.want, compileBudgetWarning(c.res))
		}
	}

	// 处方必须按角色给：research 走导航，没有 research.jsonl 可精简。
	research := compileBudgetWarning(&ipc.CompileResult{Bytes: 1000, Budget: 1000, BudgetDrops: 3, Agent: "research"})
	if strings.Contains(research, "research.jsonl") {
		t.Fatalf("research 的告警不得建议精简 jsonl 清单: %q", research)
	}
	if !strings.Contains(research, "--budget") || !strings.Contains(research, "3 条") {
		t.Fatalf("research 告警应给出条数与 --budget 提示: %q", research)
	}
	impl := compileBudgetWarning(&ipc.CompileResult{Bytes: 1000, Budget: 1000, BudgetDrops: 1, Agent: "implement"})
	if !strings.Contains(impl, "implement.jsonl") {
		t.Fatalf("implement 告警应指向对应清单: %q", impl)
	}
}

// TestContextCompileBudgetInvalidIsUsageError 锁取值校验：写法错误是调用方有误，
// 退出码 2（*UsageError），不得静默退回配置默认值让「我调了预算」与「没调」同形。
func TestContextCompileBudgetInvalidIsUsageError(t *testing.T) {
	_, app := initProject(t)
	cases := [][]string{
		{"--budget", "abc"},
		{"--budget", "0"},
		{"--budget", "-5"},
		{"--budget"}, // 裸 --budget：落在 bools，也必须报错
	}
	for _, args := range cases {
		full := append([]string{"compile", "--role", "research"}, args...)
		err := app.cmdContext(full)
		if err == nil {
			t.Fatalf("args %v 应报用法错", args)
		}
		if _, ok := errors.AsType[*UsageError](err); !ok {
			t.Fatalf("args %v 应为 *UsageError（退出码 2），实际 %T %v", args, err, err)
		}
	}
}
