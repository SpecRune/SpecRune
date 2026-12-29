package cli

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 本文件是对四个生命周期命令的端到端冒烟。
//
// 覆盖面刻意宽而不断言细节：这四个命令之间的交互（清单 → 计划 → 事务 → 还原）
// 是最容易在局部测试全绿的情况下整体坏掉的地方，而那种坏法的后果是删用户文件。

func initProject(t *testing.T) (string, *App) {
	t.Helper()
	root := t.TempDir()
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	return root, &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
}

// createTestTask 创建供会话/钩子路由测试使用的夹具任务（不绑定会话）。
func createTestTask(t *testing.T, root string) string {
	t.Helper()
	res, err := specrune.CreateTask(root, specrune.CreateParams{
		Title:       "Fixture task",
		Description: "Fixture task for session and hook routing tests",
		Slug:        "fixture-task",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("创建夹具任务失败: %v", err)
	}
	path := filepath.Join(res.TaskDir, specrune.FileTaskJSON)
	data, err := specrune.ReadJSONMap(path)
	if err != nil {
		t.Fatalf("读取夹具 task.json 失败: %v", err)
	}
	data["id"] = res.DirName
	data["name"] = res.DirName
	if err := specrune.WriteTaskJSON(path, data); err != nil {
		t.Fatalf("改写夹具 task.json 失败: %v", err)
	}
	if err := specrune.SetTaskDecomposeReason(res.TaskDir, "测试夹具：单点改动，不拆分"); err != nil {
		t.Fatalf("设置夹具拆分理由失败: %v", err)
	}
	return res.DirName
}

func TestUpdateDevBuildKeepsVersionStamp(t *testing.T) {
	root, _ := initProject(t)
	// 项目上次由 v0.3.0 发布版同步；随后一个忘了注 ldflags 的开发构建（main.go
	// 兜底 0.1.0-dev）跑 update：既不能被降级闸门挡住，也不能把占位符写进版本戳。
	if err := specrune.WriteInstalledVersion(root, "v0.3.0"); err != nil {
		t.Fatal(err)
	}
	app := &App{Version: "0.1.0-dev", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	if err := app.cmdUpdate([]string{"--force"}); err != nil {
		t.Fatalf("开发构建不应被降级闸门拒绝: %v", err)
	}
	if got := specrune.ReadInstalledVersion(root); got != "v0.3.0" {
		t.Fatalf("占位符版本不得写入版本戳，戳被改成 %q", got)
	}
}

func TestUpdateRefusesDowngrade(t *testing.T) {
	root, app := initProject(t)
	if err := specrune.WriteInstalledVersion(root, "v9.9.9"); err != nil {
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
	isolateSkillsHome(t)
	seedProjectSkills(t, root)
	rel := filepath.Join(".agents", "skills", "specrune-review", "SKILL.md")
	if err := os.Remove(filepath.Join(root, rel)); err != nil {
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
	if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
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
	hashes := specrune.LoadHashes(root)
	if err := specrune.UpdateHashes(root, map[string]string{".specrune/config.yaml": "stale"}); err != nil {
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
	isolateSkillsHome(t)
	seedProjectSkills(t, root)
	var out strings.Builder
	app.Stdout = &out
	// 绕过「未提交用户数据」闸门：这个临时目录不是 git 仓库时不会触发，
	// 但显式设置更稳定。
	t.Setenv(envAllowDirtyUninstall, "1")
	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal(".specrune/ 必须被移除")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills")); !os.IsNotExist(err) {
		t.Fatal(".agents/skills 里的受管文件删完之后目录也应被清理")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); err != nil {
		t.Fatal(".agents 是受管根，即使为空也不能删")
	}
}

func TestUninstallRemovesSharedSkills(t *testing.T) {
	root := t.TempDir()
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	isolateSkillsHome(t)
	seedProjectSkills(t, root)
	app := &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	t.Setenv(envAllowDirtyUninstall, "1")
	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills")); !os.IsNotExist(err) {
		t.Fatal(".agents/skills 里的共享技能删完之后目录也应被清理")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); err != nil {
		t.Fatal(".agents 是受管根，即使为空也不能删")
	}
}

func TestUninstallRefusesWithoutManifest(t *testing.T) {
	root, _ := initProject(t)
	if err := os.Remove(specrune.HashesPath(root)); err != nil {
		t.Fatal(err)
	}
	app := &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	if err := app.cmdUninstall([]string{"--dry-run"}); err == nil {
		t.Fatal("没有清单时必须拒绝卸载，而不是猜着删")
	}
}

func TestAblateRestoreRoundTrip(t *testing.T) {
	root, app := initProject(t)
	isolateSkillsHome(t)
	seedProjectSkills(t, root)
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
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills")); !os.IsNotExist(err) {
		t.Fatal("ablate 之后 .agents/skills 应不存在")
	}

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
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills")); err != nil {
		t.Fatalf("受管共享技能应被还原: %v", err)
	}
	if _, err := os.Stat(specrune.HashesPath(root)); err != nil {
		t.Fatalf("清单应被还原: %v", err)
	}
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
	t.Setenv(envAllowHomedir, "1")
	// 加了旁路之后应当走正常出口（可能是「不是项目」，也可能是渲染计划），
	// 但绝不能再是闸门本身。这里不断言具体出口，因为家目录里到底有没有
	// .specrune/ 取决于机器，而这个测试只关心闸门。
	err = app.cmdUninstall([]string{"--dry-run"})
	if err != nil && strings.Contains(err.Error(), "拒绝在家目录里执行") {
		t.Fatalf("旁路之后不应再被闸门拦: %v", err)
	}
}

const legacyContinueSkill = "# legacy continue skill\n"

// setupPendingMigration 造一个「项目版本落后、磁盘上还留着旧技能路径」的项目：
// v0.7.4 → v0.7.5 之间有一条 .agents/skills/specrune-continue → specrune-next 的重命名迁移。
//
// recordHash 决定迁移进入 Auto（清单记过、未改动）还是 Confirm（无从证明未改动）。
// 两种分类分别覆盖默认自动执行与非交互回落「先备份再执行」。
func setupPendingMigration(t *testing.T, recordHash bool) (root string, app *App) {
	t.Helper()
	return setupPendingMigrationAt(t, ".agents/skills/specrune-continue/SKILL.md", recordHash)
}

// setupPendingMigrationAt 在指定旧路径上装迁移夹具。非交互回落需要文件级迁移：
// `IsTemplateModified` 读不了目录，目录级迁移会按「未改动」归入 Auto。
func setupPendingMigrationAt(t *testing.T, oldRel string, recordHash bool) (root string, app *App) {
	t.Helper()
	root, _ = initProject(t)
	if err := specrune.WriteInstalledVersion(root, "v0.7.4"); err != nil {
		t.Fatal(err)
	}
	oldAbs := filepath.Join(root, filepath.FromSlash(oldRel))
	if err := os.MkdirAll(filepath.Dir(oldAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldAbs, []byte(legacyContinueSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	if recordHash {
		if err := specrune.UpdateHashes(root, map[string]string{oldRel: legacyContinueSkill}); err != nil {
			t.Fatal(err)
		}
	}
	return root, &App{
		Version: "0.7.5", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
		Stdin: strings.NewReader(""), Cwd: root,
	}
}

// TestUpdateAppliesPendingMigrationsWithoutFlag 钉住核心变更：项目版本落后、
// 存在待处理迁移时，不传 --migrate 也会执行迁移并推进版本戳。
func TestUpdateAppliesPendingMigrationsWithoutFlag(t *testing.T) {
	// 夹具前提：v0.7.4 → 0.7.5 区间内必须真有迁移项，否则这条用例只证明普通
	// 升级能跑，证明不了「待处理迁移默认执行」。
	if pending := specrune.MigrationsForVersion("v0.7.4", "0.7.5"); len(pending) == 0 {
		t.Fatal("夹具前提失效：v0.7.4 → 0.7.5 之间应存在迁移项")
	}

	root, app := setupPendingMigration(t, true)
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("update 不应再要求 --migrate: %v", err)
	}

	newRel := ".agents/skills/specrune-next/SKILL.md"
	newAbs := filepath.Join(root, filepath.FromSlash(newRel))
	if _, err := os.Stat(newAbs); err != nil {
		t.Fatalf("待处理迁移应默认执行，目标 %s 应存在: %v", newRel, err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(".agents/skills/specrune-continue"))); !os.IsNotExist(err) {
		t.Fatalf("迁移源应被搬走，实际仍存在（err=%v）", err)
	}
	out := app.Stdout.(*strings.Builder).String()
	if !strings.Contains(out, "迁移完成") || !strings.Contains(out, "重命名 1") {
		t.Fatalf("输出应报告迁移已执行:\n%s", out)
	}
	if got := specrune.ReadInstalledVersion(root); got != "0.7.5" {
		t.Fatalf("版本戳应推进到 0.7.5，实际 %q", got)
	}
}

// TestUpdateRenameDirThenRenameKeepsUpdateAlive 锁住真实存量现场：同一批里既有
// v0.1.1 的 `.pi/skills → .agents/skills` 目录迁移，又有 v0.7.5 的
// `.pi/skills/specrune-continue → .pi/skills/specrune-next` 改名。目录先搬走后，
// 改名项必须按新根执行——仍按旧路径 os.Rename 会 ENOENT 中断整条 update。
func TestUpdateRenameDirThenRenameKeepsUpdateAlive(t *testing.T) {
	root, app := setupPendingMigrationAt(t, ".pi/skills/specrune-continue/SKILL.md", true)
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("目录迁移 + 改名迁移同批时 update 必须成功: %v", err)
	}

	newRel := ".agents/skills/specrune-next/SKILL.md"
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(newRel))); err != nil {
		t.Fatalf("改名应落在目录迁移后的新根 %s: %v", newRel, err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(".pi/skills"))); !os.IsNotExist(err) {
		t.Fatalf("旧技能根应消失（err=%v）", err)
	}
	if got := specrune.ReadInstalledVersion(root); got != "0.7.5" {
		t.Fatalf("版本戳应推进到 0.7.5，实际 %q", got)
	}
}

