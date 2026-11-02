package cli

// task set-status 的端到端回归（req:task-set-status-pathway#task-set-status-pathway）。
//
// 这里锁的不是「命令能跑」，而是 req:task-set-status-pathway#set-status-contract 的联动规则——它们全都是**不报错的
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

	"specrune/internal/specrune"
)

// newStatusTestTask 造一个只建不绑的任务。
// 刻意 `--no-start`：set-status 按任务引用写，起点就不该有会话绑定。
func newStatusTestTask(t *testing.T, slug string) (*App, string, string, *strings.Builder) {
	t.Helper()
	// 隔离宿主注入的会话身份（pi 等平台会向 shell 工具注入 SPECRUNE_CONTEXT_ID，
	// 测试进程会继承）：否则 create/start 在临时仓库里多写一个宿主指针，
	// 「恰有 1 个指针」类断言随宿主环境波动（req:cli-contract#ipc-payload-guard）。
	t.Setenv(specrune.EnvContextID, "")
	app, root, out := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "状态", "--slug", slug, "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	dir := filepath.Join(specrune.TasksDir(root), time.Now().Format("01-02")+"-"+slug)
	if _, err := os.Stat(filepath.Join(dir, "task.json")); err != nil {
		t.Fatalf("任务目录未生成: %v", err)
	}
	// 拆分闸门与这些用例无关：预先写一条不拆理由，让 task start 放行它要测的东西。
	jsonDecompose(t, app, slug)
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
	entries, err := os.ReadDir(specrune.SessionsDir(repoRoot))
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
	jsonDecompose(t, app, ref) // 拆分闸门与这些用例无关，先让它放行
	// --allow-empty-context：本测试关心的是状态通路，不是清单闸门。
	if err := app.cmdTask([]string{"start", ref, "--context-key", key, "--allow-empty-context"}); err != nil {
		t.Fatalf("start: %v", err)
	}
	if got := sessionFiles(t, app.Cwd); len(got) != 1 {
		t.Fatalf("start 后应恰有 1 个会话指针，实际: %v", got)
	}
}

// assertListsAllStatuses 断言错误文本一次列出全部四个可用值（req:cli-contract#cli-discovery-contract 的
// 一次报错即可自我纠错）。四个值在测试里写死而不是复用生产清单：
// 要守护的正是「词表本身」，用被守护物去断言它自己等于没断言。
func assertListsAllStatuses(t *testing.T, msg string) {
	t.Helper()
	for _, v := range []string{"planning", "in_progress", "completed", "canceled"} {
		if !strings.Contains(msg, v) {
			t.Errorf("报错未列出可用状态 %q: %s", v, msg)
		}
	}
}

// TestTaskSetStatusRejectsDone：req:task-lifecycle#terminal-state-done-merge 把 done 从写入口删除。它与 completed
// 无任何行为差异，留着等于词表永不收敛——下一个照帮助写 done 的人还会再踩。
// 读侧仍认 done（IsTerminalStatus 覆盖它），所以老仓库不受影响。
func TestTaskSetStatusRejectsDone(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "fin")

	err := app.cmdTask([]string{"set-status", "fin", "done"})
	var ue *UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("set-status done 应返回 UsageError，得到: %v", err)
	}
	assertListsAllStatuses(t, ue.Msg)
	if code := app.Run([]string{"task", "set-status", "fin", "done"}); code != 2 {
		t.Errorf("退出码 = %d, want 2", code)
	}
	// 报错之外不能碰盘。
	if data := readTaskJSON(t, dir); data["status"] != specrune.StatusPlanning {
		t.Errorf("被拒的调用改写了 status: %v", data["status"])
	}
}

