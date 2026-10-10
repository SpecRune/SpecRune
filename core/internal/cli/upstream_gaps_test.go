package cli

// 对齐缺口修复的端到端回归：task set-scope、task list-archive。两者都是
// 2026-09-25 上游对照时发现的缺失面，这里的测试不只锁「命令能跑」，
// 也锁与上游 task.py 对齐的关键语义（scope 落 task.json、归档月份过滤）。
// （当时并列的第三个缺口属另一套已移除的运行时，回归测试随之取消。）

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newGapTestApp 初始化一个最小项目（不装平台资产，测试只关心 .specrune 数据层），
// 返回 app 与仓库根。git init 是 create/archive 的前置：base_branch 解析与
// 归档校验都会碰 git，没有 .git 时行为会偏离真实使用。
func newGapTestApp(t *testing.T) (*App, string, *strings.Builder) {
	t.Helper()
	app, root := newInitApp(t)
	if err := app.cmdInit([]string{"--platform", "none"}); err != nil {
		t.Fatalf("cmdInit: %v", err)
	}
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v (%s)", err, out)
	}
	out := app.Stdout.(*strings.Builder)
	return app, root, out
}

func TestTaskSetScope(t *testing.T) {
	app, root, _ := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "对齐", "--slug", "scp", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := app.cmdTask([]string{"set-scope", "scp", "backend"}); err != nil {
		t.Fatalf("set-scope: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".specrune", "tasks", time.Now().Format("01-02")+"-scp", "task.json"))
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	if !strings.Contains(string(raw), `"scope": "backend"`) && !strings.Contains(string(raw), `"scope":"backend"`) {
		t.Fatalf("scope 未落 task.json: %s", raw)
	}

	// 缺值要给出可用性报错，而不是静默成功或难懂的越界消息。
	if err := app.cmdTask([]string{"set-scope", "scp"}); err == nil {
		t.Fatal("缺值的 set-scope 应当报错")
	}
}

func TestTaskListArchive(t *testing.T) {
	app, _, out := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "对齐", "--slug", "arch", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := app.cmdTask([]string{"archive", "arch", "--skip-branch-validation", "--no-commit"}); err != nil {
		t.Fatalf("archive: %v", err)
	}

	// 无月份：按月汇总（与上游 cmd_list_archive 的 [YYYY-MM] - N task(s) 形态对齐）。
	if err := app.cmdTask([]string{"list-archive"}); err != nil {
		t.Fatalf("list-archive: %v", err)
	}
	month := time.Now().Format("2006-01")
	if got := out.String(); !strings.Contains(got, "["+month+"]") {
		t.Fatalf("输出缺 [%s] 汇总行: %s", month, got)
	}

	// 带月份：列出该月归档的任务目录。
	out.Reset()
	if err := app.cmdTask([]string{"list-archive", month}); err != nil {
		t.Fatalf("list-archive %s: %v", month, err)
	}
	if got := out.String(); !strings.Contains(got, "-scp") && !strings.Contains(got, "-arch") {
		t.Fatalf("输出未列出归档任务: %s", got)
	}

	// 月份入参直接拼路径，路径形态必须被拦在门外。
	if err := app.cmdTask([]string{"list-archive", "../evil"}); err == nil {
		t.Fatal("非法月份应当报错")
	}

	// 不存在的月份：正常结果而非错误（对齐上游 "No archives for <month>"）。
	out.Reset()
	if err := app.cmdTask([]string{"list-archive", "1999-01"}); err != nil {
		t.Fatalf("空月份不应报错: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "1999-01") {
		t.Fatalf("空月份输出应提到该月份: %s", got)
	}
}