// TestUpdateReportsMigrationConflictAtNoopExit 锁住「无事可做」出口的冲突提示：
// 迁移冲突没有可执行内容，不计入 hasPendingMigrations，update 会走到提前返回；
// 但新旧路径都在意味着需要人工处置，出口文案必须说出来，不能被读成「全部处理完毕」。
func TestUpdateReportsMigrationConflictAtNoopExit(t *testing.T) {
	const newRel = ".pi/prompts/specrune-next.md"
	root, app := setupPendingMigrationAt(t, ".pi/prompts/specrune-continue.md", false)
	// 目标已存在且内容不是模板 → 冲突。旧路径刻意不记哈希，确保它不会落进 Auto。
	newAbs := filepath.Join(root, filepath.FromSlash(newRel))
	if err := os.WriteFile(newAbs, []byte("# 用户已有的 next\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("仅有冲突迁移时 update 不应失败: %v", err)
	}
	if out := app.Stdout.(*strings.Builder).String(); !strings.Contains(out, "仍有迁移冲突需手工处理") {
		t.Fatalf("退出输出必须提示手工处理迁移冲突:\n%s", out)
	}
	// 提示不改变版本戳语义：冲突场景仍推进（req:prd 的 Out of Scope）。
	if got := specrune.ReadInstalledVersion(root); got != "0.7.5" {
		t.Fatalf("仅有冲突迁移时版本戳仍应推进到 0.7.5，实际 %q", got)
	}
	// 冲突两侧都留给用户：update 不替用户二选一。
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(".pi/prompts/specrune-continue.md"))); err != nil {
		t.Fatalf("冲突迁移的源不得被搬走: %v", err)
	}
	raw, err := os.ReadFile(newAbs)
	if err != nil {
		t.Fatalf("冲突迁移的目标不得被删除: %v", err)
	}
	if string(raw) != "# 用户已有的 next\n" {
		t.Fatalf("冲突迁移的目标内容不得被改写: %q", raw)
	}

	// 冲突不再只报告一次：源一直在，下一轮 update 仍必须重新发现并报告，
	// 否则用户会以为「已经是最新的」之后旧路径就可以不管了。
	app.Stdout.(*strings.Builder).Reset()
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("第二次 update 不应失败: %v", err)
	}
	if out := app.Stdout.(*strings.Builder).String(); !strings.Contains(out, "仍有迁移冲突需手工处理") {
		t.Fatalf("冲突必须在下一轮 update 继续报告:\n%s", out)
	}
}

