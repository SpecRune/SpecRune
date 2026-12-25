package cli

// 10-28-cli-brief-modes 的回归：四个检索/列表命令的 brief 默认、逃逸开关与
// 4KB 输出预算（PRD R1–R5）。
//
// 断言点选**实际字节/行数**而不是「某个词存在」：这组改动的成本单位是输出体积，
// 措辞变了而体积没降等于没做；`--full` / `--verbose` / `--all` / `--json`
// 则必须逐项证明自己恢复了旧行为或完全没变。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"specrune/internal/specrune"
)

// piFixtureDir 按 Pi 的项目目录规则（去首分隔符，/ \ : 换 -，外层 --…--）算落点。
func piFixtureDir(home, cwd string) string {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		abs = filepath.Clean(cwd)
	}
	safe := strings.TrimPrefix(abs, "/")
	safe = strings.TrimPrefix(safe, `\`)
	safe = strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(safe)
	return filepath.Join(home, ".pi", "agent", "sessions", "--"+safe+"--")
}

func piFixtureTime(minute int) string {
	return fmt.Sprintf("2026-04-15T10:%02d:00.000Z", minute)
}

// piMessageLine 拼一条 Pi 对话条目（user 文本 / assistant 文本块）。
func piMessageLine(kind, id, parent, role, text, ts string) string {
	content := jsonString(text)
	if role == "assistant" {
		content = `[{"type":"text","text":` + jsonString(text) + `}]`
	}
	return `{"type":"message","id":` + jsonString(id) + `,"parentId":` + parent + `,"timestamp":` + jsonString(ts) +
		`,"message":{"role":` + jsonString(role) + `,"content":` + content + `}}`
}

// seedPiSessions 在同一项目目录下造 n 个 Pi 会话，每个会话有多轮
// 含关键词的对话（保证 brief 的「每会话一条摘录」与 full 的「全部摘录」有差别）。
func seedPiSessions(t *testing.T, home, cwd string, n int) []string {
	t.Helper()
	dir := piFixtureDir(home, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, n)
	for i := range n {
		id := fmt.Sprintf("sess%04d-1234-5678-9abc-def012345678", i)
		start := piFixtureTime(i)
		lines := []string{
			`{"type":"session","version":3,"id":` + jsonString(id) + `,"timestamp":"2026-04-15T10:00:00.000Z","cwd":` + jsonString(cwd) + `}`,
			piMessageLine("message", "u1", "null", "user", "I want to debug a memory leak number "+fmt.Sprint(i), start),
			piMessageLine("message", "a1", `"u1"`, "assistant", "Memory leaks usually come from unbounded caches. "+strings.Repeat("detail ", 40), piFixtureTime(i+1)),
			piMessageLine("message", "u2", `"a1"`, "user", "another memory question about the heap dump", piFixtureTime(i+2)),
		}
		if err := os.WriteFile(filepath.Join(dir, "2026-04-15_"+id+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}
func TestMemSearchBriefDefaultAndFull(t *testing.T) {
	home := isolateMemHome(t)
	cwd := t.TempDir()
	ids := seedPiSessions(t, home, cwd, 4)

	brief := runMemCLI(t, cwd, "search", "memory", "--cwd", cwd)
	if brief.Code != 0 {
		t.Fatalf("brief 退出码 = %d, stderr=%s", brief.Code, brief.Stderr)
	}
	if !strings.Contains(brief.Stdout, "brief") {
		t.Fatalf("brief 输出应标明模式:\n%s", brief.Stdout)
	}
	if got := strings.Count(brief.Stdout, "score="); got != memBriefMatchLimit {
		t.Fatalf("brief 只应展示 %d 个会话，实际 %d:\n%s", memBriefMatchLimit, got, brief.Stdout)
	}
	if got := strings.Count(brief.Stdout, "    ["); got != memBriefMatchLimit {
		t.Fatalf("brief 每个会话至多一条摘录，期望 %d 条，实际 %d:\n%s", memBriefMatchLimit, got, brief.Stdout)
	}
	// 摘录按 rune 截到 200 字（含省略号），长中文/长英文都不能超。
	excerptLines := 0
	for line := range strings.SplitSeq(brief.Stdout, "\n") {
		if !strings.HasPrefix(line, "    [") {
			continue
		}
		excerptLines++
		_, after, ok := strings.Cut(line, "] ")
		if !ok {
			t.Fatalf("摘录行缺角色锚点: %q", line)
		}
		snippet := after
		if !utf8.ValidString(snippet) {
			t.Fatalf("摘录被截成非法 UTF-8: %q", snippet)
		}
		if n := utf8.RuneCountInString(snippet); n > memBriefExcerptChars {
			t.Fatalf("摘录 %d 字，超过上限 %d: %q", n, memBriefExcerptChars, snippet)
		}
	}
	if excerptLines != memBriefMatchLimit {
		t.Fatalf("brief 摘录行 = %d，期望 %d", excerptLines, memBriefMatchLimit)
	}
	if !strings.Contains(brief.Stdout, "--full") {
		t.Fatalf("brief 尾部应指路 --full:\n%s", brief.Stdout)
	}

	full := runMemCLI(t, cwd, "search", "memory", "--cwd", cwd, "--full")
	if full.Code != 0 {
		t.Fatalf("--full 退出码 = %d, stderr=%s", full.Code, full.Stderr)
	}
	if got := strings.Count(full.Stdout, "score="); got != len(ids) {
		t.Fatalf("--full 应展示全部 %d 个会话，实际 %d:\n%s", len(ids), got, full.Stdout)
	}
	if got, want := strings.Count(full.Stdout, "    ["), strings.Count(brief.Stdout, "    ["); got <= want {
		t.Fatalf("--full 应恢复全部摘录（brief %d 条，full %d 条）:\n%s", want, got, full.Stdout)
	}
	if strings.Contains(full.Stdout, "  brief") {
		t.Fatalf("--full 不应再标 brief:\n%s", full.Stdout)
	}

	// --json 与 --full 的机器载荷必须一致：--full 只影响文本展示。
	jsonBrief := runMemCLI(t, cwd, "search", "memory", "--cwd", cwd, "--json")
	jsonFull := runMemCLI(t, cwd, "search", "memory", "--cwd", cwd, "--full", "--json")
	if jsonBrief.Stdout != jsonFull.Stdout {
		t.Fatalf("--json 载荷被 --full 改变:\n brief=%s\n full=%s", jsonBrief.Stdout, jsonFull.Stdout)
	}
	var parsed []map[string]any
	if err := json.Unmarshal([]byte(jsonBrief.Stdout), &parsed); err != nil {
		t.Fatalf("--json 不可解析: %v", err)
	}
	if len(parsed) != len(ids) {
		t.Fatalf("--json 应保留全部 %d 条命中，实际 %d", len(ids), len(parsed))
	}
}

// TestMemSearchBriefClipsLongExcerpt 端到端钉住「brief 真的裁剪摘录」：
// 只测 clipRunes 单元不够——把 renderMemMatch 里的调用删掉，短摘录夹具仍然全绿。
func TestMemSearchBriefClipsLongExcerpt(t *testing.T) {
	home := isolateMemHome(t)
	cwd := t.TempDir()
	dir := piFixtureDir(home, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	id := "sesslong-1234-5678-9abc-def012345678"
	long := strings.Repeat("内存泄漏", 100) // 400 runes
	lines := []string{
		`{"type":"session","version":3,"id":` + jsonString(id) + `,"timestamp":"2026-04-15T10:00:00.000Z","cwd":` + jsonString(cwd) + `}`,
		piMessageLine("message", "u1", "null", "user", long, "2026-04-15T10:00:00.000Z"),
		piMessageLine("message", "a1", `"u1"`, "assistant", long, "2026-04-15T10:00:01.000Z"),
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-04-15_"+id+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	brief := runMemCLI(t, cwd, "search", "内存泄漏", "--cwd", cwd)
	if brief.Code != 0 {
		t.Fatalf("brief 退出码 = %d, stderr=%s", brief.Code, brief.Stderr)
	}
	var snippet string
	for line := range strings.SplitSeq(brief.Stdout, "\n") {
		if strings.HasPrefix(line, "    [") {
			_, after, ok := strings.Cut(line, "] ")
			if ok {
				snippet = after
				break
			}
		}
	}
	if snippet == "" {
		t.Fatalf("brief 没有摘录行:\n%s", brief.Stdout)
	}
	if n := utf8.RuneCountInString(snippet); n != memBriefExcerptChars {
		t.Fatalf("长摘录应裁到 %d 字（含省略号），实际 %d: %q", memBriefExcerptChars, n, snippet)
	}
	if !strings.HasSuffix(snippet, "…") {
		t.Fatalf("长摘录应带省略号: %q", snippet)
	}
	if !utf8.ValidString(snippet) {
		t.Fatalf("中文摘录被截成非法 UTF-8: %q", snippet)
	}
}

// TestClipRunesReservesEllipsis 锁「200 字上限包含省略号」：多截一个字符看起来
// 只差 1，但它让 R1 的字数契约从「≤200」变成「≤201」，回归测试也就抓不住。
func TestClipRunesReservesEllipsis(t *testing.T) {
	got := clipRunes("一二三四五六", 5)
	if got != "一二三四…" {
		t.Fatalf("clipRunes = %q, want %q", got, "一二三四…")
	}
	if n := utf8.RuneCountInString(got); n != 5 {
		t.Fatalf("clipRunes 长度 = %d, want 5", n)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("clipRunes 产出非法 UTF-8: %q", got)
	}
	if got := clipRunes("short", 5); got != "short" {
		t.Fatalf("未超限时不应改写: %q", got)
	}
}

func TestTaskListBriefDefaultAllAndArchive(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, _, out := newGapTestApp(t)

	const total = taskListRowLimit + 3
	for i := range total {
		slug := fmt.Sprintf("blk%02d", i)
		if err := app.cmdTask([]string{"create", "批量任务", "--slug", slug, "--description", "d", "--no-start"}); err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
	}
	out.Reset()
	if err := app.cmdTask([]string{"list"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	got := out.String()

	// 用 --json 取真实总数：init 自己可能已建一个 bootstrap 任务，
	// 写死 23 会让这条断言随夹具漂移。
	var listed struct {
		Tasks   []map[string]any `json:"tasks"`
		Archive []map[string]any `json:"archive"`
	}
	if err := json.Unmarshal([]byte(jsonCLI(app, "task", "list", "--json").stdout), &listed); err != nil {
		t.Fatalf("task list --json: %v", err)
	}
	totalActive := len(listed.Tasks)
	if totalActive <= taskListRowLimit {
		t.Fatalf("夹具应造出超过 %d 个活跃任务，实际 %d", taskListRowLimit, totalActive)
	}
	if !strings.Contains(got, fmt.Sprintf("活跃任务 (%d):", totalActive)) {
		t.Fatalf("表头应报总数 %d:\n%s", totalActive, got)
	}
	if n := countTaskListRows(got); n != taskListRowLimit {
		t.Fatalf("默认只应展开 %d 行，实际 %d:\n%s", taskListRowLimit, n, got)
	}
	if !strings.Contains(got, fmt.Sprintf("…还有 %d 条", totalActive-taskListRowLimit)) {
		t.Fatalf("超限应显示剩余计数:\n%s", got)
	}
	// 默认视图把每个任务的空上下文告警收成一行计数；逐条重复会把 brief 的
	// 缩减吃掉近一半（PRD AC 的 40% 主要靠这一步）。
	if n := strings.Count(got, "     注意: 上下文清单为空"); n != 0 {
		t.Fatalf("默认视图不应逐条重复空上下文告警（实际 %d 行）:\n%s", n, got)
	}
	if n := strings.Count(got, "个任务的上下文清单为空"); n != 1 {
		t.Fatalf("默认视图应把空上下文告警收成一行计数，实际 %d 行:\n%s", n, got)
	}

	if err := app.cmdTask([]string{"archive", "blk00", "--skip-branch-validation", "--no-commit"}); err != nil {
		t.Fatalf("archive: %v", err)
	}
	var after struct {
		Archive []map[string]any `json:"archive"`
	}
	if err := json.Unmarshal([]byte(jsonCLI(app, "task", "list", "--json").stdout), &after); err != nil {
		t.Fatalf("task list --json: %v", err)
	}
	archivedCount := len(after.Archive)
	out.Reset()
	if err := app.cmdTask([]string{"list"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	got = out.String()
	if archivedCount > 0 && !strings.Contains(got, fmt.Sprintf("已归档 %d 条（--all 查看）", archivedCount)) {
		t.Fatalf("默认列表应给出归档出口:\n%s", got)
	}
	if strings.Contains(got, fmt.Sprintf("已归档 (%d):", archivedCount)) {
		t.Fatalf("默认列表不应展开归档段:\n%s", got)
	}

	out.Reset()
	if err := app.cmdTask([]string{"list", "--all"}); err != nil {
		t.Fatalf("list --all: %v", err)
	}
	got = out.String()
	if strings.Contains(got, "…还有") {
		t.Fatalf("--all 不应再截断:\n%s", got)
	}
	for i := range total {
		if !strings.Contains(got, fmt.Sprintf("blk%02d", i)) {
			t.Fatalf("--all 漏掉 blk%02d:\n%s", i, got)
		}
	}
	if archivedCount > 0 && !strings.Contains(got, fmt.Sprintf("已归档 (%d):", archivedCount)) {
		t.Fatalf("--all 应展开归档段:\n%s", got)
	}
	if n := strings.Count(got, "     注意: 上下文清单为空"); n == 0 {
		t.Fatalf("--all 应逐条标注空上下文:\n%s", got)
	}
	if strings.Contains(got, "个任务的上下文清单为空") {
		t.Fatalf("--all 不应再打汇总告警:\n%s", got)
	}

	// --json 载荷不受 --all 影响（一直同时携带 tasks 与 archive）。
	jsonDefault := jsonCLI(app, "task", "list", "--json")
	jsonAll := jsonCLI(app, "task", "list", "--all", "--json")
	if jsonDefault.stdout != jsonAll.stdout {
		t.Fatalf("task list --json 载荷被 --all 改变")
	}
}

// TestTaskListAllBypassesBudget 锁住 --all 的「看全」语义：清单超过 4KB 时
// 也必须直接展开，不能换成摘要 + 报告路径（那会让帮助里的「展开完整清单」说谎）。
func TestTaskListAllBypassesBudget(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, root, out := newGapTestApp(t)
	longTitle := strings.Repeat("长标题", 80) // 240 runes，单行就超过一行 80 列
	for i := range 15 {
		slug := fmt.Sprintf("big%02d", i)
		if err := app.cmdTask([]string{"create", fmt.Sprintf("%02d-%s", i, longTitle), "--slug", slug, "--description", "d", "--no-start"}); err != nil {
			t.Fatalf("create %s: %v", slug, err)
		}
	}
	out.Reset()
	if err := app.cmdTask([]string{"list", "--all"}); err != nil {
		t.Fatalf("list --all: %v", err)
	}
	got := out.String()
	if len(got) <= outputBudgetBytes {
		t.Fatalf("夹具输出 %d 字节，未超过预算，测试前提不成立", len(got))
	}
	if strings.Contains(got, "完整内容: .specrune/.runtime/reports/") {
		t.Fatalf("--all 不应触发输出预算:\n%s", got)
	}
	if !strings.Contains(got, "big14") {
		t.Fatalf("--all 应展开完整清单:\n%s", got)
	}
	if reports := reportFiles(t, root); len(reports) != 0 {
		t.Fatalf("--all 不应落报告，实际 %d 份", len(reports))
	}
}

func TestSpecsBriefDefaultAndVerbose(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	writeSpecFixture(t, root, ".specrune/spec/backend/thick.md", thickSpec)
	out := app.Stdout.(*strings.Builder)

	if err := app.cmdSpecs(nil); err != nil {
		t.Fatalf("specs: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, ".specrune/spec/backend/thick.md") || !strings.Contains(got, "厚文件") {
		t.Fatalf("默认应列出路径 + 标题:\n%s", got)
	}
	if strings.Contains(got, "10/2") {
		t.Fatalf("默认不应列密度列（--verbose 才有）:\n%s", got)
	}

	out.Reset()
	if err := app.cmdSpecs([]string{"--verbose"}); err != nil {
		t.Fatalf("specs --verbose: %v", err)
	}
	got = out.String()
	if !strings.Contains(got, "10/2") {
		t.Fatalf("--verbose 应恢复密度列:\n%s", got)
	}

	// --json 字段集不受展示层影响。
	jsonRes := jsonCLI(app, "specs", "--json")
	if !strings.Contains(jsonRes.stdout, `"bodyLines": 10`) {
		t.Fatalf("--json 应保留 bodyLines:\n%s", jsonRes.stdout)
	}
}

// TestSpecsVerboseBypassesBudget 钉住 `--verbose` 是显式审计出口：列表与 --check
// 的详细输出超过 4KB 时不得换成「摘要 + 报告路径」，否则用户要的细节被落盘藏起来。
func TestSpecsVerboseBypassesBudget(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	for i := range 80 {
		body := fmt.Sprintf("# 规范标题 %02d %s\n\n正文。\n", i, strings.Repeat("细节", 15))
		writeSpecFixture(t, root, fmt.Sprintf(".specrune/spec/backend/file-%02d.md", i), body)
	}
	out := app.Stdout.(*strings.Builder)
	if err := app.cmdSpecs([]string{"--verbose"}); err != nil {
		t.Fatalf("specs --verbose: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "file-79") {
		t.Fatalf("--verbose 应直接输出完整清单，不应落盘:\n%s", got)
	}
	if strings.Contains(got, "完整内容: .specrune/.runtime/reports/") {
		t.Fatalf("--verbose 不应触发输出预算:\n%s", got)
	}
	if reports := reportFiles(t, root); len(reports) != 0 {
		t.Fatalf("--verbose 不应落报告，实际 %d 份", len(reports))
	}

	// --check 的 --verbose 同属审计出口：问题清单超预算也不落盘，退出码仍是 1。
	root, app = initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("# 大量断链\n\n")
	for i := range 120 {
		fmt.Fprintf(&b, "见 `.specrune/spec/backend/missing-%03d.md`。\n", i)
	}
	writeSpecFixture(t, root, ".specrune/spec/backend/broken.md", b.String())
	out = app.Stdout.(*strings.Builder)
	code := app.Run([]string{"specs", "--check", "--verbose"})
	if code != 1 {
		t.Fatalf("--check --verbose 有真错误时退出码 = %d, want 1", code)
	}
	if !strings.Contains(out.String(), "missing-119") {
		t.Fatalf("--check --verbose 应直接输出完整问题清单:\n%s", out.String())
	}
	if strings.Contains(out.String(), "完整内容: .specrune/.runtime/reports/") {
		t.Fatalf("--check --verbose 不应触发输出预算:\n%s", out.String())
	}
	if reports := reportFiles(t, root); len(reports) != 0 {
		t.Fatalf("--check --verbose 不应落报告，实际 %d 份", len(reports))
	}
}

func TestContextModeCurrent(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, _, out := newGapTestApp(t)
	ref := jsonTask(t, app, "ctx-current")
	startForSession(t, app, ref, "ctx-ck")

	out.Reset()
	code := app.Run([]string{"context", "--mode", "current", "--context-key", "ctx-ck"})
	if code != 0 {
		t.Fatalf("context --mode current 退出码 = %d", code)
	}
	got := strings.TrimSpace(out.String())
	if lines := strings.Split(got, "\n"); len(lines) != 1 {
		t.Fatalf("current 模式应只输出一行，实际 %d 行:\n%s", len(lines), got)
	}
	if !strings.Contains(got, ref) || !strings.Contains(got, "in_progress") {
		t.Fatalf("current 输出缺任务或状态:\n%s", got)
	}
	for _, unwanted := range []string{"GIT", "TASKS", "====", "ACTIVE TASKS"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("current 模式不应输出 %q:\n%s", unwanted, got)
		}
	}

	// --json 仍是完整会话快照（既有形状，不因新 mode 改变）。
	out.Reset()
	code = app.Run([]string{"context", "--mode", "current", "--context-key", "ctx-ck", "--json"})
	if code != 0 {
		t.Fatalf("context --mode current --json 退出码 = %d", code)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
		t.Fatalf("--json 不可解析: %v", err)
	}
	if _, ok := payload["currentTask"]; !ok {
		t.Fatalf("--json 应保留 currentTask:\n%s", out.String())
	}
	if _, ok := payload["tasks"]; !ok {
		t.Fatalf("--json 应保留 tasks:\n%s", out.String())
	}

	fresh, _, freshOut := newGapTestApp(t)
	freshOut.Reset()
	if code := fresh.Run([]string{"context", "--mode", "current"}); code != 0 {
		t.Fatalf("无任务时 current 退出码 = %d", code)
	}
	if got := strings.TrimSpace(freshOut.String()); got != "Task: (none)" {
		t.Fatalf("无任务时应输出 Task: (none)，实际 %q", got)
	}
}

func TestBoundedTextOutputSpillsAndBypasses(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, root, out := newGapTestApp(t)
	big := strings.Repeat("x", outputBudgetBytes+512)

	out.Reset()
	if err := app.boundedTextOutput(root, "probe cmd", "摘要", false, func() error {
		fmt.Fprint(app.Stdout, "small")
		return nil
	}); err != nil {
		t.Fatalf("boundedTextOutput: %v", err)
	}
	if out.String() != "small" {
		t.Fatalf("预算内输出被改写: %q", out.String())
	}
	if reports := reportFiles(t, root); len(reports) != 0 {
		t.Fatalf("预算内不应落报告，实际 %d 份", len(reports))
	}

	out.Reset()
	err := app.boundedTextOutput(root, "probe cmd", "摘要: 输出超预算", false, func() error {
		fmt.Fprint(app.Stdout, big)
		return nil
	})
	if err != nil {
		t.Fatalf("boundedTextOutput: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "摘要: 输出超预算") {
		t.Fatalf("超预算时应打印摘要:\n%s", got)
	}
	if !strings.Contains(got, "完整内容: .specrune/.runtime/reports/probe-cmd-") {
		t.Fatalf("超预算时应打印报告路径:\n%s", got)
	}
	if strings.Contains(got, big) {
		t.Fatal("超预算时 stdout 不应包含全文")
	}

	reports := reportFiles(t, root)
	if len(reports) != 1 {
		t.Fatalf("应只落一份报告，实际 %d", len(reports))
	}
	raw, rerr := os.ReadFile(filepath.Join(specrune.ReportsDir(root), reports[0]))
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(raw) != big {
		t.Fatalf("报告内容应与缓冲输出逐字节一致（got %d bytes）", len(raw))
	}

	// bypass（--json / --full）直接流式输出全文，且不再落盘。
	out.Reset()
	if err := app.boundedTextOutput(root, "probe cmd", "摘要", true, func() error {
		fmt.Fprint(app.Stdout, big)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if out.String() != big {
		t.Fatalf("bypass 应逐字节输出全文，实际 %d 字节", out.Len())
	}
	if got := len(reportFiles(t, root)); got != 1 {
		t.Fatalf("bypass 不应新增报告，实际 %d 份", got)
	}

	// 退出码与输出形态无关：超预算 + silentExit 仍要落盘，且错误原样返回。
	out.Reset()
	err = app.boundedTextOutput(root, "probe cmd", "摘要", false, func() error {
		fmt.Fprint(app.Stdout, big)
		return &silentExit{code: 1}
	})
	se, ok := err.(*silentExit)
	if !ok || se.code != 1 {
		t.Fatalf("silentExit 应原样上抛，实际 %T %v", err, err)
	}
	if got := len(reportFiles(t, root)); got != 2 {
		t.Fatalf("silentExit 路径也应落盘，实际 %d 份", got)
	}
}

func TestBoundedTextOutputOutsideProjectStreams(t *testing.T) {
	var out strings.Builder
	app := &App{Version: "test", Stdout: &out, Stderr: &strings.Builder{}, Cwd: t.TempDir()}
	big := strings.Repeat("y", outputBudgetBytes+64)
	if err := app.boundedTextOutput(app.Cwd, "probe", "摘要", false, func() error {
		fmt.Fprint(app.Stdout, big)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if out.String() != big {
		t.Fatalf("非项目目录应直接输出全文，实际 %d 字节", out.Len())
	}
	if _, err := os.Stat(filepath.Join(app.Cwd, ".specrune")); !os.IsNotExist(err) {
		t.Fatalf("非项目目录不应被创建 .specrune/: %v", err)
	}
}

// TestSpecsDefaultSpillsOverBudget 端到端验证：真实命令超预算时 stdout 换成
// 摘要 + 路径，全文落在 `.specrune/.runtime/reports/`。
func TestSpecsDefaultSpillsOverBudget(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	for i := range 80 {
		body := fmt.Sprintf("# 规范标题 %02d %s\n\n正文。\n", i, strings.Repeat("细节", 15))
		writeSpecFixture(t, root, fmt.Sprintf(".specrune/spec/backend/file-%02d.md", i), body)
	}
	out := app.Stdout.(*strings.Builder)
	if err := app.cmdSpecs(nil); err != nil {
		t.Fatalf("specs: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "完整内容: .specrune/.runtime/reports/") {
		t.Fatalf("超预算输出应给出报告路径:\n%s", got)
	}
	if strings.Contains(got, "file-79") {
		t.Fatalf("超预算时 stdout 不应逐行列全部规范:\n%s", got)
	}
	reports := reportFiles(t, root)
	if len(reports) != 1 {
		t.Fatalf("应落一份报告，实际 %d", len(reports))
	}
	raw, err := os.ReadFile(filepath.Join(specrune.ReportsDir(root), reports[0]))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) <= outputBudgetBytes {
		t.Fatalf("报告应超过预算，实际 %d 字节", len(raw))
	}
	if !strings.Contains(string(raw), "file-79") {
		t.Fatalf("报告应包含完整列表")
	}
}

func countTaskListRows(out string) int {
	n := 0
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "  ") && strings.TrimSpace(line) != "" &&
			!strings.Contains(line, "注意:") && !strings.Contains(line, "…还有") {
			n++
		}
	}
	return n
}

// TestTaskListBudgetPreservesStyle 防「预算缓冲把 TTY 样式吃掉」：helper 必须
// 沿用真实流的能力判定，而不是对 buffer 重新探测。
func TestTaskListBudgetPreservesStyle(t *testing.T) {
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv(specrune.EnvContextID, "")
	app, _, out := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "样式任务", "--slug", "style-budget", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	out.Reset()
	if err := app.cmdTask([]string{"list"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out.String(), "\x1b") {
		t.Fatalf("预算路径丢掉了 TTY 样式:\n%q", out.String())
	}
}

// TestSpecsCheckSpillsWithoutChangingExitCode 锁「预算只搬字节，不改判定」：
// 大量问题的输出超 4KB 时落盘，但退出码仍是闸门的 1。
func TestSpecsCheckSpillsWithoutChangingExitCode(t *testing.T) {
	root, app := initProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "spec")); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("# 大量断链\n\n")
	for i := range 120 {
		fmt.Fprintf(&b, "见 `.specrune/spec/backend/missing-%03d.md`。\n", i)
	}
	writeSpecFixture(t, root, ".specrune/spec/backend/broken.md", b.String())

	out := app.Stdout.(*strings.Builder)
	code := app.Run([]string{"specs", "--check"})
	if code != 1 {
		t.Fatalf("有真错误时 --check 退出码 = %d, want 1\nstdout=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "完整内容: .specrune/.runtime/reports/specs-check-") {
		t.Fatalf("超预算的问题清单应给出报告路径:\n%s", out.String())
	}
	reports := reportFiles(t, root)
	if len(reports) != 1 {
		t.Fatalf("应落一份报告，实际 %d", len(reports))
	}
	raw, err := os.ReadFile(filepath.Join(specrune.ReportsDir(root), reports[0]))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "missing-119") {
		t.Fatal("报告应包含完整问题清单")
	}
}

// TestBudgetedRawCommandsDoNotProbeStyle 锁定「探测是懒的」：specs/mem/context
// 这类纯文本命令不应为了输出预算而构建样式环境——那会在真实终端上发起一次
// 背景色查询并读 stdin，是平白多出来的交互副作用。
func TestBudgetedRawCommandsDoNotProbeStyle(t *testing.T) {
	root, _ := initProject(t)
	var out strings.Builder
	app := &App{Version: "test", Stdout: &out, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	if err := app.cmdSpecs(nil); err != nil {
		t.Fatalf("specs: %v", err)
	}
	if app.uiOut != nil {
		t.Fatal("specs 不应构建样式环境（会触发终端背景探测）")
	}
}

func reportFiles(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(specrune.ReportsDir(root))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".txt") {
			out = append(out, e.Name())
		}
	}
	return out
}

// TestOutputBudgetConstantsMatchSpec 钉住 req:core/cli-command-surface#output-budget-discipline
// 写下的四个字面值。上面几条 brief 用例全部「与常量比较」，常量被改小时它们照样绿。
func TestOutputBudgetConstantsMatchSpec(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"outputBudgetBytes", outputBudgetBytes, 4096},
		{"memBriefMatchLimit", memBriefMatchLimit, 3},
		{"memBriefExcerptChars", memBriefExcerptChars, 200},
		{"taskListRowLimit", taskListRowLimit, 20},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d，spec 写的是 %d；改常量时同步 spec", c.name, c.got, c.want)
		}
	}
}

// TestBoundedTextOutputWriteFailureStreamsFullText：报告落盘失败时全文必须照常到达
// stdout、告警进 stderr、命令自己的 error 原样上抛。用一个同名普通文件占住 reports
// 目录让 MkdirAll 失败——Windows 与 Linux 上行为一致。
func TestBoundedTextOutputWriteFailureStreamsFullText(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, root, out := newGapTestApp(t)
	reports := specrune.ReportsDir(root)
	if err := os.RemoveAll(reports); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(reports), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reports, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("x", outputBudgetBytes+512)
	var errOut strings.Builder
	app.Stderr = &errOut
	out.Reset()
	want := &silentExit{code: 1}
	if err := app.boundedTextOutput(root, "probe cmd", "摘要", false, func() error {
		fmt.Fprint(app.Stdout, big)
		return want
	}); err != want {
		t.Fatalf("落盘失败时命令的 error 应原样上抛，实际 %v", err)
	}
	if out.String() != big {
		t.Errorf("落盘失败时 stdout 应是全文 %d 字节，实际 %d 字节", len(big), out.Len())
	}
	if msg := errOut.String(); !strings.Contains(msg, "落盘失败") {
		t.Errorf("落盘失败应在 stderr 告警，实际 %q", msg)
	}
}

// TestBoundedTextOutputReportFileName：报告名 = <命令名折叠>-<UTC 时间戳>.txt。
func TestBoundedTextOutputReportFileName(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, root, _ := newGapTestApp(t)
	big := strings.Repeat("x", outputBudgetBytes+512)
	if err := app.boundedTextOutput(root, "probe cmd", "摘要", false, func() error {
		fmt.Fprint(app.Stdout, big)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reports := reportFiles(t, root)
	if len(reports) != 1 {
		t.Fatalf("应恰有一份报告，实际 %v", reports)
	}
	name := reports[0]
	stamp, ok := strings.CutPrefix(name, "probe-cmd-")
	if !ok {
		t.Fatalf("报告名应以 probe-cmd- 开头: %s", name)
	}
	stamp, _ = strings.CutSuffix(stamp, ".txt")
	if i := strings.LastIndexByte(stamp, '-'); i >= 0 { // 同秒重名会追加 -<序号>
		stamp = stamp[:i]
	}
	if _, err := time.Parse("20060102T150405Z", stamp); err != nil {
		t.Fatalf("报告名的时间戳应是 UTC 的 20060102T150405Z 形态: %s（%v）", name, err)
	}
}
