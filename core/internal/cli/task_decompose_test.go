package cli

// `task start` 的拆分闸门、`task next`、父任务 `finish` 闸门与 `validate` 三条条款
// 在 **CLI 层** 的端到端回归（req:task-decomposition#task-decomposition-contract）。
//
// 为什么必须在 CLI 层再验一遍：闸门的价值全在「位置」与「退出码」上。放在
// recordStartState 之后，退出码与文案一字不差，只是磁盘上已经留下被翻过的状态
// 和一个指向它的会话指针；把拒绝写成 usagef，退出码从 1 变 2，脚本判据全错。
// 包级测试看得见前者，看不见后者。

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// newDecomposeTask 造一个只建不绑的任务，返回 app / root / ref。
//
// 刻意**不**预写 decompose_reason：本文件测的正是闸门，夹具不能先把闸门解开。
func newDecomposeTask(t *testing.T, slug string) (*App, string, string) {
	t.Helper()
	t.Setenv(specrune.EnvContextID, "")
	app, root, _ := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "拆分", "--slug", slug, "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	return app, root, specrune.DatePrefix() + "-" + slug
}

// writePRDFor 覆盖任务的 prd.md。
func writePRDFor(t *testing.T, root, ref, body string) {
	t.Helper()
	dir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		t.Fatal(err)
	}
	writePRDFile(t, dir, body)
}

// writePRDFile 把正文写进任务目录的 prd.md。
func writePRDFile(t *testing.T, taskDir, body string) {
	t.Helper()
	if err := specrune.WriteTextHostNewline(filepath.Join(taskDir, specrune.FilePRD), body, 0o644); err != nil {
		t.Fatalf("写 prd.md: %v", err)
	}
}

// overThresholdPRD 是一份验收 6 条、交付物 4 个的 PRD（两条都超）。
func overThresholdPRD() string {
	return `# 任务

## 验收标准

- [ ] a
- [ ] b
- [ ] c
- [ ] d
- [ ] e
- [ ] f

## 交付物

- 甲
- 乙
- 丙
- 丁
`
}

// TestTaskStartDecompositionGateFourBranches 钉住闸门的四条分支。
//
// 逐条列全而不是只测拒绝侧：只测拒绝时，一个「永远拒绝」的实现能让所有用例
// 变绿，而闸门变成了把每个任务都卡死。
func TestTaskStartDecompositionGateFourBranches(t *testing.T) {
	t.Run("有子任务放行", func(t *testing.T) {
		app, root, parent := newDecomposeTask(t, "gateparent")
		// 父任务本身超阈值、没有理由——但有子任务就该放行（父做规划，不做实现）。
		writePRDFor(t, root, parent, overThresholdPRD())
		child := createChildFor(t, app, parent, "gatechild")

		code := app.Run([]string{"task", "start", parent, "--context-key", "ws-gate", "--allow-empty-context"})
		if code != 0 {
			t.Fatalf("有子任务应放行，退出码 %d\n%s", code, app.Stderr)
		}
		if child == "" {
			t.Fatal("子任务未建出来")
		}
	})

	t.Run("有理由放行", func(t *testing.T) {
		app, root, ref := newDecomposeTask(t, "gatereason")
		writePRDFor(t, root, ref, overThresholdPRD())
		if err := app.cmdTask([]string{"set-decompose", ref, "同一处 CLI 分支内能一次做完"}); err != nil {
			t.Fatalf("set-decompose: %v", err)
		}
		if code := app.Run([]string{"task", "start", ref, "--context-key", "ws-r", "--allow-empty-context"}); code != 0 {
			t.Fatalf("有理由应放行，退出码 %d", code)
		}
	})

	t.Run("超阈值拒", func(t *testing.T) {
		app, root, ref := newDecomposeTask(t, "gateover")
		writePRDFor(t, root, ref, overThresholdPRD())

		// 文案断言在 task_decompose_text_test.go：本文件的 app 出自 newGapTestApp，
		// Stderr 被 uiErr() 缓存（cli.go:49），换 writer 也读不到拒绝文案。
		code := app.Run([]string{"task", "start", ref, "--context-key", "ws-o", "--allow-empty-context"})
		if code != 1 {
			t.Fatalf("超阈值应退出码 1（执行结果，不是用法错），实际 %d", code)
		}
	})

	t.Run("未超阈值无理由拒", func(t *testing.T) {
		app, root, ref := newDecomposeTask(t, "gateclean")
		writePRDFor(t, root, ref, "# 任务\n\n## 验收标准\n\n- [ ] 只有一条\n")

		code := app.Run([]string{"task", "start", ref, "--context-key", "ws-c", "--allow-empty-context"})
		if code != 1 {
			t.Fatalf("未超阈值但无理由应拒绝，退出码 %d", code)
		}
	})
}

