package cli

// 10-28-task-cmd-output-slim 的回归：create / start / finish / archive 默认只打
// 结果行，完整提示走 --verbose；add-context 支持一次写入多个文件。
//
// 断言点选「行数」而不是「某个词」：PRD 记的成本来自由逐轮上下文缓存放大的
// 固定行数，措辞变了而行数没降等于没做。--verbose 则必须逐字恢复旧提示，
// 证明省略的是排版而不是信息。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// slimLines 返回非空行。空行同样占注入预算，但本组用例的默认输出本就不该
// 出现空行；先滤空行是为了让「≤2 行」不被末尾换行切成三行。
func slimLines(s string) []string {
	var out []string
	for line := range strings.SplitSeq(strings.TrimRight(s, "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// TestTaskCommandDefaultOutputIsCompact 锁 PRD R1 的默认行数预算。
//
// 四条命令逐条列全（同族形态只测一条时，漏改的那条必然绿）。revived 的 start
// 单独一条：它要多打一句 --note 提示，是最可能偷偷回到多行的分支。
func TestTaskCommandDefaultOutputIsCompact(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")

	t.Run("create", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		out.Reset()
		if err := app.cmdTask([]string{"create", "紧凑", "--slug", "slim-create", "--description", "d", "--no-start"}); err != nil {
			t.Fatalf("create: %v", err)
		}
		assertCompactOutput(t, "create", out.String())
	})

	t.Run("create-activates-in-one-line", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		out.Reset()
		if err := app.cmdTask([]string{"create", "激活", "--slug", "slim-activate", "--description", "d", "--context-key", "slim-ck"}); err != nil {
			t.Fatalf("create: %v", err)
		}
		lines := slimLines(out.String())
		if len(lines) != 1 || !strings.Contains(lines[0], "已激活为本会话任务") {
			t.Fatalf("激活提示应与结果同一行，实际 %d 行:\n%s", len(lines), out.String())
		}
	})

	t.Run("start", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		ref := jsonTask(t, app, "slim-start")
		out.Reset()
		if err := app.cmdTask([]string{"start", ref, "--context-key", "slim-ck", "--allow-empty-context"}); err != nil {
			t.Fatalf("start: %v", err)
		}
		got := out.String()
		assertCompactOutput(t, "start", got)
		// 压缩只许省排版：来源、状态翻转、分支仍须在同一行里说清楚。
		// 只断言行数会让「把这些细节整个删掉」保持全绿。
		for _, want := range []string{"来源: session:slim-ck", "状态: planning → in_progress", "已记录分支 "} {
			if !strings.Contains(got, want) {
				t.Fatalf("start 紧凑行缺 %q:\n%s", want, got)
			}
		}
	})

	t.Run("start-revived", func(t *testing.T) {
		app, _, _, out := newStatusTestTask(t, "slim-revive")
		startForSession(t, app, "slim-revive", "slim-ck")
		if err := app.cmdTask([]string{"set-status", "slim-revive", "canceled", "--note", "方案作废"}); err != nil {
			t.Fatalf("set-status canceled: %v", err)
		}
		out.Reset()
		if err := app.cmdTask([]string{"start", "slim-revive", "--context-key", "slim-ck", "--allow-empty-context"}); err != nil {
			t.Fatalf("start 捡回: %v", err)
		}
		got := out.String()
		assertCompactOutput(t, "start-revived", got)
		// 压缩只许省排版：--note 指引与真实来源状态都必须在（req:task-workflow#task-start-revives-canceled R3）。
		if !strings.Contains(got, "--note") || !strings.Contains(got, "canceled → in_progress") {
			t.Fatalf("捡回提示在紧凑模式下丢失:\n%s", got)
		}
	})

	t.Run("finish", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		ref := jsonTask(t, app, "slim-finish")
		startForSession(t, app, ref, "slim-ck")
		out.Reset()
		if err := app.cmdTask([]string{"finish", "--context-key", "slim-ck"}); err != nil {
			t.Fatalf("finish: %v", err)
		}
		assertCompactOutput(t, "finish", out.String())
	})

	t.Run("archive", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		ref := jsonTask(t, app, "slim-archive")
		out.Reset()
		if err := app.cmdTask([]string{"archive", ref, "--no-commit"}); err != nil {
			t.Fatalf("archive: %v", err)
		}
		got := out.String()
		assertCompactOutput(t, "archive", got)
		// 显式 --no-commit 时不得声称自动提交过。
		if strings.Contains(got, "自动提交") {
			t.Fatalf("--no-commit 的归档行不该提自动提交:\n%s", got)
		}
	})

	t.Run("archive-reports-commit", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		ref := jsonTask(t, app, "slim-archive-commit")
		out.Reset()
		if err := app.cmdTask([]string{"archive", ref}); err != nil {
			t.Fatalf("archive: %v", err)
		}
		got := out.String()
		assertCompactOutput(t, "archive-reports-commit", got)
		// 压成一行后「提交了没有」仍是必须交代的事实（req:cli-contract#ipc-payload-contract）。
		if !strings.Contains(got, "自动提交") {
			t.Fatalf("归档行未如实报告自动提交状态:\n%s", got)
		}
	})
}

