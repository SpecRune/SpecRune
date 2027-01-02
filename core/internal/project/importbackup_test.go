package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/disk"
	"specrune/internal/install"
)

// import 备份/恢复的测试集中在「全量语义」上——与 lifecycle_test.go 的
// TestCreateBackupSkipsUserData 互为对偶：update 备份排用户领地，import
// 备份必须包含用户领地（接管前完整留档，恢复语义依赖全量快照）。

func TestCreateFullBackupIncludesUserData(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".pi/agents/a.md"), "managed")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "workflow.md"), "wf")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "tasks/01-01-x/task.json"), "{}")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "spec/frontend/index.md"), "spec")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "workspace/alice/journal-1.md"), "private")
	writeFile(t, filepath.Join(dir, ".cursor/rules/x.md"), "upstream")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*.md text\n")

	backup, err := CreateFullBackup(dir)
	if err != nil {
		t.Fatal(err)
	}
	if backup == "" {
		t.Fatal("有内容时必须建立备份")
	}
	// 目录名带 import- 段：与 updater 的 CreateBackup 同秒互撞会合并成
	// 一份被窄化的快照（update 排除用户领地），恢复语义悄悄破产。
	if base := filepath.Base(backup); !strings.HasPrefix(base, ".backup-import-") {
		t.Fatalf("import 备份目录名应带 import 段（与 updater 分家）: %s", base)
	}
	for _, rel := range []string{
		".pi/agents/a.md",
		filepath.Join(disk.DirWorkflow, "workflow.md"),
		filepath.Join(disk.DirWorkflow, "tasks/01-01-x/task.json"),
		filepath.Join(disk.DirWorkflow, "spec/frontend/index.md"),
		filepath.Join(disk.DirWorkflow, "workspace/alice/journal-1.md"),
		".cursor/rules/x.md",
		".gitattributes",
	} {
		if _, err := os.Stat(filepath.Join(backup, rel)); err != nil {
			t.Fatalf("import 备份应包含 %s: %v", rel, err)
		}
	}
}

func TestCreateFullBackupStillExcludesRegenerable(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "tasks/01-01-x/task.json"), "{}")
	// 嵌在受管目录内的可再生物必须被排除清单拦下。
	writeFile(t, filepath.Join(dir, ".pi/node_modules/pkg/index.js"), "dep")
	// import 日志建在备份之前（newImportLog 先于 CreateFullBackup）——
	// .state/ 若不排除，恢复 undo 的「备份里有→不删」判据失灵。
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, disk.DirState, "import-x.log"), "log")

	backup, err := CreateFullBackup(dir)
	if err != nil {
		t.Fatal(err)
	}
	if backup == "" {
		t.Fatal("有内容时必须建立备份")
	}
	if _, err := os.Stat(filepath.Join(backup, ".pi/node_modules/pkg/index.js")); !os.IsNotExist(err) {
		t.Fatal("受管目录内嵌 node_modules 不应进备份")
	}
	if _, err := os.Stat(filepath.Join(backup, disk.DirWorkflow, disk.DirState, "import-x.log")); !os.IsNotExist(err) {
		t.Fatal(".state/ 运行时数据不应进备份（否则恢复无法把它 undo）")
	}
}

func TestCreateFullBackupSameSecondReuse(t *testing.T) {
	// 备份目录名是秒级时间戳（backupTimestampLayout），本用例断言两次
	// 调用落进同一秒。这层前提对秒边界敏感：若首次调用正好落在秒末、
	// 第二次跨到下一秒，用例会在毫无代码改动时随机失败。故先对齐到
	// 整秒起点再跑，留出接近一整秒的余量；仍被调度长停顿拖过边界则重试。
	const attempts = 5
	for attempt := 1; ; attempt++ {
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))

		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, disk.DirWorkflow, "workflow.md"), "wf")

		first, err := CreateFullBackup(dir)
		if err != nil {
			t.Fatal(err)
		}
		// 模拟同秒二次 import：首次的补缺产物出现了。
		writeFile(t, filepath.Join(dir, ".gitattributes"), "*.md text\n")
		second, err := CreateFullBackup(dir)
		if err != nil {
			t.Fatal(err)
		}
		if first != second {
			if attempt < attempts {
				continue // 跨了秒边界，前提不成立，重来
			}
			t.Fatalf("同秒应复用同一备份目录：%s vs %s", first, second)
		}
		// 快照保持首次时刻：补缺产物不得混进「导入前」快照（否则恢复
		// undo 的「备份里有→不删」判据失灵，.gitattributes 恢复后残留）。
		if _, err := os.Stat(filepath.Join(second, ".gitattributes")); !os.IsNotExist(err) {
			t.Fatal("同秒复用不得补写首次快照之后出现的文件")
		}
		return
	}
}