// TestTaskStartDecompositionGateLeavesNoSideEffects：被拒的 start 不得翻状态、不得留指针。
func TestTaskStartDecompositionGateLeavesNoSideEffects(t *testing.T) {
	app, root, ref := newDecomposeTask(t, "gateside")
	writePRDFor(t, root, ref, overThresholdPRD())

	if code := app.Run([]string{"task", "start", ref, "--context-key", "ws-side", "--allow-empty-context"}); code == 0 {
		t.Fatal("应被拒绝")
	}
	dir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		t.Fatal(err)
	}
	if got := readTaskJSON(t, dir)["status"]; got != specrune.StatusPlanning {
		t.Errorf("被拒后 status = %v, want planning", got)
	}
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("被拒后不该有会话指针，实际 %v", got)
	}
}

// TestTaskStartDecompositionUsageErrorPrecedesGate：缺引用仍是用法错（2），不被闸门抢答。
func TestTaskStartDecompositionUsageErrorPrecedesGate(t *testing.T) {
	app := newHelpApp(t) // Cwd 无 .specrune
	if code := app.Run([]string{"task", "start"}); code != 2 {
		t.Fatalf("缺任务引用应退出码 2（用法错优先于环境错），实际 %d", code)
	}
}

// TestTaskSetDecomposeWritesReason：写入成功，task show 能回声。
func TestTaskSetDecomposeWritesReason(t *testing.T) {
	app, root, ref := newDecomposeTask(t, "setdec")
	const reason = "单文件改动，三条验收都在同一个 CLI 分支内"
	if err := app.cmdTask([]string{"set-decompose", ref, reason}); err != nil {
		t.Fatalf("set-decompose: %v", err)
	}
	dir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		t.Fatal(err)
	}
	if got := readTaskJSON(t, dir)["decompose_reason"]; got != reason {
		t.Fatalf("decompose_reason 未落盘，得到 %v", got)
	}

	// 落盘断言到此为止；`task show` 的回声断言在
	// task_decompose_text_test.go 的 TestSetDecomposeReasonEchoedByShow——
	// 这里的 app 出自 newGapTestApp，ui() 把首个 Stdout 缓存在 uiOut（cli.go:42），
	// 换个 writer 读到的仍是空串。
}

// TestTaskSetDecomposeRejectsEmptyReason：空理由必须 UsageError 且不写盘。
func TestTaskSetDecomposeRejectsEmptyReason(t *testing.T) {
	app, root, ref := newDecomposeTask(t, "emptydec")
	for _, args := range [][]string{
		{"set-decompose", ref},
		{"set-decompose", ref, "   "},
	} {
		err := app.cmdTask(args)
		if err == nil {
			t.Fatalf("%v 应被拒绝", args)
		}
		if _, ok := err.(*UsageError); !ok {
			t.Errorf("%v 应返回 UsageError，得到 %T", args, err)
		}
	}
	dir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := readTaskJSON(t, dir)["decompose_reason"]; ok {
		t.Error("空理由不得写入 decompose_reason")
	}
}

