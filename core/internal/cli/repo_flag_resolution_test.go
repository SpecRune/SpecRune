package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 本文件守护 req:cli-commands#spec-side-options-registered 的「--repo 影响全部命令」：
// workflow / platforms 是 stdlib flag 命令，此前直接用 a.Cwd，从子目录运行或传
// --repo 会定位到错误项目。两条命令现经 repoRootFrom 复用统一解析链。
// 断言的正是「目标仓库被改 / cwd 不被动」这一对，而不是命令的打印文案。

// TestWorkflowResolvesRepoRootFromSubdir：从子目录运行 workflow 改的是仓库根，
// 而不是当前位置——旧写法会在子目录下另建一份 .specrune/workflow.md。
func TestWorkflowResolvesRepoRootFromSubdir(t *testing.T) {
	app, root := newInitApp(t)
	if err := app.cmdInit([]string{"--platform", "none"}); err != nil {
		t.Fatalf("cmdInit: %v", err)
	}
	sub := filepath.Join(root, "pkg", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	app.Cwd = sub
	app.Stdout = &strings.Builder{}

	if err := app.cmdWorkflow([]string{"--template", "tdd"}); err != nil {
		t.Fatalf("workflow --template tdd: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".specrune", "workflow.md"))
	if err != nil {
		t.Fatalf("读仓库根 workflow.md: %v", err)
	}
	if !strings.Contains(string(raw), "Test-Driven") {
		t.Errorf("仓库根的 workflow.md 未被切换到 tdd")
	}
	if _, err := os.Stat(filepath.Join(sub, ".specrune", "workflow.md")); !os.IsNotExist(err) {
		t.Errorf("不应在子目录写出 .specrune/workflow.md（err=%v）", err)
	}
}

// TestWorkflowRepoFlagPointsElsewhere：显式 --repo 指向的目标仓库被改，cwd 所在
// 项目不受影响。
func TestWorkflowRepoFlagPointsElsewhere(t *testing.T) {
	appA, rootA := newInitApp(t)
	if err := appA.cmdInit([]string{"--platform", "none"}); err != nil {
		t.Fatalf("cmdInit A: %v", err)
	}
	appB, rootB := newInitApp(t)
	if err := appB.cmdInit([]string{"--platform", "none"}); err != nil {
		t.Fatalf("cmdInit B: %v", err)
	}

	appA.Stdout = &strings.Builder{}
	if err := appA.cmdWorkflow([]string{"--template", "tdd", "--repo", rootB}); err != nil {
		t.Fatalf("workflow --repo: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(rootB, ".specrune", "workflow.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Test-Driven") {
		t.Errorf("--repo 指向的仓库未被切换到 tdd")
	}
	a, err := os.ReadFile(filepath.Join(rootA, ".specrune", "workflow.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(a), "Test-Driven") {
		t.Errorf("cwd 所在仓库不应被改动")
	}
}

// TestPlatformsRepoFlagResolvesRoot：platforms 读 --repo 指向的仓库，而不是 cwd
// （cwd 故意给一个非项目目录）。
func TestPlatformsRepoFlagResolvesRoot(t *testing.T) {
	app, root := newInitApp(t)
	// CLI 的 --codex 已弃用；直接走 InitProject 的显式平台列表造一个
	// 「已配置平台」的项目（旧行为保留到 P5）。
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice", Platforms: []string{"codex"}}); err != nil {
		t.Fatalf("InitProject codex: %v", err)
	}
	elsewhere := t.TempDir() // 非项目目录
	app.Cwd = elsewhere
	app.Stdout = &strings.Builder{}

	if err := app.cmdPlatforms([]string{"--repo", root}); err != nil {
		t.Fatalf("platforms --repo: %v", err)
	}
	out := app.Stdout.(*strings.Builder).String()
	if !strings.Contains(out, "已配置平台") {
		t.Errorf("platforms --repo 应报告目标仓库的已装配平台，实际:\n%s", out)
	}
}