// TestUpdateDryRunShowsPendingMigrationsWithoutWriting 钉住 dry-run 语义：
// 迁移计划照常展示，但不搬文件、不建备份、不推进版本戳。
func TestUpdateDryRunShowsPendingMigrationsWithoutWriting(t *testing.T) {
	root, app := setupPendingMigration(t, true)
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatalf("update --dry-run 失败: %v", err)
	}

	oldRel := ".agents/skills/specrune-continue/SKILL.md"
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(oldRel))); err != nil {
		t.Fatalf("dry-run 不得搬走迁移源: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(".agents/skills/specrune-next/SKILL.md"))); !os.IsNotExist(err) {
		t.Fatalf("dry-run 不得写出迁移目标（err=%v）", err)
	}
	if got := specrune.ReadInstalledVersion(root); got != "v0.7.4" {
		t.Fatalf("dry-run 不得推进版本戳，实际 %q", got)
	}
	if backups, _ := filepath.Glob(filepath.Join(root, ".specrune", ".backup-*")); len(backups) > 0 {
		t.Fatalf("dry-run 不得建立备份，实际 %v", backups)
	}
	out := app.Stdout.(*strings.Builder).String()
	if !strings.Contains(out, "分析迁移") || !strings.Contains(out, "将自动迁移") {
		t.Fatalf("dry-run 应展示迁移计划:\n%s", out)
	}
}