// TestTaskSetDecomposeUsageBeatsEnvironmentError：缺参数在仓库外仍是 2。
func TestTaskSetDecomposeUsageBeatsEnvironmentError(t *testing.T) {
	for _, args := range [][]string{
		{"task", "set-decompose"},
		{"task", "set-decompose", "some-task"},
	} {
		app := newHelpApp(t)
		if code := app.Run(args); code != 2 {
			t.Errorf("%v 应退出码 2，实际 %d", args, code)
		}
	}
}

// TestTaskNextListsOnlyReady：文本与 --json 两种形态。
func TestTaskNextListsOnlyReady(t *testing.T) {
	app, root, parent := newDecomposeTask(t, "nextparent")
	a := createChildFor(t, app, parent, "nexta")
	b := createChildFor(t, app, parent, "nextb")
	_ = root

	// b 依赖 a
	dirB, err := specrune.ResolveTaskDir(b, app.Cwd)
	if err != nil {
		t.Fatal(err)
	}
	data := readTaskJSON(t, dirB)
	data["depends_on"] = []any{a}
	if err := specrune.WriteTaskJSON(dirB+"/task.json", data); err != nil {
		t.Fatal(err)
	}

	// --json：a 可开工，b 等 a
	got := jsonCLI(app, "task", "next", parent, "--json")
	if got.code != 0 {
		t.Fatalf("退出码 %d: %s", got.code, got.stderr)
	}
	var payload struct {
		Parent  string                                `json:"parent"`
		Ready   []struct{ Ref, Title, Status string } `json:"ready"`
		Blocked []struct {
			Ref       string   `json:"ref"`
			WaitingOn []string `json:"waitingOn"`
		} `json:"blocked"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &payload); err != nil {
		t.Fatalf("--json 应输出合法 JSON: %v\n%s", err, got.stdout)
	}
	if payload.Parent != parent {
		t.Errorf("parent = %q, want %q", payload.Parent, parent)
	}
	if len(payload.Ready) != 1 || payload.Ready[0].Ref != a {
		t.Fatalf("只有 a 可开工，得到 %+v", payload.Ready)
	}
	if len(payload.Blocked) != 1 || payload.Blocked[0].Ref != b {
		t.Fatalf("b 应被挡住，得到 %+v", payload.Blocked)
	}
	if len(payload.Blocked[0].WaitingOn) != 1 || payload.Blocked[0].WaitingOn[0] != a {
		t.Errorf("b 应等 a，得到 %+v", payload.Blocked[0].WaitingOn)
	}
	if payload.Warnings == nil {
		t.Error("warnings 必须是数组（无告警时为空数组，不是 null）")
	}

	// 文本形态：同一份图给同样结论
	text := jsonCLI(app, "task", "next", parent)
	if text.code != 0 {
		t.Fatalf("文本形态退出码 %d", text.code)
	}
	if !strings.Contains(text.stdout, "可开工") || !strings.Contains(text.stdout, a) {
		t.Errorf("文本输出应列出可开工子任务:\n%s", text.stdout)
	}
	if !strings.Contains(text.stdout, "等待依赖") {
		t.Errorf("文本输出应列出等待依赖的子任务:\n%s", text.stdout)
	}
}

// TestTaskNextWarnsOnDanglingDependency：脏依赖告警但不 panic，也不卡死循环。
func TestTaskNextWarnsOnDanglingDependency(t *testing.T) {
	app, _, parent := newDecomposeTask(t, "nextdirty")
	child := createChildFor(t, app, parent, "dirtychild")
	dir, err := specrune.ResolveTaskDir(child, app.Cwd)
	if err != nil {
		t.Fatal(err)
	}
	data := readTaskJSON(t, dir)
	data["depends_on"] = []any{"09-01-ghost"}
	if err := specrune.WriteTaskJSON(dir+"/task.json", data); err != nil {
		t.Fatal(err)
	}

	got := jsonCLI(app, "task", "next", parent, "--json")
	if got.code != 0 {
		t.Fatalf("脏依赖不该让 next 失败，退出码 %d: %s", got.code, got.stderr)
	}
	var payload struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Warnings) == 0 || !strings.Contains(strings.Join(payload.Warnings, "\n"), "09-01-ghost") {
		t.Fatalf("悬空依赖必须告警，得到 %v", payload.Warnings)
	}
	if !strings.Contains(got.stdout, `"ready"`) {
		t.Fatalf("载荷形状不变:\n%s", got.stdout)
	}
}

// TestTaskNextWithoutActiveTaskIsUsageError：无参数且无活跃任务 → 2。
func TestTaskNextWithoutActiveTaskIsUsageError(t *testing.T) {
	app, _, _ := newDecomposeTask(t, "nextnone")
	app.Stderr = &strings.Builder{}
	if code := app.Run([]string{"task", "next"}); code != 2 {
		t.Fatalf("无活跃任务时应退出码 2（输入不足以确定一棵树），实际 %d", code)
	}
}

// TestTaskFinishParentGate：未完成子任务拒绝；全部完成放行；--force 越过并留痕。
func TestTaskFinishParentGate(t *testing.T) {
	t.Run("子任务未完成拒绝", func(t *testing.T) {
		app, _, parent := newDecomposeTask(t, "finparent")
		createChildFor(t, app, parent, "finchild")
		startForSession(t, app, parent, "ws-fin")

		// 文案断言在 task_decompose_text_test.go：这里的 app 出自 newGapTestApp，
		// 其 Stderr 被 uiErr() 缓存（cli.go:49），换 writer 也读不到拒绝文案。
		code := app.Run([]string{"task", "finish", "--context-key", "ws-fin"})
		if code != 1 {
			t.Fatalf("父任务有未完成子任务时应拒绝，退出码 %d", code)
		}
	})

	t.Run("全部完成放行", func(t *testing.T) {
		app, root, parent := newDecomposeTask(t, "finall")
		child := createChildFor(t, app, parent, "finallchild")
		startForSession(t, app, parent, "ws-fin2")
		// 子任务置为 completed
		cdir, err := specrune.ResolveTaskDir(child, root)
		if err != nil {
			t.Fatal(err)
		}
		cdata := readTaskJSON(t, cdir)
		cdata["status"] = specrune.StatusCompleted
		if err := specrune.WriteTaskJSON(cdir+"/task.json", cdata); err != nil {
			t.Fatal(err)
		}

		if code := app.Run([]string{"task", "finish", "--context-key", "ws-fin2"}); code != 0 {
			t.Fatalf("子任务全部完成后应放行，退出码 %d", code)
		}
	})

	t.Run("--force 越过并留痕", func(t *testing.T) {
		app, _, parent := newDecomposeTask(t, "finforce")
		child := createChildFor(t, app, parent, "finforcechild")
		startForSession(t, app, parent, "ws-fin3")

		got := jsonCLI(app, "task", "finish", "--context-key", "ws-fin3", "--force", "--json")
		if got.code != 0 {
			t.Fatalf("--force 应放行，退出码 %d: %s", got.code, got.stderr)
		}
		var payload struct {
			Bypassed []string `json:"bypassed"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Bypassed) != 1 || payload.Bypassed[0] != child {
			t.Fatalf("--json 载荷应带 bypassed=[%s]，得到 %v", child, payload.Bypassed)
		}

		// 文本形态同样必须说出来：静默越过等于让「父任务做完了」不可信。
		// 断言在 task_decompose_text_test.go 的 TestFinishParentForceIsVisible——这里
		// 的 app 出自 newGapTestApp，ui() 把首个 Stdout 缓存在 uiOut（cli.go:42）。
		app2, _, parent2 := newDecomposeTask(t, "finforce2")
		createChildFor(t, app2, parent2, "finforcechild2")
		startForSession(t, app2, parent2, "ws-fin4")
		if code := app2.Run([]string{"task", "finish", "--context-key", "ws-fin4", "--force"}); code != 0 {
			t.Fatalf("--force 应放行，退出码 %d", code)
		}
	})

	t.Run("无子任务行为不变", func(t *testing.T) {
		app, _, ref := newDecomposeTask(t, "finplain")
		startForSession(t, app, ref, "ws-fin5")
		if code := app.Run([]string{"task", "finish", "--context-key", "ws-fin5"}); code != 0 {
			t.Fatalf("无子任务的 finish 行为不该变，退出码 %d", code)
		}
	})
}

