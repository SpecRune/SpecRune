package project

import (
	"path/filepath"
	"testing"

	"specrune/internal/install/assets"
)

import (
	"specrune/internal/disk"
	"specrune/internal/install"
	"specrune/internal/workflow"
)

// TestReinitDoesNotPolluteBaselineForEditedFile 锁住「重跑 init 不把用户改动刷成
// 哈希基线」：安装器的跳过分支曾无条件认领，InitializeHashes 随即重读磁盘写
// 哈希——用户改过的生成文件于是拿到一份「改动版基线」，后续 update 判成
// auto-update 静默覆盖。认领必须只在磁盘内容与本次模板一致时发生。
func TestReinitDoesNotPolluteBaselineForEditedFile(t *testing.T) {
	root := t.TempDir()
	params := InitParams{Developer: "alice"}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	// init 不再装技能；这里显式模拟一次项目 scope 安装，建立技能模板基线。
	rec := install.NewWriteRecorder()
	if _, err := install.InstallSharedSkills(root, false, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := install.InitializeHashes(root, install.InitializeHashesOptions{TrackedPaths: rec.Tracked()}); err != nil {
		t.Fatal(err)
	}
	if _, err := install.InstallSkills(install.SkillsOptions{Adapter: "opencode", Scope: install.SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	skill := assets.Skills()[0]
	rel := install.SharedSkillDir + "/" + skill.Name + "/" + skill.Rel
	abs := filepath.Join(root, filepath.FromSlash(rel))
	baseline := install.LoadHashes(root)[rel]
	if baseline == "" {
		t.Fatalf("显式安装技能后应记下 %s 的基线", rel)
	}

	const edited = "user edited agent"
	writeFile(t, abs, edited)
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, abs); got != edited {
		t.Errorf("重跑 init 改动了磁盘: %q", got)
	}
	if got := install.LoadHashes(root)[rel]; got != baseline {
		t.Errorf("重跑 init 污染了基线: %q -> %q", baseline, got)
	}
	if install.LoadHashes(root)[rel] == install.ComputeHash(edited) {
		t.Fatal("基线被换成了用户改动后的内容")
	}

	changes, err := install.AnalyzeChanges(root, install.MergeProjectSkillHashes(root, install.LoadHashes(root)), install.UpdateTemplateSet(root), nil)
	if err != nil {
		t.Fatal(err)
	}
	conflict := false
	for _, c := range changes.Conflict {
		if c.RelativePath == rel {
			conflict = true
		}
	}
	if !conflict {
		var auto []string
		for _, c := range changes.AutoUpdate {
			auto = append(auto, c.RelativePath)
		}
		t.Fatalf("%s 应落 Conflict（用户改过、基线未变），auto-update=%v", rel, auto)
	}
	if got := readFile(t, abs); got != edited {
		t.Errorf("分类过程不得改动磁盘: %q", got)
	}
}

// TestReinitDoesNotPolluteBaselineForEditedWorkflow 是上一条在 `.specrune/` 侧的
// 对偶：write 闭包的跳过分支曾无条件认领，InitializeHashes 的递归扫描随即重读
// 磁盘写哈希——用户改过的 workflow.md 于是拿到一份「改动版基线」，后续 update
// 判成 auto-update 静默覆盖。跳过时的认领必须只在磁盘内容与模板一致时发生，
// Merge 模式的递归扫描只刷新被认领的条目。
func TestReinitDoesNotPolluteBaselineForEditedWorkflow(t *testing.T) {
	root := t.TempDir()
	params := InitParams{Developer: "alice"}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	rel := disk.DirWorkflow + "/" + disk.FileWorkflowMD
	abs := filepath.Join(root, filepath.FromSlash(rel))
	baseline := install.LoadHashes(root)[rel]
	if baseline == "" {
		t.Fatalf("首次 init 应记下 %s 的基线", rel)
	}

	const edited = "# 用户改过的流程\n"
	writeFile(t, abs, edited)
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, abs); got != edited {
		t.Errorf("重跑 init 改动了磁盘: %q", got)
	}
	if got := install.LoadHashes(root)[rel]; got != baseline {
		t.Errorf("重跑 init 污染了基线: %q -> %q", baseline, got)
	}
	if install.LoadHashes(root)[rel] == install.ComputeHash(edited) {
		t.Fatal("基线被换成了用户改动后的内容")
	}

	changes, err := install.AnalyzeChanges(root, install.LoadHashes(root), install.UpdateTemplateSet(root), nil)
	if err != nil {
		t.Fatal(err)
	}
	conflict := false
	for _, c := range changes.Conflict {
		if c.RelativePath == rel {
			conflict = true
		}
	}
	if !conflict {
		var auto []string
		for _, c := range changes.AutoUpdate {
			auto = append(auto, c.RelativePath)
		}
		t.Fatalf("%s 应落 Conflict（用户改过、基线未变），auto-update=%v", rel, auto)
	}
}

// TestReinitDoesNotRefillRemovedWorkflowHash 锁住变体选择的哈希边界不被重跑
// init 撤销：`workflow --template tdd` 会移除 workflow.md 的清单条目（非 native
// 变体不得被 update 覆盖回 native），而递归扫描曾无条件把它按磁盘内容重新填回，
// update 随即判成 auto-update 把变体静默覆盖回 native。条目一旦移除，重跑 init
// 不得复活它；分类必须落 Conflict 交给用户。
func TestReinitDoesNotRefillRemovedWorkflowHash(t *testing.T) {
	root := t.TempDir()
	params := InitParams{Developer: "alice"}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	rel := disk.DirWorkflow + "/" + disk.FileWorkflowMD
	abs := filepath.Join(root, filepath.FromSlash(rel))

	writeFile(t, abs, workflow.TDDWorkflowMD())
	if err := install.RemoveHash(root, rel); err != nil {
		t.Fatal(err)
	}

	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}

	if _, ok := install.LoadHashes(root)[rel]; ok {
		t.Fatal("重跑 init 把非 native 变体的条目填回了清单——update 会把它静默覆盖回 native")
	}
	if got := readFile(t, abs); got != workflow.TDDWorkflowMD() {
		t.Errorf("重跑 init 改动了 tdd 变体: %q", got)
	}

	changes, err := install.AnalyzeChanges(root, install.LoadHashes(root), install.UpdateTemplateSet(root), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes.Conflict {
		if c.RelativePath == rel {
			return
		}
	}
	var auto []string
	for _, c := range changes.AutoUpdate {
		auto = append(auto, c.RelativePath)
	}
	t.Fatalf("%s 应落 Conflict（无基线，不得静默覆盖变体），auto-update=%v", rel, auto)
}
