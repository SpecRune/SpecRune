package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis"
)

// 2026-10-11 审计第四处：uninstall --yes 的脏数据闸门漏了 `.specrune/sessions`
// （req:sessions-memory#session-record-authoritative：逐会话记录是用户数据）。
// 闸门是**无备份删除**之前的最后一道关，漏一个目录等于给那条路径开后门。
//
// 与已有 uninstall 用例的关系：TestUninstallRemovesEverythingManaged 等跑的
// 临时目录不是 git 工作树，闸门压根不会触发；它们刻意设了覆盖开关，不能
// 当作「闸门被验证过」。

// dirtySessionsProject 造一个 git 仓库项目，并落一条未提交的会话记录。
func dirtySessionsProject(t *testing.T) (string, *App) {
	t.Helper()
	app, root, _ := newGapTestApp(t)
	sessionsDir := filepath.Join(root, trellis.DirWorkflow, trellis.DirSessions)
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(sessionsDir, "20260101T000000-abcd.md")
	body := "---\nschema: 1\nid: 20260101T000000-abcd\nstatus: Completed\ntitle: t\n---\n"
	if err := os.WriteFile(rec, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, app
}

// TestUninstallYesRefusesDirtySessions：有未提交会话记录时 --yes 必须失败关闭。
func TestUninstallYesRefusesDirtySessions(t *testing.T) {
	root, app := dirtySessionsProject(t)
	var out strings.Builder
	app.Stdout = &out
	t.Setenv("TRELLIS_ALLOW_DIRTY_UNINSTALL", "")

	err := app.cmdUninstall([]string{"--yes"})
	if err == nil {
		t.Fatal("存在未提交会话记录时 uninstall --yes 必须失败关闭")
	}
	if !strings.Contains(err.Error(), "sessions") {
		t.Errorf("闸门错误必须点明 sessions（否则用户不知道该提交什么），实际: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, trellis.DirWorkflow)); statErr != nil {
		t.Fatal(".specrune/ 在被闸门拒绝后必须完好")
	}

	// 覆盖开关仍然有效：与判据无关，只关掉失败关闭。
	t.Setenv("TRELLIS_ALLOW_DIRTY_UNINSTALL", "1")
	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatalf("TRELLIS_ALLOW_DIRTY_UNINSTALL=1 必须能覆盖: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, trellis.DirWorkflow)); !os.IsNotExist(statErr) {
		t.Fatal("覆盖后 .specrune/ 应被移除")
	}
}

// TestUninstallYesAllowsCleanRepo：无脏数据时闸门不应误伤。仓库里所有
// .specrune 用户数据都已提交，--yes 必须照常执行。
func TestUninstallYesAllowsCleanRepo(t *testing.T) {
	app, root, _ := newGapTestApp(t)
	t.Setenv("TRELLIS_ALLOW_DIRTY_UNINSTALL", "")
	runGitCLI(t, root, "config", "user.email", "t@example.com")
	runGitCLI(t, root, "config", "user.name", "t")
	runGitCLI(t, root, "-c", "commit.gpgsign=false", "add", "-A")
	runGitCLI(t, root, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "seed")

	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatalf("无脏数据时 uninstall --yes 不应被闸门拦下: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, trellis.DirWorkflow)); !os.IsNotExist(err) {
		t.Fatal("无脏数据时 .specrune/ 应被移除")
	}
}
