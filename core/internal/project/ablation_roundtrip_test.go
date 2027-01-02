package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/install"
)

func TestFingerprintPathKinds(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.md")
	writeFile(t, file, "hello")

	fp, err := FingerprintPath(file)
	if err != nil {
		t.Fatal(err)
	}
	if fp.Kind != PathFile || fp.Size != 5 {
		t.Fatalf("文件指纹不对: %#v", fp)
	}

	absent, err := FingerprintPath(filepath.Join(dir, "nope"))
	if err != nil || absent.Kind != PathAbsent {
		t.Fatalf("不存在的路径应得到 absent: %#v / %v", absent, err)
	}

	dirFp, err := FingerprintPath(dir)
	if err != nil || dirFp.Kind != PathDirectory || dirFp.SHA256 == "" {
		t.Fatalf("目录指纹不对: %#v / %v", dirFp, err)
	}

	// 目录内容变了，目录指纹必须变——只哈希文件名会让改动被漏掉。
	writeFile(t, filepath.Join(dir, "b.md"), "more")
	dirFp2, err := FingerprintPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirFp2.SHA256 == dirFp.SHA256 {
		t.Fatal("目录内容变化后目录指纹必须变化")
	}
}

func TestFingerprintsEqual(t *testing.T) {
	if !FingerprintsEqual(PathFingerprint{Kind: PathAbsent}, PathFingerprint{Kind: PathAbsent}) {
		t.Fatal("两个 absent 应相等")
	}
	if FingerprintsEqual(PathFingerprint{Kind: PathAbsent}, PathFingerprint{Kind: PathFile}) {
		t.Fatal("不同形态不能相等")
	}
	if !FingerprintsEqual(
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0644},
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0644},
	) {
		t.Fatal("同内容同权限的文件指纹应相等")
	}
	if FingerprintsEqual(
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0644},
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0755},
	) {
		t.Fatal("权限不同不应相等")
	}
}

func TestAblationRoundTrip(t *testing.T) {
	project := t.TempDir()
	stateRoot := t.TempDir()
	t.Setenv(AblationStateRootEnv, stateRoot)

	secret := "# my private spec\n"
	writeFile(t, filepath.Join(project, disk.DirWorkflow, "spec/backend/index.md"), secret)
	writeFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md"), "agent")

	hashes := install.TemplateHashes{
		".agents/skills/a/SKILL.md": install.ComputeHash("agent"),
	}
	if err := install.SaveHashes(project, hashes); err != nil {
		t.Fatal(err)
	}

	plan, err := install.BuildManagedRemovalPlan(project, hashes, install.BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatalf("建计划失败: %v", err)
	}
	entries, err := buildEntriesForTest(project, plan)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := StageAblationTransaction(StageAblationInput{
		ProjectRoot: project,
		Manifest:    hashes,
		Entries:     entries,
	}, StageAblationOptions{Version: "0.1.0"})
	if err != nil {
		t.Fatalf("暂存失败: %v", err)
	}
	if tx.State.Status != AblationPreparing {
		t.Fatalf("暂存后状态应为 preparing，实际 %s", tx.State.Status)
	}

	if install.WithinPath(tx.Paths.TransactionDir, project) {
		t.Fatal("事务目录绝不能落在项目内")
	}

	if err := os.RemoveAll(filepath.Join(project, disk.DirWorkflow)); err != nil {
		t.Fatal(err)
	}
	for _, d := range plan.Deletions {
		if isWorkflowPath(d.PosixPath) {
			continue
		}
		_ = os.Remove(d.AbsPath)
	}
	if err := VerifyAblatedState(tx); err != nil {
		t.Fatalf("消融校验失败: %v", err)
	}
	if err := TransitionAblationState(tx, AblationApplied); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(project, disk.DirWorkflow)); !os.IsNotExist(err) {
		t.Fatal(".specrune/ 应已被移除")
	}

	reloaded, err := LoadAblationTransaction(project)
	if err != nil || reloaded == nil {
		t.Fatalf("加载事务失败: %v", err)
	}
	if err := RestoreAblationTransaction(reloaded, RestoreAblationOptions{DeleteAfterRestore: true}); err != nil {
		t.Fatalf("还原失败: %v", err)
	}
	if got := readFile(t, filepath.Join(project, disk.DirWorkflow, "spec/backend/index.md")); got != secret {
		t.Fatalf("用户数据未精确还原: %q", got)
	}
	if got := readFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md")); got != "agent" {
		t.Fatalf("受管文件未还原: %q", got)
	}
	if _, err := os.Stat(reloaded.Paths.TransactionDir); !os.IsNotExist(err) {
		t.Fatal("还原后事务必须被删除")
	}
}

