package cli

// task set-status 的端到端回归（需求规格 §15）。
//
// 这里锁的不是「命令能跑」，而是 §15.2 的联动规则——它们全都是**不报错的
// 出错方式**：状态写了而指针没清（会话继续往已完成的任务注入上下文）、
// 备注覆盖了老内容、报错不给可用取值（agent 得再猜一次）、回退后留着脏的
// completedAt。这些都不会抛异常，只能靠断言钉住。

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/trellis"
)

// newStatusTestTask 造一个只建不绑的任务。
// 刻意 `--no-start`：set-status 按任务引用写，起点就不该有会话绑定。
func newStatusTestTask(t *testing.T, slug string) (*App, string, string, *strings.Builder) {
	t.Helper()
	// 隔离宿主注入的会话身份（pi 等平台会向 shell 工具注入 TRELLIS_CONTEXT_ID，
	// 测试进程会继承）：否则 create/start 在临时仓库里多写一个宿主指针，
	// 「恰有 1 个指针」类断言随宿主环境波动（§16.3）。
	t.Setenv("TRELLIS_CONTEXT_ID", "")
	app, root, out := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "状态", "--slug", slug, "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	dir := filepath.Join(trellis.TasksDir(root), time.Now().Format("01-02")+"-"+slug)
	if _, err := os.Stat(filepath.Join(dir, "task.json")); err != nil {
		t.Fatalf("任务目录未生成: %v", err)
	}
	return app, root, dir, out
}

func readTaskJSON(t *testing.T, dir string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "task.json"))
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("解析 task.json: %v: %s", err, raw)
	}
	return data
}

// sessionFiles 列出仓库里现存的会话指针文件——「解绑」的物证。
func sessionFiles(t *testing.T, repoRoot string) []string {
	t.Helper()
	entries, err := os.ReadDir(trellis.SessionsDir(repoRoot))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	return names
}

// startForSession 把任务绑给指定会话，作为「该被解绑」的前置。
func startForSession(t *testing.T, app *App, ref, key string) {
	t.Helper()
	// --allow-empty-context：本测试关心的是状态通路，不是清单闸门。
	if err := app.cmdTask([]string{"start", ref, "--context-key", key, "--allow-empty-context"}); err != nil {
		t.Fatalf("start: %v", err)
	}
	if got := sessionFiles(t, app.Cwd); len(got) != 1 {
		t.Fatalf("start 后应恰有 1 个会话指针，实际: %v", got)
	}
}

// assertListsAllStatuses 断言错误文本一次列出全部五个可用值（§14.2 的
// 一次报错即可自我纠错）。五个值在测试里写死而不是复用生产清单：
// 要守护的正是「词表本身」，用被守护物去断言它自己等于没断言。
func assertListsAllStatuses(t *testing.T, msg string) {
	t.Helper()
	for _, v := range []string{"planning", "in_progress", "completed", "done", "canceled"} {
		if !strings.Contains(msg, v) {
			t.Errorf("报错未列出可用状态 %q: %s", v, msg)
		}
	}
}

func TestTaskSetStatusDoneWritesEverything(t *testing.T) {
	app, root, dir, _ := newStatusTestTask(t, "fin")
	startForSession(t, app, "fin", "ws-a")

	if err := app.cmdTask([]string{"set-status", "fin", "done", "--note", "为啥做完了"}); err != nil {
		t.Fatalf("set-status: %v", err)
	}

	today := time.Now().Format("2006-01-02")
	data := readTaskJSON(t, dir)
	if data["status"] != trellis.StatusDone {
		t.Errorf("status = %v, want done", data["status"])
	}
	if data["completedAt"] != today {
		t.Errorf("completedAt = %v, want %s", data["completedAt"], today)
	}
	notes, _ := data["notes"].(string)
	if want := "- [" + today + "] 为啥做完了"; !strings.Contains(notes, want) {
		t.Errorf("notes 缺新增行 %q，实际: %q", want, notes)
	}

	// 终态即解绑（§15.2，与 archive 的 ClearTaskFromSessions 同行为）。
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("终态后仍残留会话指针: %v", got)
	}
	if active := trellis.ResolveActiveTask(root, "ws-a"); active.TaskRef != "" {
		t.Errorf("原会话仍解析到活跃任务: %+v", active)
	}
}

func TestTaskSetStatusAppendsNotesWithoutClobbering(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "note")

	// 预置一条**没有结尾换行**的老内容：这是最坏情况，追加要么逐字节
	// 保留它，要么把它和新行连成一行——后者会让历史条目从此读不出来。
	path := filepath.Join(dir, "task.json")
	preset, err := trellis.ReadJSONMap(path)
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	preset["notes"] = "手工写的老条目"
	if err := trellis.WriteTaskJSON(path, preset); err != nil {
		t.Fatalf("预置 notes: %v", err)
	}

	for _, note := range []string{"第一条备注", "第二条备注"} {
		if err := app.cmdTask([]string{"set-status", "note", "done", "--note", note}); err != nil {
			t.Fatalf("set-status --note %q: %v", note, err)
		}
	}

	data := readTaskJSON(t, dir)
	notes, _ := data["notes"].(string)
	lines := strings.Split(notes, "\n")
	if len(lines) != 3 {
		t.Fatalf("notes 应为 3 行（老内容 + 两次追加），实际 %d 行: %q", len(lines), notes)
	}
	if lines[0] != "手工写的老条目" {
		t.Errorf("首条原文被改动: %q", lines[0])
	}
	today := time.Now().Format("2006-01-02")
	if lines[1] != "- ["+today+"] 第一条备注" {
		t.Errorf("第一次追加错位: %q", lines[1])
	}
	if lines[2] != "- ["+today+"] 第二条备注" {
		t.Errorf("第二次追加错位: %q", lines[2])
	}
}

