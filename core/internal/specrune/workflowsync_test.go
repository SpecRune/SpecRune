package specrune

// workflow sync 的守护：只追加缺失块、保留用户内容、重复运行不重复追加。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

func writeWorkflowForSync(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o700); err != nil {
		t.Fatalf("建 .specrune: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD), []byte(content), 0o600); err != nil {
		t.Fatalf("写 workflow.md: %v", err)
	}
	return root
}

func dropStateBlocks(t *testing.T, content string, names ...string) string {
	t.Helper()
	drop := make(map[string]bool, len(names))
	for _, name := range names {
		drop[name] = true
	}
	var b strings.Builder
	last := 0
	for _, blk := range workflow.FindStateBlocks(content) {
		if !drop[blk.Name] {
			continue
		}
		b.WriteString(content[last:blk.Start])
		last = blk.End
	}
	b.WriteString(content[last:])
	return b.String()
}

func TestPlanWorkflowSyncFindsMissingBlocksInTemplateOrder(t *testing.T) {
	oldTpl := dropStateBlocks(t, workflow.DefaultWorkflowMD(),
		workflow.StatusInProgressImplementInline, workflow.StatusInProgressCheckInline)
	root := writeWorkflowForSync(t, oldTpl)

	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		t.Fatalf("PlanWorkflowSync: %v", err)
	}
	want := []string{workflow.StatusInProgressImplementInline, workflow.StatusInProgressCheckInline}
	if strings.Join(plan.Missing, ",") != strings.Join(want, ",") {
		t.Fatalf("缺失块 = %v, want %v（应按 native 模板顺序）", plan.Missing, want)
	}
	if !strings.Contains(plan.Append, workflow.WorkflowSyncComment) {
		t.Errorf("追加内容缺迁移注释 %q:\n%s", workflow.WorkflowSyncComment, plan.Append)
	}
	for _, name := range want {
		if !strings.Contains(plan.Append, "[workflow-state:"+name+"]") ||
			!strings.Contains(plan.Append, "[/workflow-state:"+name+"]") {
			t.Errorf("追加内容缺 %s 块:\n%s", name, plan.Append)
		}
	}
}

func TestApplyWorkflowSyncAppendsOnlyMissingBlocksAndIsIdempotent(t *testing.T) {
	oldTpl := dropStateBlocks(t, workflow.DefaultWorkflowMD(),
		workflow.StatusInProgressImplementInline, workflow.StatusInProgressCheckInline)
	const userNote = "\n# my own note\n"
	root := writeWorkflowForSync(t, oldTpl+userNote)
	path := filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD)

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(before), "[workflow-state:"+workflow.StatusInProgressImplementInline+"]") {
		t.Fatal("前置条件不成立：待补块仍在文件里")
	}

	applied, err := workflow.ApplyWorkflowSync(root)
	if err != nil {
		t.Fatalf("ApplyWorkflowSync: %v", err)
	}
	if len(applied.Missing) != 2 {
		t.Fatalf("追加块数 = %v, want 2 块", applied.Missing)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(after)
	if !strings.HasPrefix(got, string(before)) {
		t.Error("sync 改动了已有内容；迁移必须只是追加")
	}
	if !strings.Contains(got, userNote) {
		t.Error("用户正文被覆盖")
	}
	for _, name := range []string{workflow.StatusInProgressImplementInline, workflow.StatusInProgressCheckInline} {
		if n := strings.Count(got, "[workflow-state:"+name+"]"); n != 1 {
			t.Errorf("%s 开块 %d 处，want 1", name, n)
		}
	}

	second, err := workflow.ApplyWorkflowSync(root)
	if err != nil {
		t.Fatalf("第二次 ApplyWorkflowSync: %v", err)
	}
	if second.HasMissing() {
		t.Errorf("第二次运行仍报告缺失块：%v", second.Missing)
	}
	afterSecond, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(afterSecond) != got {
		t.Error("第二次运行改动了文件；sync 必须幂等")
	}
}

func TestPlanWorkflowSyncCompleteTemplateHasNoMissing(t *testing.T) {
	root := writeWorkflowForSync(t, workflow.DefaultWorkflowMD())
	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		t.Fatalf("PlanWorkflowSync: %v", err)
	}
	if plan.HasMissing() {
		t.Errorf("完整模板仍报告缺失块：%v", plan.Missing)
	}
	if plan.Append != "" {
		t.Errorf("无缺失时不应有追加内容：%q", plan.Append)
	}
}

func TestPlanWorkflowSyncMissingFile(t *testing.T) {
	root := t.TempDir()
	if _, err := workflow.PlanWorkflowSync(root); !os.IsNotExist(err) {
		t.Fatalf("workflow.md 缺失应返回 os.ErrNotExist，实际 %v", err)
	}
}