func TestListBackupsOrdersNewestFirst(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		".backup-2026-10-01T00-00-00",
		".backup-2026-10-03T12-30-00",
		".backup-2026-10-02T23-59-59",
		"not-a-backup",
	} {
		if err := os.MkdirAll(filepath.Join(dir, disk.DirWorkflow, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := ListBackups(dir)
	if len(got) != 3 {
		t.Fatalf("应识别 3 个备份目录，得到 %d", len(got))
	}
	want := ".backup-2026-10-03T12-30-00"
	if got[0].Name != want {
		t.Fatalf("最新备份应排最前：want %s got %s", want, got[0].Name)
	}
	if got[0].When.Format(backupTimestampLayout) != "2026-10-03T12-30-00" {
		t.Fatalf("时间戳解析失败: %v", got[0].When)
	}
}

func TestRestoreBackupRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "workflow.md"), "原内容")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "tasks/01-01-x/task.json"), `{"id":"x"}`)

	backup, err := CreateFullBackup(dir)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(backup)

	// 导入「改坏」两个文件 + 留下补缺产物（.state/ 日志、新建的
	// .developer——备份里都没有）。
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "workflow.md"), "改动后")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "tasks/01-01-x/task.json"), "broken")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, disk.DirState, "import-x.log"), "log")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, disk.FileDeveloper), "name=x\n")

	dry, err := RestoreBackup(dir, name, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(dry.Restored) != 2 || len(dry.Failed) != 0 {
		t.Fatalf("dry-run 应列 2 个文件且零失败: %+v", dry)
	}
	if len(dry.Removed) != 2 { // .state/ 与 .developer（.gitattributes 现场没有）
		t.Fatalf("dry-run 应预览移除 2 个补缺产物: %+v", dry.Removed)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, disk.DirWorkflow, "workflow.md")); string(got) != "改动后" {
		t.Fatal("dry-run 不得写入")
	}
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, disk.DirState)); err != nil {
		t.Fatal("dry-run 不得移除")
	}

	res, err := RestoreBackup(dir, name, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Restored) != 2 || len(res.Failed) != 0 || len(res.Removed) != 2 {
		t.Fatalf("应回拷 2 个文件、移除 2 个补缺产物: %+v", res)
	}
	for _, c := range []struct{ path, want string }{
		{filepath.Join(disk.DirWorkflow, "workflow.md"), "原内容"},
		{filepath.Join(disk.DirWorkflow, "tasks/01-01-x/task.json"), `{"id":"x"}`},
	} {
		if got, _ := os.ReadFile(filepath.Join(dir, c.path)); string(got) != c.want {
			t.Fatalf("%s 应恢复为 %q，得到 %q", c.path, c.want, string(got))
		}
	}
	// undo：补缺产物随恢复移除（detect 判据归零——项目回到可导入状态）。
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, disk.DirState)); !os.IsNotExist(err) {
		t.Fatal("恢复应移除备份中不存在的 .state/")
	}
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, disk.FileDeveloper)); !os.IsNotExist(err) {
		t.Fatal("恢复应移除备份中不存在的 .developer")
	}
}

func TestRestoreBackupFailureDoesNotAbort(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "workflow.md"), "wf")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "tasks/01-01-x/task.json"), "{}")

	backup, err := CreateFullBackup(dir)
	if err != nil {
		t.Fatal(err)
	}

	// 在恢复目标处放一个与备份文件同名的**目录**：WriteFile 落进去必
	// 失败（EISDIR）——稳定复现「单文件失败不中断、进 Failed 清单」
	//（Windows 上对应被占用文件的 sharing violation）。
	blocked := filepath.Join(dir, disk.DirWorkflow, "tasks/01-01-x")
	if err := os.RemoveAll(blocked); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(blocked, "task.json/占位"), "目录占位")

	res, err := RestoreBackup(dir, filepath.Base(backup), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failed) == 0 || !strings.Contains(res.Failed[0], "task.json") {
		t.Fatalf("阻塞文件应进 Failed 清单: %+v", res)
	}
	if len(res.Restored) == 0 {
		t.Fatal("其余文件仍应回拷成功")
	}
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, "workflow.md")); err != nil {
		t.Fatal("非阻塞文件应已恢复")
	}
}

func TestRestoreBackupRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../..", ".backup-x/../../elsewhere", "plain"} {
		if _, err := RestoreBackup(dir, name, false); err == nil {
			t.Fatalf("非法备份名 %q 必须被拒绝", name)
		}
	}
}

func TestListBackupsEmptyWhenNoWorkflowDir(t *testing.T) {
	if got := ListBackups(t.TempDir()); len(got) != 0 {
		t.Fatalf("无 .specrune 时应返回空，得到 %d", len(got))
	}
}

// TestCreateFullBackupFailsLoudlyOnCopyError 钉「备份是清理删除的安全前提」：
// 复制失败必须整体报错。旧实现逐项吞错、甚至全部失败时返回 ("", nil)，
// 调用方据此继续执行清理——现场原件被删而备份缺件，--restore 回拷不到。
func TestCreateFullBackupFailsLoudlyOnCopyError(t *testing.T) {
	if install.IsWindows() {
		t.Skip("Windows 的 chmod 不构成读取屏障，无法注入复制失败")
	}
	dir := t.TempDir()
	locked := filepath.Join(dir, ".pi/agents/locked.md")
	writeFile(t, locked, "managed")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, "workflow.md"), "wf")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Skipf("无法收紧权限，跳过注入用例: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })

	if _, err := CreateFullBackup(dir); err == nil || !strings.Contains(err.Error(), "复制失败") {
		t.Fatalf("复制失败必须整体报错（清理不得执行），得到: %v", err)
	}
}

// TestCreateLegacyFullBackupIncludesLegacyTree 钉旧根备份：落在旧根内部、
// 含整树与根规则文件、排除可再生物。
func TestCreateLegacyFullBackupIncludesLegacyTree(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, disk.LegacyDirWorkflow, "workflow.md"), "wf")
	writeFile(t, filepath.Join(dir, disk.LegacyDirWorkflow, "tasks/01-01-x/task.json"), "{}")
	writeFile(t, filepath.Join(dir, disk.LegacyDirWorkflow, ".gitignore"), ".developer\n")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*.md text\n")
	writeFile(t, filepath.Join(dir, ".gitignore"), disk.LegacyDirWorkflow+"/tmp/\n")
	writeFile(t, filepath.Join(dir, ".dsh/plugin.js"), "{}")
	writeFile(t, filepath.Join(dir, ".cursor/rules/x.md"), "upstream")
	writeFile(t, filepath.Join(dir, ".pi/node_modules/pkg/index.js"), "dep")

	backup, err := CreateLegacyFullBackup(dir)
	if err != nil {
		t.Fatal(err)
	}
	if backup == "" {
		t.Fatal("有内容时必须建立备份")
	}
	if base := filepath.Base(backup); !strings.HasPrefix(base, ".backup-import-") {
		t.Fatalf("旧根备份目录名应带 import 段: %s", base)
	}
	// 备份落在旧根内部（随搬迁进入新根）。
	if filepath.Dir(backup) != filepath.Join(dir, disk.LegacyDirWorkflow) {
		t.Fatalf("旧根备份应落在 %s 内，得到 %s", disk.LegacyDirWorkflow, filepath.Dir(backup))
	}
	for _, rel := range []string{
		filepath.Join(disk.LegacyDirWorkflow, "workflow.md"),
		filepath.Join(disk.LegacyDirWorkflow, "tasks/01-01-x/task.json"),
		filepath.Join(disk.LegacyDirWorkflow, ".gitignore"),
		".gitattributes",
		".gitignore",
		".dsh/plugin.js",
		".cursor/rules/x.md",
	} {
		if _, err := os.Stat(filepath.Join(backup, rel)); err != nil {
			t.Fatalf("旧根备份应包含 %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(backup, ".pi/node_modules/pkg/index.js")); !os.IsNotExist(err) {
		t.Fatal("受管目录内嵌 node_modules 不应进备份")
	}
}

// TestMigrateLegacyWorkflowRename 钉整目录搬迁 + 内部子目录改名 + 幂等空转。
func TestMigrateLegacyWorkflowRename(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, disk.LegacyDirWorkflow, "workflow.md"), "wf")
	writeFile(t, filepath.Join(dir, disk.LegacyDirWorkflow, ".specrune/snapshots/a.json"), "{}")

	res, err := MigrateLegacyWorkflow(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "rename" {
		t.Fatalf("目标不存在应为 rename 模式，得到 %s", res.Mode)
	}
	if res.InternalDir != disk.DirWorkflow+"/"+disk.DirState {
		t.Fatalf("内部状态应改名 %s，得到 %q", disk.DirState, res.InternalDir)
	}
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, "workflow.md")); err != nil {
		t.Fatal("workflow.md 应已搬迁")
	}
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, disk.DirState, "snapshots/a.json")); err != nil {
		t.Fatal("内部状态应改名 .state")
	}
	if _, err := os.Stat(filepath.Join(dir, disk.LegacyDirWorkflow)); !os.IsNotExist(err) {
		t.Fatal("旧根应已消失")
	}

	again, err := MigrateLegacyWorkflow(dir)
	if err != nil || again.Mode != "" {
		t.Fatalf("无旧根应空转: mode=%q err=%v", again.Mode, err)
	}
}