func TestTaskSetStatusRejectsUnknownStatus(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "bad")

	// 非法值：UsageError（经 Run 映射即退出码 2）且一次列出全部可用值。
	err := app.cmdTask([]string{"set-status", "bad", "donee"})
	var ue *UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("非法状态应返回 UsageError，得到: %v", err)
	}
	assertListsAllStatuses(t, ue.Msg)

	// 缺状态参数同样要给出可自我纠错的报错，而不是当成执行失败。
	err = app.cmdTask([]string{"set-status", "bad"})
	ue = nil
	if !errors.As(err, &ue) {
		t.Fatalf("缺状态参数应返回 UsageError，得到: %v", err)
	}
	assertListsAllStatuses(t, ue.Msg)

	err = app.cmdTask([]string{"set-status"})
	ue = nil
	if !errors.As(err, &ue) {
		t.Fatalf("缺任务引用应返回 UsageError，得到: %v", err)
	}
	assertListsAllStatuses(t, ue.Msg)

	// 退出码 2 是 AC 钉死的契约，要走 Run 这条真实映射路径。
	if code := app.Run([]string{"task", "set-status", "bad", "donee"}); code != 2 {
		t.Errorf("非法状态退出码 = %d, want 2", code)
	}
	if code := app.Run([]string{"task", "set-status", "bad"}); code != 2 {
		t.Errorf("缺状态参数退出码 = %d, want 2", code)
	}

	// 报错之外不能碰盘。
	if data := readTaskJSON(t, dir); data["status"] != trellis.StatusPlanning {
		t.Errorf("被拒的调用改写了 status: %v", data["status"])
	}
}

func TestTaskSetStatusIsReversible(t *testing.T) {
	app, root, dir, _ := newStatusTestTask(t, "rev")
	startForSession(t, app, "rev", "ws-r")

	today := time.Now().Format("2006-01-02")

	// 非终态：改状态但**不许动指针**，也不许留脏日期。
	if err := app.cmdTask([]string{"set-status", "rev", "in_progress"}); err != nil {
		t.Fatalf("set-status in_progress: %v", err)
	}
	data := readTaskJSON(t, dir)
	if data["status"] != trellis.StatusInProgress {
		t.Errorf("status = %v, want in_progress", data["status"])
	}
	if data["completedAt"] != nil {
		t.Errorf("completedAt 应为空，实际 %v", data["completedAt"])
	}
	if got := sessionFiles(t, root); len(got) != 1 {
		t.Errorf("非终态不应清指针，实际剩余: %v", got)
	}

	// 终态：写日期 + 清指针。
	if err := app.cmdTask([]string{"set-status", "rev", "done"}); err != nil {
		t.Fatalf("set-status done: %v", err)
	}
	data = readTaskJSON(t, dir)
	if data["completedAt"] != today {
		t.Errorf("completedAt = %v, want %s", data["completedAt"], today)
	}
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("终态应清指针，实际剩余: %v", got)
	}

	// 可逆性用例：拉回 in_progress 时 completedAt 必须置空，
	// 否则 list 会显示「状态在跑、完成日期已填」的自相矛盾。
	if err := app.cmdTask([]string{"set-status", "rev", "in_progress"}); err != nil {
		t.Fatalf("复原 in_progress: %v", err)
	}
	data = readTaskJSON(t, dir)
	if data["status"] != trellis.StatusInProgress {
		t.Errorf("复原后 status = %v, want in_progress", data["status"])
	}
	if data["completedAt"] != nil {
		t.Errorf("复原后 completedAt 应置空，实际 %v", data["completedAt"])
	}
	// 已解绑的不会被自动恢复（§15.2）：重新绑定要走 task start。
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("非终态不该把指针恢复回来: %v", got)
	}
}

func TestTaskSetStatusNeedsNoSessionIdentity(t *testing.T) {
	t.Setenv("TRELLIS_CONTEXT_ID", "")
	app, root, dir, _ := newStatusTestTask(t, "noid")

	if got := sessionFiles(t, root); len(got) != 0 {
		t.Fatalf("起点不该有任何会话指针: %v", got)
	}
	// 没有身份就没有活跃任务（§4.2 绝不推断）——current 走「无」路径。
	err := app.cmdTask([]string{"current"})
	var se *silentExit
	if !errors.As(err, &se) || se.code != 1 {
		t.Fatalf("无绑定时 current 应返回退出码 1 的 silentExit，得到: %v", err)
	}

	// 但按任务引用写照常成功：写路径与身份无关（§15.2）。
	if err := app.cmdTask([]string{"set-status", "noid", "done"}); err != nil {
		t.Fatalf("无会话身份时 set-status 应成功: %v", err)
	}
	if data := readTaskJSON(t, dir); data["status"] != trellis.StatusDone {
		t.Errorf("status = %v, want done", data["status"])
	}
}