func TestRestoreDetectsConflict(t *testing.T) {
	project := t.TempDir()
	stateRoot := t.TempDir()
	t.Setenv(AblationStateRootEnv, stateRoot)

	writeFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md"), "agent")
	hashes := install.TemplateHashes{".agents/skills/a/SKILL.md": install.ComputeHash("agent")}

	plan, err := install.BuildManagedRemovalPlan(project, hashes, install.BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := buildEntriesForTest(project, plan)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := StageAblationTransaction(StageAblationInput{
		ProjectRoot: project,
		Manifest:    hashes,
		Entries:     entries,
	}, StageAblationOptions{Version: "0.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(project, ".agents/skills/a/SKILL.md"))
	if err := TransitionAblationState(tx, AblationApplied); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md"), "user recreated it")

	reloaded, err := LoadAblationTransaction(project)
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	err = RestoreAblationTransaction(reloaded, RestoreAblationOptions{DeleteAfterRestore: true})
	if err == nil {
		t.Fatal("存在冲突时还原必须失败")
	}
	if got := readFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md")); got != "user recreated it" {
		t.Fatalf("冲突时不得写入任何东西，实际内容: %q", got)
	}
}

func TestAssertExternalStateRoot(t *testing.T) {
	project := t.TempDir()
	if err := AssertExternalStateRoot(project, filepath.Join(project, "inside")); err == nil {
		t.Fatal("项目内的事务根目录必须被拒绝")
	}
	outside := t.TempDir()
	if err := AssertExternalStateRoot(project, outside); err != nil {
		t.Fatalf("项目外的位置应被接受: %v", err)
	}
}

func TestValidateAblationStateRejectsBadShape(t *testing.T) {
	base := func() AblationState {
		return AblationState{
			SchemaVersion:   AblationSchemaVersion,
			Status:          AblationPreparing,
			ProjectRoot:     "/p",
			ProjectKey:      "k",
			SpecruneVersion: "0.1.0",
			Capabilities:    []string{FullAblationCapability},
			CreatedAt:       "2026-01-01T00:00:00Z",
			Manifest:        map[string]string{},
			Entries: []AblationEntry{{
				RelativePath: ".specrune",
				Pre:          PathFingerprint{Kind: PathDirectory, SHA256: "a"},
				BackupPath:   "backup/.specrune",
			}},
		}
	}
	if err := validateAblationState(base()); err != nil {
		t.Fatalf("合法状态不应报错: %v", err)
	}
	bad := base()
	bad.Entries = nil
	if err := validateAblationState(bad); err == nil {
		t.Fatal("没有条目的事务必须被拒绝")
	}
	bad = base()
	bad.SpecruneVersion = ""
	if err := validateAblationState(bad); err == nil {
		t.Fatal("版本字段为空的事务必须被拒绝（归一后新键是唯一必需版本字段）")
	}
	bad = base()
	bad.Entries[0].RelativePath = "../escape"
	if err := validateAblationState(bad); err == nil {
		t.Fatal("逃出仓库的路径必须被拒绝")
	}
	bad = base()
	bad.Entries[0].BackupPath = "somewhere/else"
	if err := validateAblationState(bad); err == nil {
		t.Fatal("备份路径必须与项目路径匹配")
	}
}

// buildEntriesForTest 复用 CLI 层的建条目逻辑的等价实现。
//
// 这里不能直接用 cli 包的私有函数（会形成循环依赖），所以按同样的规则
// 重新实现一遍：删除项 → 期望 absent。
func buildEntriesForTest(projectRoot string, plan *install.ManagedRemovalPlan) ([]AblationEntry, error) {
	var entries []AblationEntry
	seen := map[string]bool{}
	add := func(rel string, pre, expected PathFingerprint) {
		if seen[rel] {
			return
		}
		seen[rel] = true
		e := AblationEntry{RelativePath: rel, Pre: pre, ExpectedAblated: expected}
		if pre.Kind != PathAbsent {
			e.BackupPath = "backup/" + rel
		}
		entries = append(entries, e)
	}
	for _, d := range plan.Deletions {
		if isWorkflowPath(d.PosixPath) {
			continue
		}
		pre, err := FingerprintPath(d.AbsPath)
		if err != nil {
			return nil, err
		}
		add(d.PosixPath, pre, PathFingerprint{Kind: PathAbsent})
	}
	pre, err := FingerprintPath(filepath.Join(projectRoot, disk.DirWorkflow))
	if err != nil {
		return nil, err
	}
	add(disk.DirWorkflow, pre, PathFingerprint{Kind: PathAbsent})
	return entries, nil
}

func isWorkflowPath(p string) bool {
	return p == disk.DirWorkflow || strings.HasPrefix(p, disk.DirWorkflow+"/")
}