// TestTaskValidateDependencyClauses：三条条款各报一条，退出码 1（两种形态）。
func TestTaskValidateDependencyClauses(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(t *testing.T, app *App, root, parent string) string // 返回被校验的任务
		wantSub string
	}{
		{
			name: "悬空",
			setup: func(t *testing.T, app *App, root, parent string) string {
				child := createChildFor(t, app, parent, "valdangle")
				writeDependsOn(t, root, child, "09-01-ghost")
				return child
			},
			wantSub: "依赖指向不存在的任务",
		},
		{
			name: "跨父",
			setup: func(t *testing.T, app *App, root, parent string) string {
				other := createChildFor(t, app, "valcrossp2", "crossother")
				child := createChildFor(t, app, parent, "valcross")
				writeDependsOn(t, root, child, other)
				return child
			},
			wantSub: "不是同一父下的兄弟",
		},
		{
			name: "成环",
			setup: func(t *testing.T, app *App, root, parent string) string {
				a := createChildFor(t, app, parent, "valcyca")
				b := createChildFor(t, app, parent, "valcycb")
				writeDependsOn(t, root, a, b)
				writeDependsOn(t, root, b, a)
				return a
			},
			wantSub: "依赖成环",
		},
	}

	for _, tc := range cases {
		for _, asJSON := range []bool{false, true} {
			t.Run(tc.name+jsonSuffix(asJSON), func(t *testing.T) {
				app, root, parent := newDecomposeTask(t, "valparent-"+strings.ToLower(tc.name[:1]))
				// 「跨父」那条要在父任务之外再有一个父：createChildFor 会建它
				target := tc.setup(t, app, root, parent)

				args := []string{"task", "validate", target}
				if asJSON {
					args = append(args, "--json")
				}
				got := jsonCLI(app, args...)
				if got.code != 1 {
					t.Fatalf("有 problem 时退出码应为 1，实际 %d\nstdout=%s\nstderr=%s", got.code, got.stdout, got.stderr)
				}
				if !strings.Contains(got.stdout, tc.wantSub) {
					t.Fatalf("应报 %q，输出:\n%s", tc.wantSub, got.stdout)
				}
			})
		}
	}
}

