package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 归档分支校验的文案契约：branch == base_branch 是两个 SpecRune 自己填的字段
// 撞在一起的结果，不是用户「写错」了某个字段。报错要说事实并并列给两条出路，
// 且不得出现任何特定项目的分支纪律名词——这条校验是产品行为，不替用户判断
// 其项目该不该走分支。
//
// 判定本身不在这里钉：这条用例只断言字符串，判定与 --skip-branch-validation
// 的放行行为是既有契约，未被本任务触碰。

// wordingRepo 造一个含 workflow.md 的 git 仓库，并把当前分支固定成 base_branch
// 的值——CreateTask 会把 base_branch 记成仓库默认分支（无远端时退回当前分支），
// 于是 task 建在哪个分支上，base_branch 就是哪个。
func wordingRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, DirWorkflow), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, DirWorkflow, "workflow.md"),
		[]byte(breadcrumbWorkflowMD), 0o600); err != nil {
		t.Fatalf("写 workflow.md 失败: %v", err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"config", "commit.gpgsign", "false"},
	} {
		if code, out, err := RunGit(args, root); err != nil || code != 0 {
			t.Fatalf("git %v 失败: code=%d err=%v out=%s", args, code, err, out)
		}
	}
	return root
}

// branchCollisionTask 建一个 base_branch 与 branch 相同的任务。
func branchCollisionTask(t *testing.T, root, slug string) (ref, dir string) {
	t.Helper()
	base := CurrentBranchName(root)
	if base == "" {
		t.Fatal("git init 后应有检出的分支")
	}
	res, err := CreateTask(root, CreateParams{
		Title:       "归档文案",
		Description: "d",
		Slug:        slug,
		Assignee:    "Tester",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	dir = filepath.Join(root, filepath.FromSlash(res.TaskRef))
	data := readTaskJSONOrFail(t, dir)
	if got := str(data["base_branch"]); got != base {
		t.Fatalf("前置：base_branch = %q, want %q", got, base)
	}
	data["branch"] = str(data["base_branch"])
	if err := WriteTaskJSON(filepath.Join(dir, FileTaskJSON), data); err != nil {
		t.Fatal(err)
	}
	return res.TaskRef, dir
}

// startedCollisionTask 让 start 自己把 branch 填成 base_branch——R4 的预警只在这条
// 路径上出现（task.json 被手工改过时，start 看到的 branch 已非空）。
func startedCollisionTask(t *testing.T, root, slug string) string {
	t.Helper()
	res, err := CreateTask(root, CreateParams{
		Title:       "归档文案",
		Description: "d",
		Slug:        slug,
		Assignee:    "Tester",
		NoStart:     true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	started, err := StartTask(root, res.TaskRef, "ws-wording-"+slug, "", false)
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	dir := filepath.Join(root, filepath.FromSlash(res.TaskRef))
	data := readTaskJSONOrFail(t, dir)
	if got := str(data["branch"]); got == "" || got != str(data["base_branch"]) {
		t.Fatalf("前置：start 应把 branch 填成 base_branch，实际 branch=%q base_branch=%q",
			got, str(data["base_branch"]))
	}
	return strings.Join(started.Warnings, "\n")
}

// TestArchiveBranchCollisionWording 钉 R1/R2/R6：两字段相同时的拒绝文案陈述
// 事实、并列两条出路，且不假定字段写错、不评判用户的动机。
func TestArchiveBranchCollisionWording(t *testing.T) {
	root := wordingRepo(t)
	ref, dir := branchCollisionTask(t, root, "wording")

	_, err := ArchiveTask(root, ArchiveParams{Ref: ref, NoCommit: true})
	if err == nil {
		t.Fatal("branch == base_branch 时归档必须被拒绝")
	}
	msg := err.Error()

	// 两条出路都要在：切分支后 set-branch，或跳过校验直接归档。
	for _, want := range []string{
		"specrune task set-branch",
		"--skip-branch-validation",
		"不记录 PR，只归档",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("报错缺少出路片段 %q:\n%s", want, msg)
		}
	}
	// 不再假定用户写错了字段，也不再替用户判断这份工作有没有以 PR 落地。
	for _, banned := range []string{
		"修好其中出错的那个字段",
		"从未以 PR 形式落地",
		"仅当",
	} {
		if strings.Contains(msg, banned) {
			t.Errorf("报错仍在用旧口径 %q:\n%s", banned, msg)
		}
	}

	// 被拒绝的归档什么都没动：任务目录仍在活跃树。
	if _, statErr := os.Stat(dir); statErr != nil {
		t.Errorf("被拒绝的归档移动了任务目录: %v", statErr)
	}
}

// TestStartBranchCollisionWarning 钉 R4：start 自己把 branch 填成 base_branch 时，
// 同一条事实要在开工时说出来，并给出「现在切分支」这个还能补救的下一步。
func TestStartBranchCollisionWarning(t *testing.T) {
	root := wordingRepo(t)
	joined := startedCollisionTask(t, root, "wording-start")

	// 口径与归档同源：说事实，给下一步，不评判动机。
	for _, want := range []string{"base_branch", "现在切分支", "specrune task set-branch"} {
		if !strings.Contains(joined, want) {
			t.Errorf("start 预警缺少片段 %q:\n%s", want, joined)
		}
	}
	for _, banned := range []string{"修好其中出错的那个字段", "从未以 PR 形式落地", "仅当"} {
		if strings.Contains(joined, banned) {
			t.Errorf("start 预警仍在用旧口径 %q:\n%s", banned, joined)
		}
	}
}

// TestArchiveBranchCollisionSkipSucceeds 钉 R5 的另一半：豁免仍然放行同一个形状。
func TestArchiveBranchCollisionSkipSucceeds(t *testing.T) {
	root := wordingRepo(t)
	ref, dir := branchCollisionTask(t, root, "wording-skip")

	if _, err := ArchiveTask(root, ArchiveParams{
		Ref:                  ref,
		SkipBranchValidation: true,
		NoCommit:             true,
	}); err != nil {
		t.Fatalf("SkipBranchValidation 必须放行: %v", err)
	}
	if _, err := os.Stat(ArchiveDestinationFor(dir)); err != nil {
		t.Errorf("任务应已移入归档目录: %v", err)
	}
}