// TestUpdateMigrationNonInteractiveFallsBackToBackup 钉住非交互 -y 的迁移回落：
// 拿不到逐条选择时按默认「先备份再执行」，并在目标旁留下 .backup。
func TestUpdateMigrationNonInteractiveFallsBackToBackup(t *testing.T) {
	// 文件级迁移才能进入 Confirm（目录没有内容哈希可读）；清单里没有旧路径哈希，
	// 分类因此必须走「需要确认」。
	root, app := setupPendingMigrationAt(t, ".pi/prompts/specrune-continue.md", false)
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("非交互 -y 应回落备份执行，实际报错: %v", err)
	}
	assertMigrationFellBackToBackup(t, root)
}

// 同一条回落，stdin 换成空设备：跟随链 spawn `update --yes` 时不设 cmd.Stdin，
// 子进程拿到的正是 os.DevNull。它按字符设备位会被判成终端，update 于是进入交互
// 表单并挂死——这条用例钉住「空设备也是非交互」。
func TestUpdateNullDeviceStdinFallsBackToBackup(t *testing.T) {
	root, app := setupPendingMigrationAt(t, ".pi/prompts/specrune-continue.md", false)
	devnull, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = devnull.Close() })
	app.Stdin = devnull

	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("空设备 stdin 下 -y 应回落备份执行，实际报错: %v", err)
	}
	assertMigrationFellBackToBackup(t, root)
}

// 冲突路径同理：stdin 是空设备时不进六选一，按最安全的跳过处理并告警，输出里
// 不留任何转义序列——挂死时的 auto-update.log 就是被 ESC[J 帧写满的。
func TestUpdateNullDeviceStdinSkipsConflicts(t *testing.T) {
	root, app := initProject(t)
	wf := filepath.Join(root, ".specrune", "workflow.md")
	raw, err := os.ReadFile(wf)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wf, append(raw, []byte("\n\n# my own note\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	devnull, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = devnull.Close() })
	app.Stdin = devnull

	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("空设备 stdin 下冲突应跳过后完成，实际报错: %v", err)
	}

	after, err := os.ReadFile(wf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after), "my own note") {
		t.Fatal("空设备 stdin 下冲突文件应跳过，不得覆盖用户的改动")
	}
	stdout := app.Stdout.(*strings.Builder).String()
	stderr := app.Stderr.(*strings.Builder).String()
	if !strings.Contains(stdout, "跳过: "+workflowHashKey) {
		t.Fatalf("输出应报告冲突被跳过:\n%s", stdout)
	}
	if !strings.Contains(stderr, "有冲突文件被跳过") {
		t.Fatalf("跳过必须告警，stderr 实际:\n%s", stderr)
	}
	for name, out := range map[string]string{"stdout": stdout, "stderr": stderr} {
		if strings.Contains(out, "\x1b[") {
			t.Fatalf("%s 含转义序列，非交互路径不得进入表单:\n%q", name, out)
		}
	}
	if got := specrune.ReadInstalledVersion(root); got != app.Version {
		t.Fatalf("升级完成后版本戳应为 %q，实际 %q", app.Version, got)
	}
}