// TestRestoreLegacyBackupRoundTrip 钉旧根备份恢复：回拷旧根整树、
// 移除 .specrune 搬迁产物、保留备份目录。
func TestRestoreLegacyBackupRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, disk.LegacyDirWorkflow, "workflow.md"), "original")
	writeFile(t, filepath.Join(dir, disk.LegacyDirWorkflow, ".gitignore"), ".developer\n")
	writeFile(t, filepath.Join(dir, ".gitattributes"), disk.LegacyDirWorkflow+"/x merge=union\n")

	backup, err := CreateLegacyFullBackup(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateLegacyWorkflow(dir); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(backup)
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, name, disk.LegacyDirWorkflow, "workflow.md")); err != nil {
		t.Fatal("备份应随搬迁落到新根下")
	}

	res, err := RestoreBackup(dir, name, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failed) != 0 {
		t.Fatalf("恢复不应有失败: %v", res.Failed)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, disk.LegacyDirWorkflow, "workflow.md")); string(got) != "original" {
		t.Fatalf("%s/workflow.md 应恢复为 original，得到 %q", disk.LegacyDirWorkflow, got)
	}
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, "workflow.md")); !os.IsNotExist(err) {
		t.Fatal("搬迁后的 .specrune/workflow.md 应移除")
	}
	if _, err := os.Stat(filepath.Join(dir, disk.DirWorkflow, name)); err != nil {
		t.Fatal("备份目录应保留")
	}
}

// TestRewriteLegacyRulesAndRuntime 钉随迁改写：根规则文件、内部命名空间行、
// 运行时指针与 .current-task。
func TestRewriteLegacyRulesAndRuntime(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".gitattributes"), disk.LegacyDirWorkflow+"/workspace/*/journal-*.md merge=union\n")
	writeFile(t, filepath.Join(dir, ".gitignore"), disk.LegacyDirWorkflow+"/tmp/\n")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, ".gitignore"), ".developer\n.specrune/\n")
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, disk.DirRuntime, "sessions", "s.json"),
		`{"current_task":"`+disk.LegacyDirWorkflow+`/tasks/01-01-x"}`)
	writeFile(t, filepath.Join(dir, disk.DirWorkflow, disk.FileCurrentTask), disk.LegacyDirWorkflow+"/tasks/01-01-x")

	if _, err := RewriteLegacyRules(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := RewriteLegacyRuntimeRefs(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".gitattributes")); !os.IsNotExist(err) {
		t.Fatal("只含已废弃 journal 归并规则的 .gitattributes 应被删除")
	}
	gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if !strings.Contains(string(gi), ".specrune/tmp/") {
		t.Fatalf(".gitignore 应改写:\n%s", gi)
	}
	igi, _ := os.ReadFile(filepath.Join(dir, disk.DirWorkflow, ".gitignore"))
	if !strings.Contains(string(igi), ".state/") || strings.Contains(string(igi), ".specrune/") {
		t.Fatalf("内部 .gitignore 应把 .specrune/ 改为 .state/:\n%s", igi)
	}
	rt, _ := os.ReadFile(filepath.Join(dir, disk.DirWorkflow, disk.DirRuntime, "sessions", "s.json"))
	if !strings.Contains(string(rt), ".specrune/tasks/01-01-x") || strings.Contains(string(rt), disk.LegacyDirWorkflow) {
		t.Fatalf("运行时指针应改写:\n%s", rt)
	}
	ct, _ := os.ReadFile(filepath.Join(dir, disk.DirWorkflow, disk.FileCurrentTask))
	if !strings.Contains(string(ct), ".specrune/tasks/01-01-x") {
		t.Fatalf(".current-task 应改写:\n%s", ct)
	}
}