func jsonSuffix(asJSON bool) string {
	if asJSON {
		return " × --json"
	}
	return " × 文本"
}

// TestTaskCreateDependsOnFlag：`--depends-on` 一次写完依赖（可重复、逗号分隔）。
func TestTaskCreateDependsOnFlag(t *testing.T) {
	app, root, parent := newDecomposeTask(t, "depflagp")
	a := createChildFor(t, app, parent, "depflaga")
	b := createChildFor(t, app, parent, "depflagb")

	if err := app.cmdTask([]string{
		"create", "第三个", "--slug", "depflagc", "--description", "d",
		"--parent", parent, "--depends-on", a, "--depends-on", b, "--no-start",
	}); err != nil {
		t.Fatalf("create --depends-on: %v", err)
	}
	ref := specrune.DatePrefix() + "-depflagc"
	dir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		t.Fatal(err)
	}
	got := toStringSliceCLI(readTaskJSON(t, dir)["depends_on"])
	if strings.Join(got, ",") != a+","+b {
		t.Fatalf("depends_on 应为 [%s %s]，得到 %v", a, b, got)
	}

	// 逗号分隔形态
	if err := app.cmdTask([]string{
		"create", "第四个", "--slug", "depflagd", "--description", "d",
		"--parent", parent, "--depends-on", a + "," + b, "--no-start",
	}); err != nil {
		t.Fatalf("create --depends-on a,b: %v", err)
	}
	dirD, err := specrune.ResolveTaskDir(specrune.DatePrefix()+"-depflagd", root)
	if err != nil {
		t.Fatal(err)
	}
	if got := toStringSliceCLI(readTaskJSON(t, dirD)["depends_on"]); len(got) != 2 {
		t.Fatalf("逗号分隔应拆成两项，得到 %v", got)
	}
}