func assertMigrationFellBackToBackup(t *testing.T, root string) {
	t.Helper()
	newAbs := filepath.Join(root, filepath.FromSlash(".pi/prompts/specrune-next.md"))
	raw, err := os.ReadFile(newAbs)
	if err != nil {
		t.Fatalf("迁移目标应存在: %v", err)
	}
	if string(raw) != legacyContinueSkill {
		t.Fatalf("迁移后内容应保持不变，实际 %q", raw)
	}
	backup, err := os.ReadFile(newAbs + ".backup")
	if err != nil {
		t.Fatalf("非交互回落应留下 .backup: %v", err)
	}
	if string(backup) != legacyContinueSkill {
		t.Fatalf(".backup 应保存迁移前内容，实际 %q", backup)
	}
}

// TestUpdateAcceptsDeprecatedMigrateFlag 确认废弃旗标是 no-op：
// 不在 boolFlags 名单里的 --migrate 落成未知布尔，不报错、行为与省略一致。
func TestUpdateAcceptsDeprecatedMigrateFlag(t *testing.T) {
	root, app := setupPendingMigration(t, true)
	if err := app.cmdUpdate([]string{"--yes", "--migrate"}); err != nil {
		t.Fatalf("废弃的 --migrate 不应报错: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(".agents/skills/specrune-next/SKILL.md"))); err != nil {
		t.Fatalf("传入 --migrate 时迁移仍应执行: %v", err)
	}
}

// TestUpdateMigrationBatchFlagsPreserveSemantics 钉住迁移队列的批处理语义：
// --force 直接执行（不留就地 .backup），--skip-all 跳过（源保留、目标不建，
// 下次 update 仍会重新发现它）。
func TestUpdateMigrationBatchFlagsPreserveSemantics(t *testing.T) {
	const oldRel = ".pi/prompts/specrune-continue.md"
	const newRel = ".pi/prompts/specrune-next.md"

	t.Run("force", func(t *testing.T) {
		root, app := setupPendingMigrationAt(t, oldRel, false)
		if err := app.cmdUpdate([]string{"--force"}); err != nil {
			t.Fatalf("update --force 失败: %v", err)
		}
		newAbs := filepath.Join(root, filepath.FromSlash(newRel))
		if _, err := os.Stat(newAbs); err != nil {
			t.Fatalf("--force 应直接执行迁移: %v", err)
		}
		if _, err := os.Stat(newAbs + ".backup"); !os.IsNotExist(err) {
			t.Fatalf("--force 是「直接执行」，不该留就地 .backup（err=%v）", err)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(oldRel))); !os.IsNotExist(err) {
			t.Fatalf("--force 后迁移源应被搬走（err=%v）", err)
		}
	})

	t.Run("skip-all", func(t *testing.T) {
		root, app := setupPendingMigrationAt(t, oldRel, false)
		if err := app.cmdUpdate([]string{"--skip-all"}); err != nil {
			t.Fatalf("update --skip-all 失败: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(oldRel))); err != nil {
			t.Fatalf("--skip-all 应保留迁移源: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(newRel))); !os.IsNotExist(err) {
			t.Fatalf("--skip-all 不该写出迁移目标（err=%v）", err)
		}
		// 跳过不等于遗忘：版本戳照常推进，但源还在，下次 update 的
		// CollectOrphanedMigrations 会重新发现它。
		if got := specrune.ReadInstalledVersion(root); got != "0.7.5" {
			t.Fatalf("跳过后版本戳仍应推进，实际 %q", got)
		}
		if out := app.Stdout.(*strings.Builder).String(); !strings.Contains(out, "迁移完成") || !strings.Contains(out, "跳过") {
			t.Fatalf("输出应报告迁移被跳过:\n%s", out)
		}
	})
}

// TestUpdateLeavesLegacyPlatformFilesAlone：旧项目清单里残留平台键时，update
// 只把「追不到当前分发来源」的键当孤儿剪掉，磁盘文件一字不动。平台安装层已迁
// 到 plugins/，CLI 不再认领、改写或删除这些路径——把它们带走才是回归。
func TestUpdateLeavesLegacyPlatformFilesAlone(t *testing.T) {
	files := map[string]string{
		".codex/hooks.json":             `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"my-hook"}]}]}}`,
		".pi/settings.json":             `{"extensions":["./extensions/mine.ts"],"model":"opus"}`,
		".opencode/plugins/specrune.ts": "old plugin copy\n",
	}
	root := t.TempDir()
	legacy := specrune.TemplateHashes{}
	for rel, content := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		legacy[rel] = specrune.ComputeHash(content)
	}
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	// 模拟旧 CLI 装过项目级插件的项目：清单里有平台条目。
	hashes := specrune.LoadHashes(root)
	maps.Copy(hashes, legacy)
	if err := specrune.SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}

	app := &App{Version: specrune.ScaffoldVersion, Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: root}
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("update 不应因旧平台键失败: %v", err)
	}

	for rel, want := range files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || string(raw) != want {
			t.Fatalf("update 改动了旧平台文件 %s: %q %v", rel, raw, err)
		}
	}
	after := specrune.LoadHashes(root)
	for rel := range files {
		if after[rel] != "" {
			t.Errorf("update 仍把旧平台路径 %s 当受管资产（它会变成 uninstall 的 unlink 授权）", rel)
		}
	}
	if _, err := specrune.BuildManagedRemovalPlan(root, after, specrune.BuildManagedRemovalPlanOptions{StrictPaths: true}); err != nil {
		t.Fatalf("清理后的清单应能生成严格删除计划: %v", err)
	}
}