func assertCompactOutput(t *testing.T, name, got string) {
	t.Helper()
	if lines := slimLines(got); len(lines) > 2 {
		t.Fatalf("%s 默认输出应 ≤2 行，实际 %d 行:\n%s", name, len(lines), got)
	}
}

// TestTaskCommandVerboseKeepsHints 锁 PRD R1 的另一半：--verbose 必须恢复旧提示。
//
// 每条命令断言它独有的那段文本，而不是「输出变长了」——长度不是信息，
// 提示内容才是。缺了这条，把 --verbose 分支整个删掉也能让上一条保持全绿。
func TestTaskCommandVerboseKeepsHints(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")

	t.Run("create", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		out.Reset()
		if err := app.cmdTask([]string{"create", "详细", "--slug", "slim-v-create", "--description", "d", "--no-start", "--verbose"}); err != nil {
			t.Fatalf("create --verbose: %v", err)
		}
		got := out.String()
		if !strings.Contains(got, "下一步:") || !strings.Contains(got, "用需求与验收标准填充 prd.md") {
			t.Fatalf("create --verbose 缺旧提示:\n%s", got)
		}
	})

	t.Run("start", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		ref := jsonTask(t, app, "slim-v-start")
		out.Reset()
		if err := app.cmdTask([]string{"start", ref, "--context-key", "slim-ck", "--allow-empty-context", "--verbose"}); err != nil {
			t.Fatalf("start --verbose: %v", err)
		}
		got := out.String()
		if !strings.Contains(got, "逐轮钩子现在会从该任务的 jsonl 清单注入上下文。") {
			t.Fatalf("start --verbose 缺结束提示:\n%s", got)
		}
	})

	t.Run("finish", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		ref := jsonTask(t, app, "slim-v-finish")
		startForSession(t, app, ref, "slim-ck")
		out.Reset()
		if err := app.cmdTask([]string{"finish", "--context-key", "slim-ck", "--verbose"}); err != nil {
			t.Fatalf("finish --verbose: %v", err)
		}
		got := out.String()
		if !strings.Contains(got, "绑定保留，收尾用 specrune task archive") {
			t.Fatalf("finish --verbose 缺绑定保留提示:\n%s", got)
		}
	})

	t.Run("archive", func(t *testing.T) {
		app, _, out := newGapTestApp(t)
		ref := jsonTask(t, app, "slim-v-archive")
		out.Reset()
		if err := app.cmdTask([]string{"archive", ref, "--no-commit", "--verbose"}); err != nil {
			t.Fatalf("archive --verbose: %v", err)
		}
		got := out.String()
		// 旧形态第二行是归档后的仓库相对路径；默认模式已把它折掉。
		if lines := slimLines(got); len(lines) < 2 || !strings.Contains(got, "archive/") {
			t.Fatalf("archive --verbose 缺归档路径行:\n%s", got)
		}
	})
}

