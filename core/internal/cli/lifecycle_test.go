package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis"
)

// 本文件是对四个生命周期命令的端到端冒烟。
//
// 覆盖面刻意宽而不断言细节：这四个命令之间的交互（清单 → 计划 → 事务 → 还原）
// 是最容易在局部测试全绿的情况下整体坏掉的地方，而那种坏法的后果是删用户文件。

func initProject(t *testing.T) (string, *App) {
	t.Helper()
	root := t.TempDir()
	if _, err := trellis.InitProject(root, trellis.InitParams{Developer: "alice"}); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	return root, &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
}

func TestUpdateDevBuildKeepsVersionStamp(t *testing.T) {
	root, _ := initProject(t)
	// 项目上次由 v0.3.0 发布版同步；随后一个忘了注 ldflags 的开发构建（main.go
	// 兜底 0.1.0-dev）跑 update：既不能被降级闸门挡住，也不能把占位符写进版本戳。
	if err := trellis.WriteInstalledVersion(root, "v0.3.0"); err != nil {
		t.Fatal(err)
	}
	app := &App{Version: "0.1.0-dev", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	if err := app.cmdUpdate([]string{"--force"}); err != nil {
		t.Fatalf("开发构建不应被降级闸门拒绝: %v", err)
	}
	if got := trellis.ReadInstalledVersion(root); got != "v0.3.0" {
		t.Fatalf("占位符版本不得写入版本戳，戳被改成 %q", got)
	}
}

func TestUpdateRefusesDowngrade(t *testing.T) {
	root, app := initProject(t)
	if err := trellis.WriteInstalledVersion(root, "v9.9.9"); err != nil {
		t.Fatal(err)
	}
	err := app.cmdUpdate([]string{})
	if err == nil || !strings.Contains(err.Error(), "--allow-downgrade") {
		t.Fatalf("真实版本低于项目版本必须拒绝并提示 --allow-downgrade: %v", err)
	}
}

func TestUpdateIsIdempotent(t *testing.T) {
	root, app := initProject(t)
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatalf("update --dry-run 失败: %v", err)
	}
	if err := app.cmdUpdate([]string{"--force"}); err != nil {
		t.Fatalf("update --force 失败: %v", err)
	}
	// 再跑一次必须仍然无事可做——一个每次跑都产生改动的 update，
	// 会让用户无法用 git diff 判断这次到底改了什么。
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "已经是最新的") {
		t.Fatalf("第二次 update 应当无事可做，实际输出:\n%s", out.String())
	}
	_ = root
}

func TestCodexUpdateKeepsExistingUserHooks(t *testing.T) {
	root := t.TempDir()
	hooks := filepath.Join(root, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(hooks), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hooks, []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"my-hook"}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := trellis.InitProject(root, trellis.InitParams{Developer: "alice", Platforms: []string{"codex"}}); err != nil {
		t.Fatal(err)
	}
	app := &App{Version: trellis.ScaffoldVersion, Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(hooks)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "my-hook") || !strings.Contains(string(raw), "specrune codex-hook") {
		t.Fatalf("update 删除了用户 Hook 或 SpecRune Hook: %s", raw)
	}
}