// TestPlanWorkflowSyncUsesMatchingTemplate 钉住变体判定：tdd 的块集合与
// native 不同，sync 必须按 tdd 自身补齐，不能把 native 的 inline 块追进去
// ——那会让 tdd 项目在 dispatch inline 时执行 native 的 Phase 2 步骤。
func TestPlanWorkflowSyncUsesMatchingTemplate(t *testing.T) {
	root := writeWorkflowForSync(t, workflow.TDDWorkflowMD())
	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		t.Fatalf("PlanWorkflowSync: %v", err)
	}
	if plan.TemplateID != "tdd" {
		t.Fatalf("TemplateID = %q, want tdd", plan.TemplateID)
	}
	if plan.HasMissing() {
		t.Errorf("未改动的 tdd 模板不应报告缺失块：%v", plan.Missing)
	}
	if plan.Append != "" {
		t.Errorf("未改动的 tdd 模板不应产生追加内容：%q", plan.Append)
	}
}

// TestPlanWorkflowSyncFillsMissingTDDBlocksFromTDDTemplate：tdd 缺块时按 tdd
// 自己的正文补，而不是 native 的对应块。
func TestPlanWorkflowSyncFillsMissingTDDBlocksFromTDDTemplate(t *testing.T) {
	tdd := workflow.TDDWorkflowMD()
	oldTDD := dropStateBlocks(t, tdd, "in_progress")
	root := writeWorkflowForSync(t, oldTDD)

	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		t.Fatalf("PlanWorkflowSync: %v", err)
	}
	if plan.TemplateID != "tdd" {
		t.Fatalf("TemplateID = %q, want tdd", plan.TemplateID)
	}
	if strings.Join(plan.Missing, ",") != "in_progress" {
		t.Fatalf("缺失块 = %v, want [in_progress]", plan.Missing)
	}
	if !strings.Contains(plan.Append, "Phase 2 — Execute (TDD)") {
		t.Errorf("补齐的 in_progress 块应来自 tdd 模板：\n%s", plan.Append)
	}
	if strings.Contains(plan.Append, "Phase 2 — Execute. Active task:") {
		t.Errorf("补齐的 in_progress 块误用了 native 模板：\n%s", plan.Append)
	}
}

// TestApplyWorkflowSyncHandlesMissingTrailingNewline：文件末尾没有换行时，
// 追加段必须与已有内容隔开，且再次运行仍然幂等。
func TestApplyWorkflowSyncHandlesMissingTrailingNewline(t *testing.T) {
	oldTpl := strings.TrimRight(dropStateBlocks(t, workflow.DefaultWorkflowMD(),
		workflow.StatusInProgressImplementInline, workflow.StatusInProgressCheckInline), "\n")
	root := writeWorkflowForSync(t, oldTpl)
	path := filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD)

	if _, err := workflow.ApplyWorkflowSync(root); err != nil {
		t.Fatalf("ApplyWorkflowSync: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "\n\n"+workflow.WorkflowSyncComment+"\n") {
		t.Errorf("末尾无换行时追加段未与已有内容隔开：\n%s", got)
	}
	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		t.Fatalf("PlanWorkflowSync: %v", err)
	}
	if plan.HasMissing() {
		t.Errorf("追加后仍报告缺失块：%v", plan.Missing)
	}
}

// TestWorkflowSyncTemplateUsesTitleWhenBodiesAreEdited：用户把 tdd 的块正文
// 全部改掉时，块正文投票会平票；标题仍在，必须仍按 tdd 自己的模板补齐。
func TestWorkflowSyncTemplateUsesTitleWhenBodiesAreEdited(t *testing.T) {
	edited := workflow.TDDWorkflowMD()
	for _, name := range []string{"no_task", "delegated", "planning", "in_progress",
		"in_progress-inline", "in_progress-check-inline", "completed", "canceled"} {
		edited = replaceBlockBody(t, edited, name, "custom "+name)
	}
	root := writeWorkflowForSync(t, edited)
	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		t.Fatalf("PlanWorkflowSync: %v", err)
	}
	if plan.TemplateID != "tdd" {
		t.Fatalf("TemplateID = %q, want tdd（标题仍是 tdd 模板）", plan.TemplateID)
	}
	if plan.HasMissing() {
		t.Errorf("tdd 块齐全时不应报告缺失：%v", plan.Missing)
	}
}

// TestWorkflowSyncTemplateIgnoresEditedNativeBodies：用户改过个别块正文的
// native 文件仍按 native 补齐，不能因为标题或正文改动误判成其它变体。
func TestWorkflowSyncTemplateIgnoresEditedNativeBodies(t *testing.T) {
	edited := replaceBlockBody(t, workflow.DefaultWorkflowMD(), task.StatusPlanning, "My own planning text.")
	root := writeWorkflowForSync(t, edited)
	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		t.Fatalf("PlanWorkflowSync: %v", err)
	}
	if plan.TemplateID != workflow.NativeWorkflowID {
		t.Fatalf("TemplateID = %q, want native", plan.TemplateID)
	}
	if plan.HasMissing() {
		t.Errorf("完整 native 模板不应报告缺失块：%v", plan.Missing)
	}
}