// TestTaskFinishStillLeavesStatusAlone：finish 只解绑、不改状态是上游约定
// （after_finish ≠ a status change），本任务只改它的帮助文案，行为零变化。
func TestTaskFinishStillLeavesStatusAlone(t *testing.T) {
	app, root, dir, out := newStatusTestTask(t, "fnz")
	startForSession(t, app, "fnz", "ws-f")

	if err := app.cmdTask([]string{"finish", "--context-key", "ws-f"}); err != nil {
		t.Fatalf("finish: %v", err)
	}
	data := readTaskJSON(t, dir)
	// start 已把 planning 翻到 in_progress；finish 必须原样留着。
	if data["status"] != trellis.StatusInProgress {
		t.Errorf("finish 改写了 status: %v", data["status"])
	}
	if data["completedAt"] != nil {
		t.Errorf("finish 改写了 completedAt: %v", data["completedAt"])
	}
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("finish 应清掉本会话指针: %v", got)
	}

	// 帮助文案如实描述 finish 的行为（§15.2），不再声称「完成任务」。
	out.Reset()
	app.taskHelp()
	help := out.String()
	if strings.Contains(help, "完成当前活跃任务") {
		t.Errorf("finish 帮助仍在声称完成任务:\n%s", help)
	}
	if !strings.Contains(help, "清除本会话的任务绑定") {
		t.Errorf("finish 帮助未如实描述解绑行为:\n%s", help)
	}
	if !strings.Contains(help, "set-status <任务> <状态>") {
		t.Errorf("帮助缺 set-status 的参数形态:\n%s", help)
	}
}

// TestTaskSetStatusRejectsEmptyNote：裸 `--note`（末尾无值、或后跟的是另一个
// 选项）会被 parseArgs 折成布尔标志，`--note=""` 同样没有内容。不拦的话备注
// 被静默丢弃、命令还打印成功——失败必须可见（error-handling），且是用法错误。
func TestTaskSetStatusRejectsEmptyNote(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "enote")

	for _, args := range [][]string{
		{"set-status", "enote", "done", "--note"},
		{"set-status", "enote", "done", "--note", "--json"},
		{"set-status", "enote", "done", "--note="},
	} {
		err := app.cmdTask(args)
		var ue *UsageError
		if !errors.As(err, &ue) {
			t.Errorf("%v 应返回 UsageError，得到: %v", args, err)
			continue
		}
		if !strings.Contains(ue.Msg, "--note") {
			t.Errorf("%v 报错未指向 --note: %s", args, ue.Msg)
		}
		if code := app.Run(append([]string{"task"}, args...)); code != 2 {
			t.Errorf("%v 退出码 = %d, want 2", args, code)
		}
	}

	// 被拒的调用不许碰盘。
	if data := readTaskJSON(t, dir); data["status"] != trellis.StatusPlanning {
		t.Errorf("被拒的调用改写了 status: %v", data["status"])
	}
}

// TestTaskSetStatusJSONOutput：锁 §15.2 / PRD R10 的 --json 五字段契约。
// 同族 set-* 解析了 --json 却不生效，本命令是真正按契约输出的那个——没有
// 这条断言，SetStatusResult 改字段名会静默破坏契约（§15.4）。
func TestTaskSetStatusJSONOutput(t *testing.T) {
	app, _, dir, out := newStatusTestTask(t, "jsn")
	startForSession(t, app, "jsn", "ws-j")

	out.Reset()
	if err := app.cmdTask([]string{"set-status", "jsn", "done", "--note", "json 备注", "--json"}); err != nil {
		t.Fatalf("set-status --json: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(out.String()), &payload); err != nil {
		t.Fatalf("--json 输出不是合法 JSON: %v\n%s", err, out.String())
	}
	for _, k := range []string{"status", "completedAt", "clearedPointers", "notes", "warnings"} {
		if _, ok := payload[k]; !ok {
			t.Errorf("--json 输出缺字段 %q: %v", k, payload)
		}
	}
	if payload["status"] != trellis.StatusDone {
		t.Errorf("status = %v, want done", payload["status"])
	}
	if payload["clearedPointers"] != float64(1) {
		t.Errorf("clearedPointers = %v, want 1（start 建的指针应被清）", payload["clearedPointers"])
	}
	// JSON 模式不应混入人读行（✓ status = …）。
	if strings.Contains(out.String(), "✓") {
		t.Errorf("--json 输出混入人读文案: %s", out.String())
	}
	if data := readTaskJSON(t, dir); data["status"] != trellis.StatusDone {
		t.Errorf("status = %v, want done（JSON 模式也必须真写盘）", data["status"])
	}
}