// TestTaskCommandJSONFieldsUnchanged 锁 PRD R3：`--json` 的字段集合逐命令不变。
//
// 解析成 map 比对键集合（而不是解码进生产结构体）：后者对新增字段是宽容的，
// 新增一个键不会让解码失败——那正是要抓的回归。
func TestTaskCommandJSONFieldsUnchanged(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, _ := jsonProject(t)

	create := jsonCLI(app, "task", "create", "契约", "--slug", "slim-json", "--description", "d", "--no-start", "--json")
	assertJSONKeys(t, "create", create.stdout, []string{"activated", "createdJl", "dirName", "taskDir", "taskRef", "warnings"})
	var created struct {
		DirName string `json:"dirName"`
	}
	if err := json.Unmarshal([]byte(create.stdout), &created); err != nil {
		t.Fatalf("解析 create --json: %v", err)
	}
	ref := created.DirName
	jsonDecompose(t, app, ref)

	start := jsonCLI(app, "task", "start", ref, "--context-key", "slim-ck", "--allow-empty-context", "--json")
	assertJSONKeys(t, "start", start.stdout, []string{"branch", "degraded", "revived", "statusFlip", "taskRef", "warnings"})

	finish := jsonCLI(app, "task", "finish", "--context-key", "slim-ck", "--json")
	assertJSONKeys(t, "finish", finish.stdout, []string{"bypassed", "completed", "previousRef", "warnings"})

	archive := jsonCLI(app, "task", "archive", ref, "--no-commit", "--skip-branch-validation", "--json")
	if archive.code != 0 {
		t.Fatalf("archive --json 退出码 %d\nstdout=%s\nstderr=%s", archive.code, archive.stdout, archive.stderr)
	}
	assertJSONKeys(t, "archive", archive.stdout, []string{"archivedRef", "committed", "dirName", "month", "warnings"})
}

func assertJSONKeys(t *testing.T, name, raw string, want []string) {
	t.Helper()
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("%s --json 输出不是单个对象: %v\n%s", name, err, raw)
	}
	keys := make([]string, 0, len(got))
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want = append([]string(nil), want...)
	sort.Strings(want)
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("%s --json 字段集合变化:\n got %v\nwant %v", name, keys, want)
	}
}

// TestTaskAddContextBatch 锁 PRD R2：一次调用追加多条、顺序与原因都对。
//
// 顺序断言用整份 jsonl 的最终形态（而不是只看新增的两条）：批量写要先读后写，
// 中间任何一次覆盖都会让前面已存在的条目消失，只看新增条目看不出来。
func TestTaskAddContextBatch(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "batch")

	// 逐条配对原因：--reason 数量 == --file 数量。
	res := jsonCLI(app, "task", "add-context", "batch", "implement",
		"--file", "docs/a.md", "--file", "docs/b.md", "--reason", "原因A", "--reason", "原因B")
	if res.code != 0 {
		t.Fatalf("批量 add-context 退出码 %d\nstdout=%s\nstderr=%s", res.code, res.stdout, res.stderr)
	}
	if lines := slimLines(res.stdout); len(lines) != 1 || !strings.Contains(lines[0], "已加入 implement: 2 条") {
		t.Fatalf("批量 add-context 应只打一行汇总:\n%s", res.stdout)
	}
	assertEntries(t, dir, specrune.FileImplementJL, []specrune.ContextEntryRow{
		{File: "docs/a.md", Reason: "原因A"},
		{File: "docs/b.md", Reason: "原因B"},
	})

	// 只给一条原因：用于全部文件。
	res = jsonCLI(app, "task", "add-context", "batch", "implement",
		"--file", "docs/c.md", "--file", "docs/d.md", "--reason", "同因")
	if res.code != 0 {
		t.Fatalf("单原因批量: 退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	assertEntries(t, dir, specrune.FileImplementJL, []specrune.ContextEntryRow{
		{File: "docs/a.md", Reason: "原因A"},
		{File: "docs/b.md", Reason: "原因B"},
		{File: "docs/c.md", Reason: "同因"},
		{File: "docs/d.md", Reason: "同因"},
	})

	// 部分已存在：按顺序跳过重复项，只追加新的。
	res = jsonCLI(app, "task", "add-context", "batch", "implement",
		"--file", "docs/a.md", "--file", "docs/e.md", "--reason", "原因X", "--reason", "原因E")
	if res.code != 0 {
		t.Fatalf("含重复条目的批量: 退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	if got := res.stdout; !strings.Contains(got, "已加入 implement: 1 条") || !strings.Contains(got, "已存在跳过 1 条") {
		t.Fatalf("重复条目的汇总不正确:\n%s", got)
	}
	assertEntries(t, dir, specrune.FileImplementJL, []specrune.ContextEntryRow{
		{File: "docs/a.md", Reason: "原因A"},
		{File: "docs/b.md", Reason: "原因B"},
		{File: "docs/c.md", Reason: "同因"},
		{File: "docs/d.md", Reason: "同因"},
		{File: "docs/e.md", Reason: "原因E"},
	})

	// check 清单与 implement 各自独立。
	res = jsonCLI(app, "task", "add-context", "batch", "check", "--file", "spec/one.md", "--file", "spec/two.md")
	if res.code != 0 {
		t.Fatalf("check 批量: 退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	assertEntries(t, dir, specrune.FileCheckJL, []specrune.ContextEntryRow{
		{File: "spec/one.md", Reason: "-"}, // AppendContextEntry 对空原因写 "-"
		{File: "spec/two.md", Reason: "-"},
	})
}