// TestOldTaskWithoutNewFieldsBehavesAsBefore：老任务目录（无新字段）行为不变。
func TestOldTaskWithoutNewFieldsBehavesAsBefore(t *testing.T) {
	app, root, ref := newDecomposeTask(t, "legacycli")
	dir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		t.Fatal(err)
	}
	// 退回成老形态：删掉两个新字段
	data := readTaskJSON(t, dir)
	delete(data, "depends_on")
	delete(data, "decompose_reason")
	if err := specrune.WriteTaskJSON(dir+"/task.json", data); err != nil {
		t.Fatal(err)
	}

	// list / show 不报错
	if got := jsonCLI(app, "task", "list", "--json"); got.code != 0 {
		t.Fatalf("list 退出码 %d", got.code)
	}
	if got := jsonCLI(app, "task", "show", ref, "--json"); got.code != 0 {
		t.Fatalf("show 退出码 %d", got.code)
	}
	// 低复杂度任务（1 条验收）仍要理由——这条是**新**规则，不是「行为不变」的范畴；
	// 写一条理由后 start 才通，与老仓库迁移路径一致。
	jsonDecompose(t, app, ref)
	if got := jsonCLI(app, "task", "start", ref, "--context-key", "ws-legacy", "--allow-empty-context"); got.code != 0 {
		t.Fatalf("写理由后 start 应放行，退出码 %d: %s", got.code, got.stderr)
	}
}

// createChildFor 建一个子任务（挂到 parent），返回其完整目录名。
//
// parentRef 若是尚不存在的任务名，`create --parent` 会报错——所以调用方必须先
// 有那个父任务。返回空串表示失败（已 t.Fatal）。
func createChildFor(t *testing.T, app *App, parentRef, slug string) string {
	t.Helper()
	// 父任务可能还没建（跨父用例里第二个父）：先建出它
	if _, err := specrune.ResolveTaskDir(parentRef, app.Cwd); err != nil {
		if cerr := app.cmdTask([]string{"create", parentRef, "--slug", parentRef, "--description", "d", "--no-start"}); cerr != nil {
			t.Fatalf("建父任务 %s: %v", parentRef, cerr)
		}
	}
	if err := app.cmdTask([]string{"create", "子任务", "--slug", slug, "--description", "d", "--parent", parentRef, "--no-start"}); err != nil {
		t.Fatalf("create child %s: %v", slug, err)
	}
	return specrune.DatePrefix() + "-" + slug
}

// writeDependsOn 直接把依赖表写进子任务的 task.json。
//
// 走 set-decompose 之类的命令没有写依赖的通路（create 是唯一入口，且只接受
// 已存在的同父兄弟），构造脏数据的用例只能手写盘面。
func writeDependsOn(t *testing.T, root, ref string, deps ...string) {
	t.Helper()
	dir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		t.Fatal(err)
	}
	data := readTaskJSON(t, dir)
	any := make([]any, 0, len(deps))
	for _, d := range deps {
		any = append(any, d)
	}
	data["depends_on"] = any
	if err := specrune.WriteTaskJSON(dir+"/task.json", data); err != nil {
		t.Fatal(err)
	}
}

// toStringSliceCLI 把 task.json 里的列表字段读成字符串切片。
func toStringSliceCLI(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