// TestLegacyDoneDisplaysAsCompleted 钉 req:task-lifecycle#terminal-state-done-merge 的读侧**展示**兼容：老仓库里
// `status: "done"` 的 task.json 必须照常显示为 completed。
//
// 为什么单列一条：写入口已拒 done（见 TestTaskSetStatusRejectsDone），于是
// 「done 还在展示层活着」这件事没有任何生产写入者了——它是纯历史兼容。
// 没有这条断言，把 statusLabel 里的 StatusDone 分支当重复值「顺手清掉」
// 不会有任何测试变红，而老仓库的展示会从 completed 退化成裸 done。
// 读侧承诺不留测试，就等于没有承诺。
func TestLegacyDoneDisplaysAsCompleted(t *testing.T) {
	// 展示映射本身就是契约：done 折叠成 completed（cli.go statusLabel）。
	if got := statusLabel(specrune.StatusDone); got != "completed" {
		t.Errorf("statusLabel(done) = %q, want completed", got)
	}

	app, _, dir, out := newStatusTestTask(t, "legacy")
	// 绕过写入口直接改盘，模拟老仓库留下的文件（set-status done 已于 req:task-lifecycle#terminal-state-done-merge 被拒）。
	data := readTaskJSON(t, dir)
	data["status"] = specrune.StatusDone
	if err := specrune.WriteTaskJSON(filepath.Join(dir, "task.json"), data); err != nil {
		t.Fatalf("写 legacy done: %v", err)
	}

	out.Reset()
	if err := app.cmdTask([]string{"list"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "completed") {
		t.Errorf("老仓库的 done 任务未显示为 completed:\n%s", got)
	}
	// slug 与 title 都不含 done，所以「裸 done 漏出来」这条能真正判负。
	if strings.Contains(got, "done") {
		t.Errorf("展示层漏出了裸 done:\n%s", got)
	}
}

// TestTaskSetStatusCompletedWritesEverything：completed 一次写全状态 /
// completedAt / 备注，且**不清指针**——req:task-lifecycle#terminal-state-done-merge 之前终态即解绑，清了之后
// [workflow-state:completed] 永远渲染不出来，3.3/3.4 两个 required gate 随之失效。
func TestTaskSetStatusCompletedWritesEverything(t *testing.T) {
	app, root, dir, _ := newStatusTestTask(t, "fin")
	startForSession(t, app, "fin", "ws-a")

	if err := app.cmdTask([]string{"set-status", "fin", "completed", "--note", "为啥做完了"}); err != nil {
		t.Fatalf("set-status: %v", err)
	}

	today := time.Now().Format("2006-01-02")
	data := readTaskJSON(t, dir)
	if data["status"] != specrune.StatusCompleted {
		t.Errorf("status = %v, want completed", data["status"])
	}
	if data["completedAt"] != today {
		t.Errorf("completedAt = %v, want %s", data["completedAt"], today)
	}
	notes, _ := data["notes"].(string)
	if want := "- [" + today + "] 为啥做完了"; !strings.Contains(notes, want) {
		t.Errorf("notes 缺新增行 %q，实际: %q", want, notes)
	}

	// 完成不解绑：指针存活才有 completed 面包屑（req:task-lifecycle#terminal-state-done-merge）。清理由 archive 负责。
	if got := sessionFiles(t, root); len(got) != 1 {
		t.Errorf("set-status completed 不应清指针，实际剩余: %v", got)
	}
	if active := specrune.ResolveActiveTask(root, "ws-a"); active.TaskRef == "" {
		t.Error("原会话应仍解析到活跃任务")
	}
}

func TestTaskSetStatusAppendsNotesWithoutClobbering(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "note")

	// 预置一条**没有结尾换行**的老内容：这是最坏情况，追加要么逐字节
	// 保留它，要么把它和新行连成一行——后者会让历史条目从此读不出来。
	path := filepath.Join(dir, "task.json")
	preset, err := specrune.ReadJSONMap(path)
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	preset["notes"] = "手工写的老条目"
	if err := specrune.WriteTaskJSON(path, preset); err != nil {
		t.Fatalf("预置 notes: %v", err)
	}

	for _, note := range []string{"第一条备注", "第二条备注"} {
		if err := app.cmdTask([]string{"set-status", "note", "completed", "--note", note}); err != nil {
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
	if data := readTaskJSON(t, dir); data["status"] != specrune.StatusPlanning {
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
	if data["status"] != specrune.StatusInProgress {
		t.Errorf("status = %v, want in_progress", data["status"])
	}
	if data["completedAt"] != nil {
		t.Errorf("completedAt 应为空，实际 %v", data["completedAt"])
	}
	if got := sessionFiles(t, root); len(got) != 1 {
		t.Errorf("非终态不应清指针，实际剩余: %v", got)
	}

	// 终态：写日期，但**不清指针**（req:task-lifecycle#terminal-state-done-merge）。解绑归 archive 与 canceled，
	// 完成之后还需要指针——completed 面包屑靠它渲染。
	if err := app.cmdTask([]string{"set-status", "rev", "completed"}); err != nil {
		t.Fatalf("set-status completed: %v", err)
	}
	data = readTaskJSON(t, dir)
	if data["completedAt"] != today {
		t.Errorf("completedAt = %v, want %s", data["completedAt"], today)
	}
	if got := sessionFiles(t, root); len(got) != 1 {
		t.Errorf("set-status completed 不应清指针，实际剩余: %v", got)
	}

	// 首次完成日期不可变（req:task-lifecycle#terminal-state-done-merge）：再写一次 completed 不刷新日期。
	if err := app.cmdTask([]string{"set-status", "rev", "completed"}); err != nil {
		t.Fatalf("重复 set-status completed: %v", err)
	}
	if data = readTaskJSON(t, dir); data["completedAt"] != today {
		t.Errorf("重复写入后 completedAt = %v, want %s（首次日期不可变）", data["completedAt"], today)
	}

	// 可逆性用例：拉回 in_progress 时 completedAt 必须置空，
	// 否则 list 会显示「状态在跑、完成日期已填」的自相矛盾。
	if err := app.cmdTask([]string{"set-status", "rev", "in_progress"}); err != nil {
		t.Fatalf("复原 in_progress: %v", err)
	}
	data = readTaskJSON(t, dir)
	if data["status"] != specrune.StatusInProgress {
		t.Errorf("复原后 status = %v, want in_progress", data["status"])
	}
	if data["completedAt"] != nil {
		t.Errorf("复原后 completedAt 应置空，实际 %v", data["completedAt"])
	}
	// 指针自始至终没被清过：req:task-lifecycle#terminal-state-done-merge 起 completed 不解绑，回退到 in_progress 更是
	// 不动指针。这里守的是「非终态那次写入没顺手把指针删了」。
	if got := sessionFiles(t, root); len(got) != 1 {
		t.Errorf("非终态不该动指针，实际剩余: %v", got)
	}
}

func TestTaskSetStatusNeedsNoSessionIdentity(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, root, dir, _ := newStatusTestTask(t, "noid")

	if got := sessionFiles(t, root); len(got) != 0 {
		t.Fatalf("起点不该有任何会话指针: %v", got)
	}
	// 没有身份就没有活跃任务（req:injection-chain#task-state-machine-binding 绝不推断）——current 走「无」路径。
	err := app.cmdTask([]string{"current"})
	var se *silentExit
	if !errors.As(err, &se) || se.code != 1 {
		t.Fatalf("无绑定时 current 应返回退出码 1 的 silentExit，得到: %v", err)
	}

	// 但按任务引用写照常成功：写路径与身份无关（req:task-set-status-pathway#set-status-contract）。
	if err := app.cmdTask([]string{"set-status", "noid", "completed"}); err != nil {
		t.Fatalf("无会话身份时 set-status 应成功: %v", err)
	}
	if data := readTaskJSON(t, dir); data["status"] != specrune.StatusCompleted {
		t.Errorf("status = %v, want completed", data["status"])
	}
}

// TestTaskFinishMarksCompletedAndKeepsBinding：req:task-lifecycle#terminal-state-done-merge 改掉了 finish 的语义。
// 它过去只解绑不改状态，而 [workflow-state:completed] 块靠指针存活才渲染得出
// ——于是逐轮注入里唯一提到「更新 spec」「提交」的通道从来没出现过。
// 现在 finish 转 completed 并**保留**绑定，archive 负责最终清指针。
func TestTaskFinishMarksCompletedAndKeepsBinding(t *testing.T) {
	app, root, dir, out := newStatusTestTask(t, "fnz")
	startForSession(t, app, "fnz", "ws-f")

	if err := app.cmdTask([]string{"finish", "--context-key", "ws-f"}); err != nil {
		t.Fatalf("finish: %v", err)
	}
	data := readTaskJSON(t, dir)
	if data["status"] != specrune.StatusCompleted {
		t.Errorf("finish 未标记完成，status = %v", data["status"])
	}
	if data["completedAt"] == nil {
		t.Error("finish 未写 completedAt")
	}
	// 关键断言：绑定必须还在。少了它 completed 面包屑就渲染不出来。
	if got := sessionFiles(t, root); len(got) != 1 {
		t.Errorf("finish 应保留本会话指针，实际剩余: %v", got)
	}
	if active := specrune.ResolveActiveTask(root, "ws-f"); active.TaskRef == "" {
		t.Error("finish 后原会话应仍解析到活跃任务")
	}

	// 幂等：重复 finish 不刷新首次完成日期（req:task-lifecycle#terminal-state-done-merge）。
	first := data["completedAt"]
	if err := app.cmdTask([]string{"finish", "--context-key", "ws-f"}); err != nil {
		t.Fatalf("重复 finish: %v", err)
	}
	if got := readTaskJSON(t, dir)["completedAt"]; got != first {
		t.Errorf("重复 finish 把 completedAt 从 %v 改成了 %v", first, got)
	}

	// 帮助文案必须描述新行为，且明说绑定保留——否则人会以为可以跳过 archive。
	out.Reset()
	app.taskHelp()
	help := out.String()
	if !strings.Contains(help, "标记当前任务为完成") {
		t.Errorf("finish 帮助未描述新行为:\n%s", help)
	}
	if strings.Contains(help, "清除本会话的任务绑定") {
		t.Errorf("finish 帮助仍在声称只解绑:\n%s", help)
	}
	if !strings.Contains(help, "set-status <任务> <状态>") {
		t.Errorf("帮助缺 set-status 的参数形态:\n%s", help)
	}
}

// TestTaskFinishRefusesCanceled：finish 表示「做完了」。把已放弃的任务翻成
// completed 会销毁「这个任务被放弃了」这条信息，而它恰恰只在归档时才该被
// 长期保留。两段式收尾的前提是 finish 只用于真正做完的任务。
func TestTaskFinishRefusesCanceled(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "fnc")
	startForSession(t, app, "fnc", "ws-c")

	// 前提：状态 canceled **且指针仍绑着**。
	//
	// req:task-workflow#task-start-revives-canceled 之前这里走 `set-status canceled` 再 `start`：canceled 清指针，而 start
	// 只翻 planning，于是重新拿到的指针带着 canceled 状态。req:task-workflow#task-start-revives-canceled 让 start 直接把
	// canceled 捡回 in_progress，那条路不再产生这个形状——守卫改为直写
	// task.json（手工编辑或旧版本写下的文件），这才是它剩下的真实可达路径。
	data := readTaskJSON(t, dir)
	data["status"] = specrune.StatusCanceled
	if err := specrune.WriteTaskJSON(filepath.Join(dir, "task.json"), data); err != nil {
		t.Fatalf("写 canceled 前提: %v", err)
	}
	if data := readTaskJSON(t, dir); data["status"] != specrune.StatusCanceled {
		t.Fatalf("前提不成立：status = %v, want canceled", data["status"])
	}

	err := app.cmdTask([]string{"finish", "--context-key", "ws-c"})
	if err == nil {
		t.Fatal("finish 对 canceled 任务应报错")
	}
	if data := readTaskJSON(t, dir); data["status"] != specrune.StatusCanceled {
		t.Errorf("被拒的 finish 改写了 status: %v", data["status"])
	}
	if data := readTaskJSON(t, dir); data["completedAt"] != nil {
		t.Errorf("被拒的 finish 填了 completedAt: %v", data["completedAt"])
	}
}

// TestTaskSetStatusRejectsEmptyNote：裸 `--note`（末尾无值、或后跟的是另一个
// 选项）会被 parseArgs 折成布尔标志，`--note=""` 同样没有内容。不拦的话备注
// 被静默丢弃、命令还打印成功——失败必须可见（error-handling），且是用法错误。
func TestTaskSetStatusRejectsEmptyNote(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "enote")

	for _, args := range [][]string{
		{"set-status", "enote", "completed", "--note"},
		{"set-status", "enote", "completed", "--note", "--json"},
		{"set-status", "enote", "completed", "--note="},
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
	if data := readTaskJSON(t, dir); data["status"] != specrune.StatusPlanning {
		t.Errorf("被拒的调用改写了 status: %v", data["status"])
	}
}

// TestTaskSetStatusJSONOutput：锁 req:task-set-status-pathway#set-status-contract / PRD R10 的 --json 五字段契约。
// 同族 set-* 解析了 --json 却不生效，本命令是真正按契约输出的那个——没有
// 这条断言，SetStatusResult 改字段名会静默破坏契约（req:task-set-status-pathway#set-status-guard）。
func TestTaskSetStatusJSONOutput(t *testing.T) {
	app, _, dir, out := newStatusTestTask(t, "jsn")
	startForSession(t, app, "jsn", "ws-j")

	out.Reset()
	if err := app.cmdTask([]string{"set-status", "jsn", "completed", "--note", "json 备注", "--json"}); err != nil {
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
	if payload["status"] != specrune.StatusCompleted {
		t.Errorf("status = %v, want completed", payload["status"])
	}
	// completed 不清指针（req:task-lifecycle#terminal-state-done-merge），所以这里是 0；清理由 archive / canceled 负责。
	if payload["clearedPointers"] != float64(0) {
		t.Errorf("clearedPointers = %v, want 0（完成不解绑）", payload["clearedPointers"])
	}
	// JSON 模式不应混入人读行（✓ status = …）。
	if strings.Contains(out.String(), "✓") {
		t.Errorf("--json 输出混入人读文案: %s", out.String())
	}
	if data := readTaskJSON(t, dir); data["status"] != specrune.StatusCompleted {
		t.Errorf("status = %v, want completed（JSON 模式也必须真写盘）", data["status"])
	}
}