func TestUpdateDetectsUserModification(t *testing.T) {
	root, app := initProject(t)
	wf := filepath.Join(root, ".specrune", "workflow.md")
	raw, err := os.ReadFile(wf)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wf, append(raw, []byte("\n\n# my own note\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ".specrune/workflow.md") || !strings.Contains(out.String(), "被你改过") {
		t.Fatalf("改过的文件必须进入需要确认的队列:\n%s", out.String())
	}
	// 用户改过的内容不能被静默覆盖。
	after, _ := os.ReadFile(wf)
	if !strings.Contains(string(after), "my own note") {
		t.Fatal("dry-run 不得改动文件")
	}
}

func TestUpdateRespectsUserDeletion(t *testing.T) {
	root, app := initProject(t)
	if err := os.Remove(filepath.Join(root, ".pi", "agents", "specrune-check.md")); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUpdate([]string{"--force"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "被你删除") {
		t.Fatalf("用户删除的文件应被识别为删除:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".pi", "agents", "specrune-check.md")); !os.IsNotExist(err) {
		t.Fatal("用户删掉的文件不该被重建")
	}
}

func TestUpdatePreservesMonorepoConfig(t *testing.T) {
	root, app := initProject(t)
	cfg := filepath.Join(root, ".specrune", "config.yaml")
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟 init 追加的 monorepo 包声明。
	declared := string(raw) + "\n# Auto-detected monorepo packages\npackages:\n  api:\n    path: services/api\ndefault_package: api\n"
	if err := os.WriteFile(cfg, []byte(declared), 0o644); err != nil {
		t.Fatal(err)
	}
	// 让 config.yaml 进入「需要覆盖」的分支：改动它且改哈希。
	hashes := trellis.LoadHashes(root)
	if err := trellis.UpdateHashes(root, map[string]string{".specrune/config.yaml": "stale"}); err != nil {
		t.Fatal(err)
	}
	_ = hashes
	if err := app.cmdUpdate([]string{"--force"}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(cfg)
	if !strings.Contains(string(after), "path: services/api") {
		t.Fatalf("update 必须保留 monorepo 包声明:\n%s", after)
	}
}

func TestUninstallDryRunDoesNothing(t *testing.T) {
	root, app := initProject(t)
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUninstall([]string{"--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); err != nil {
		t.Fatal("dry-run 不得删除 .specrune/")
	}
	if !strings.Contains(out.String(), ".specrune/") {
		t.Fatalf("计划里必须列出 .specrune/:\n%s", out.String())
	}
}

func TestUninstallRemovesEverythingManaged(t *testing.T) {
	root, app := initProject(t)
	var out strings.Builder
	app.Stdout = &out
	// 绕过「未提交用户数据」闸门：这个临时目录不是 git 仓库时不会触发，
	// 但显式设置更稳定。
	t.Setenv("TRELLIS_ALLOW_DIRTY_UNINSTALL", "1")
	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal(".specrune/ 必须被移除")
	}
	if _, err := os.Stat(filepath.Join(root, ".pi")); !os.IsNotExist(err) {
		t.Fatal(".pi/ 里的受管文件删完之后目录也应被清理")
	}
}

func TestUninstallRemovesOpencodePlugin(t *testing.T) {
	root := t.TempDir()
	if _, err := trellis.InitProject(root, trellis.InitParams{Developer: "alice", Platform: "opencode"}); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	app := &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	t.Setenv("TRELLIS_ALLOW_DIRTY_UNINSTALL", "1")
	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".opencode")); !os.IsNotExist(err) {
		t.Fatal(".opencode/ 里的插件删完之后目录也应被清理")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal(".agents/ 里的共享技能删完之后目录也应被清理")
	}
}

func TestUninstallRefusesWithoutManifest(t *testing.T) {
	root, _ := initProject(t)
	if err := os.Remove(trellis.HashesPath(root)); err != nil {
		t.Fatal(err)
	}
	app := &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	if err := app.cmdUninstall([]string{"--dry-run"}); err == nil {
		t.Fatal("没有清单时必须拒绝卸载，而不是猜着删")
	}
}

func TestAblateRestoreRoundTrip(t *testing.T) {
	root, app := initProject(t)
	stateRoot := t.TempDir()
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", stateRoot)

	secret := "# my private spec\n"
	specFile := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	if err := os.WriteFile(specFile, []byte(secret), 0o644); err != nil {
		t.Fatal(err)
	}

	// ablate/restore 都用 --repo 显式锚定：ablate 会删掉 root 里的 .specrune，
	// restore 若靠 FindRepoRoot 向上爬，开发机的任意上级 .specrune（家目录、
	// 外层仓库）都会被误认为仓库根——环境链路不可假设。
	app.Stdout = &strings.Builder{}
	if err := app.cmdAblate([]string{"--yes", "--repo", root}); err != nil {
		t.Fatalf("ablate 失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal("ablate 之后 .specrune/ 应不存在")
	}
	if _, err := os.Stat(filepath.Join(root, ".pi")); !os.IsNotExist(err) {
		t.Fatal("ablate 之后 .pi/ 应不存在")
	}

	// restore
	if err := app.cmdRestore([]string{"--yes", "--repo", root}); err != nil {
		t.Fatalf("restore 失败: %v", err)
	}
	got, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatalf("还原后规范文件应存在: %v", err)
	}
	if string(got) != secret {
		t.Fatalf("用户数据未精确还原: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".pi", "agents")); err != nil {
		t.Fatalf("受管平台资产应被还原: %v", err)
	}
	if _, err := os.Stat(trellis.HashesPath(root)); err != nil {
		t.Fatalf("清单应被还原: %v", err)
	}
	// 事务必须已被清理。
	entries, _ := os.ReadDir(stateRoot)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".lock") {
			continue
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		t.Fatalf("还原后事务目录应当消失，残留: %s", e.Name())
	}
}

func TestAblateTwiceRefuses(t *testing.T) {
	_, app := initProject(t)
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
	app.Stdout = &strings.Builder{}
	if err := app.cmdAblate([]string{"--yes"}); err != nil {
		t.Fatal(err)
	}
	if err := app.cmdAblate([]string{"--dry-run"}); err == nil {
		t.Fatal("已处于消融状态时再 ablate 必须被拒绝")
	}
}

func TestRestoreWithoutTransactionIsNoop(t *testing.T) {
	_, app := initProject(t)
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdRestore([]string{"--yes"}); err != nil {
		t.Fatalf("没有事务时 restore 应当是 no-op，实际报错: %v", err)
	}
	if !strings.Contains(out.String(), "没有消融事务") {
		t.Fatalf("应给出「没有事务」的说明:\n%s", out.String())
	}
}

func TestAblateRequiresExternalStateRoot(t *testing.T) {
	root, app := initProject(t)
	_ = root
	// 事务根目录落在项目内 → 必须拒绝。
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", filepath.Join(root, "inside"))
	if err := app.cmdAblate([]string{"--yes"}); err == nil {
		t.Fatal("事务根目录落在项目内时必须拒绝")
	}
}

func TestNonInteractiveRefusesWithoutYes(t *testing.T) {
	_, app := initProject(t)
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
	// Stdin 不是终端 → 拿不到确认，必须失败而不是默认继续。
	if err := app.cmdAblate(nil); err == nil {
		t.Fatal("非交互 shell 里缺 --yes 时必须拒绝")
	}
	if err := app.cmdUninstall(nil); err == nil {
		t.Fatal("非交互 shell 里缺 --yes 时必须拒绝")
	}
}

func TestHomedirGuard(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("拿不到家目录")
	}
	app := &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: home}
	if err := app.cmdUninstall([]string{"--yes"}); err == nil {
		t.Fatal("在家目录里卸载必须被拒绝")
	}
	t.Setenv("TRELLIS_ALLOW_HOMEDIR", "1")
	// 加了旁路之后应当走正常出口（可能是「不是项目」，也可能是渲染计划），
	// 但绝不能再是闸门本身。这里不断言具体出口，因为家目录里到底有没有
	// .specrune/ 取决于机器，而这个测试只关心闸门。
	err = app.cmdUninstall([]string{"--dry-run"})
	if err != nil && strings.Contains(err.Error(), "拒绝在家目录里执行") {
		t.Fatalf("旁路之后不应再被闸门拦: %v", err)
	}
}

func TestCodexUpdateDoesNotClaimSkippedHooks(t *testing.T) {
	for _, content := range []string{`{broken`, `{"hooks":"wrong"}`, `{"hooks":{"SessionStart":"wrong"}}`} {
		t.Run(content, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, ".codex", "hooks.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := trellis.InitProject(root, trellis.InitParams{Developer: "alice", Platforms: []string{"codex"}}); err != nil {
				t.Fatal(err)
			}
			app := &App{Version: trellis.ScaffoldVersion, Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
			if err := app.cmdUpdate([]string{"--yes"}); err != nil {
				t.Fatal(err)
			}
			if trellis.LoadHashes(root)[".codex/hooks.json"] != "" {
				t.Fatal("update 认领了跳过的用户配置")
			}
			raw, err := os.ReadFile(path)
			if err != nil || string(raw) != content {
				t.Fatalf("用户配置改变: %s %v", raw, err)
			}
			if _, err := trellis.BuildManagedRemovalPlan(root, trellis.LoadHashes(root), trellis.BuildManagedRemovalPlanOptions{StrictPaths: true}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