// TestTaskAddContextBatchJSON 锁批量形态的 --json 载荷：entries 按入参顺序，
// 顶层计数与逐条状态一致。
func TestTaskAddContextBatchJSON(t *testing.T) {
	app, _, _, _ := newStatusTestTask(t, "batch-json")

	res := jsonCLI(app, "task", "add-context", "batch-json", "implement",
		"--file", "docs/one.md", "--file", "docs/two.md", "--reason", "r1", "--reason", "r2", "--json")
	if res.code != 0 {
		t.Fatalf("批量 --json 退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	var payload struct {
		Added   int `json:"added"`
		Already int `json:"already"`
		Entries []struct {
			Added   bool   `json:"added"`
			Already bool   `json:"already"`
			File    string `json:"file"`
			Reason  string `json:"reason"`
			Count   int    `json:"count"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &payload); err != nil {
		t.Fatalf("批量 --json 解析失败: %v\n%s", err, res.stdout)
	}
	if payload.Added != 2 || payload.Already != 0 || len(payload.Entries) != 2 {
		t.Fatalf("批量 --json 计数不正确: %+v", payload)
	}
	if payload.Entries[0].File != "docs/one.md" || payload.Entries[0].Reason != "r1" ||
		payload.Entries[1].File != "docs/two.md" || payload.Entries[1].Reason != "r2" {
		t.Fatalf("批量 --json 条目顺序或原因不正确: %+v", payload.Entries)
	}
}

// TestTaskAddContextBatchRejectsBadShapes 锁四种用法错：数量对不上的原因、
// 两种形态混用、裸 --file、空 --file 路径。它们都必须走 UsageError（退出码 2），
// 而不是静默丢条目或部分写入——空路径若在第二条，第一条已经落盘，
// 退出码还会是 1（I/O 错），两种契约一起破。
func TestTaskAddContextBatchRejectsBadShapes(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "batch-bad")

	cases := map[string][]string{
		"原因数量不匹配":         {"batch-bad", "implement", "--file", "a.md", "--file", "b.md", "--reason", "r1", "--reason", "r2", "--reason", "r3"},
		"位置参数与 --file 混用": {"batch-bad", "implement", "a.md", "--file", "b.md"},
		"裸 --file":        {"batch-bad", "implement", "--file"},
		"裸 --reason":      {"batch-bad", "implement", "--file", "a.md", "--reason"},
		"空 --file 路径":     {"batch-bad", "implement", "--file", "ok.md", "--file", ""},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			res := jsonCLI(app, append([]string{"task", "add-context"}, args...)...)
			if res.code != 2 {
				t.Fatalf("退出码 = %d, want 2\nstdout=%s\nstderr=%s", res.code, res.stdout, res.stderr)
			}
			// 用法错必须发生在任何写入之前：连合法的那条（ok.md）也不许进清单。
			assertEntries(t, dir, specrune.FileImplementJL, nil)
		})
	}
}

// TestTaskAddContextSingleFormUnchanged 锁向后兼容：位置参数单文件形态与
// 它的 --json 字段集合都不变。
func TestTaskAddContextSingleFormUnchanged(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "single")

	res := jsonCLI(app, "task", "add-context", "single", "implement", "docs/old.md", "旧形态")
	if res.code != 0 {
		t.Fatalf("单文件位置参数退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	if got := res.stdout; !strings.Contains(got, "已加入 implement") || !strings.Contains(got, "docs/old.md") {
		t.Fatalf("单文件形态输出变化:\n%s", got)
	}
	assertEntries(t, dir, specrune.FileImplementJL, []specrune.ContextEntryRow{{File: "docs/old.md", Reason: "旧形态"}})

	// 重复添加保持既有的「已存在，跳过」路径。
	res = jsonCLI(app, "task", "add-context", "single", "implement", "docs/old.md", "旧形态")
	if res.code != 0 || !strings.Contains(res.stdout, "已存在，跳过") {
		t.Fatalf("重复添加应保持原提示: code=%d\n%s", res.code, res.stdout)
	}

	// --json 字段集合同样是既有契约。
	res = jsonCLI(app, "task", "add-context", "single", "check", "spec/only.md", "契约", "--json")
	if res.code != 0 {
		t.Fatalf("单文件 --json 退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	assertJSONKeys(t, "add-context", res.stdout, []string{"added", "already", "count", "file", "reason"})
}

// TestTaskListContextReportsSkippedRows：清单里的坏行要列出来。此前 list-context 只数
// 合法条目，手改写错一行没有任何命令会说出来（req:backend/disk-format#artifacts-and-manifest）。
func TestTaskListContextReportsSkippedRows(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "skipped-rows")
	content := strings.Join([]string{
		`{"file": "docs/old.md", "reason": "合法条目"}`,
		`{"file": "docs/broken.md" ,,}`,
		`{"reason": "没有 file/path"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, specrune.FileImplementJL), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Base(dir)

	res := jsonCLI(app, "task", "list-context", ref, "--json")
	if res.code != 0 {
		t.Fatalf("list-context --json 退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	var out struct {
		Implement struct {
			Entries []map[string]string `json:"entries"`
			Count   int                 `json:"count"`
			Skipped []struct {
				Line   int    `json:"line"`
				Reason string `json:"reason"`
			} `json:"skipped"`
		} `json:"implement.jsonl"`
		Check struct {
			Skipped []struct {
				Line int `json:"line"`
			} `json:"skipped"`
		} `json:"check.jsonl"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil {
		t.Fatalf("list-context --json 输出不是合法 JSON: %v\n%s", err, res.stdout)
	}
	if out.Implement.Count != 1 || len(out.Implement.Entries) != 1 {
		t.Errorf("count / entries 应只数合法条目，实际 count=%d entries=%v", out.Implement.Count, out.Implement.Entries)
	}
	if len(out.Implement.Skipped) != 2 {
		t.Fatalf("skipped 应列出 2 条坏行，实际 %+v", out.Implement.Skipped)
	}
	for i, want := range []int{2, 3} {
		if got := out.Implement.Skipped[i]; got.Line != want || got.Reason == "" {
			t.Errorf("skipped[%d] = {line:%d, reason:%q}, want line %d 且带原因", i, got.Line, got.Reason, want)
		}
	}
	// 没有清单时 skipped 也得在：键恒在，下游才不必先判断键在不在。
	if out.Check.Skipped == nil {
		t.Errorf("check.jsonl 不存在时 skipped 应为空数组而非缺失/null：\n%s", res.stdout)
	}

	res = jsonCLI(app, "task", "list-context", ref)
	if res.code != 0 {
		t.Fatalf("list-context 退出码 %d\nstderr=%s", res.code, res.stderr)
	}
	for _, want := range []string{"implement.jsonl (1 条)", "docs/old.md", "第 2 行未生效", "第 3 行未生效", "不是合法的 JSON 对象", "没有 file/path 键"} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("text 模式输出应含 %q：\n%s", want, res.stdout)
		}
	}
}

func assertEntries(t *testing.T, dir, name string, want []specrune.ContextEntryRow) {
	t.Helper()
	rows, err := specrune.ReadContextFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("读 %s: %v", name, err)
	}
	got := specrune.RealEntries(rows)
	if len(got) != len(want) {
		t.Fatalf("%s 条目数 = %d, want %d\n%+v", name, len(got), len(want), got)
	}
	for i := range want {
		if got[i].File != want[i].File || got[i].Reason != want[i].Reason {
			t.Errorf("%s[%d] = {%q, %q}, want {%q, %q}", name, i, got[i].File, got[i].Reason, want[i].File, want[i].Reason)
		}
	}
}