// TestUpdateCleansBootstrapAfterRename：端到端锁住 bootstrap 改名迁移的两个安装落位。
// 旧 bootstrap 目录与新的 setup 目录同时存在时，只删旧目录，目标内容不动。
func TestUpdateCleansBootstrapAfterRename(t *testing.T) {
	root, app := initProject(t)
	isolateSkillsHome(t)
	seedProjectSkills(t, root)
	if err := specrune.WriteInstalledVersion(root, "0.8.3"); err != nil {
		t.Fatal(err)
	}
	app.Version = "0.8.4"

	setupSkill := filepath.Join(root, ".agents", "skills", "specrune-setup", "SKILL.md")
	setupBody, err := os.ReadFile(setupSkill)
	if err != nil {
		t.Fatalf("读当前 setup 技能失败: %v", err)
	}

	const legacyBody = "# legacy spec-bootstrap skill\n"
	roots := []string{".agents/skills", ".pi/skills"}
	for _, skillsRoot := range roots {
		oldRel := skillsRoot + "/specrune-spec-bootstrap/SKILL.md"
		oldAbs := filepath.Join(root, filepath.FromSlash(oldRel))
		if err := os.MkdirAll(filepath.Dir(oldAbs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(oldAbs, []byte(legacyBody), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := specrune.UpdateHashes(root, map[string]string{oldRel: legacyBody}); err != nil {
			t.Fatal(err)
		}
		if skillsRoot != ".agents/skills" {
			newAbs := filepath.Join(root, filepath.FromSlash(skillsRoot+"/specrune-setup/SKILL.md"))
			if err := os.MkdirAll(filepath.Dir(newAbs), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(newAbs, setupBody, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("update 失败: %v", err)
	}

	for _, skillsRoot := range roots {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(skillsRoot+"/specrune-spec-bootstrap"))); !os.IsNotExist(err) {
			t.Errorf("%s 下的旧 bootstrap 目录应被清理（err=%v）", skillsRoot, err)
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(skillsRoot+"/specrune-setup/SKILL.md")))
		if err != nil {
			t.Errorf("%s 下的新 setup 目录应保留: %v", skillsRoot, err)
			continue
		}
		if string(raw) != string(setupBody) {
			t.Errorf("%s 下的 setup 内容被改动", skillsRoot)
		}
	}
}

// TestUpdateUnknownVersionChecksOrphanedMigrations：`.version` 缺失时版本区间迁移为空，
// 但历史迁移源检查仍必须执行——否则旧路径在 unknown 项目上永久残留。
func TestUpdateUnknownVersionChecksOrphanedMigrations(t *testing.T) {
	root, app := setupPendingMigration(t, true)
	if err := os.Remove(filepath.Join(root, ".specrune", ".version")); err != nil {
		t.Fatal(err)
	}
	if err := app.cmdUpdate([]string{"--yes"}); err != nil {
		t.Fatalf("unknown 版本下 update 不应失败: %v", err)
	}

	out := app.Stdout.(*strings.Builder).String()
	if !strings.Contains(out, "项目版本未知") {
		t.Fatalf("unknown 版本必须给出提示:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(".agents/skills/specrune-next/SKILL.md"))); err != nil {
		t.Fatalf("unknown 版本下仍应执行历史迁移: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(".agents/skills/specrune-continue"))); !os.IsNotExist(err) {
		t.Fatalf("旧源应已被迁移（err=%v）", err)
	}
}
