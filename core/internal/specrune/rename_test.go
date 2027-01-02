package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/task"
)

// TestRenameRewritesManifestRefsAcrossSymlinkedRoot 锁 jsonl 引用重写在
// symlink 根下真的发生、且写进的是仓库相对路径。
//
// 病根（2026-10-07 归档清指针同源）：oldRel/newRel 来自 repoRel，而它的
// path 侧已经过 EvalSymlinks（/var → /private/var）、root 侧还是逻辑形态，
// 纯字符串 Rel 拼出 `../../../../../private/var/...` 乱串——needle 永不
// 命中 manifest 行里的真实值，重写静默不发生，rename 后引用全部悬空。
// 修复只治了一半：newDir 在移动前**不存在**，resolveForContainment 对它
// 整段退回词法 Abs，与已物理化的 root 再次分叉，newRel 仍以乱串落盘进
// jsonl——首轮回归测试的 Contains 断言恰好是乱串的尾部子串，放过了它。
// 断言因此必须精确等值。退路现改为「解析最深存在祖先 + 尾段」。
func TestRenameRewritesManifestRefsAcrossSymlinkedRoot(t *testing.T) {
	root := t.TempDir() // macOS 上是 /var/...（逻辑形态，实为 /private/var/...）
	oldName := "09-25-old"
	taskDir := filepath.Join(disk.TasksDir(root), oldName)
	if err := os.MkdirAll(filepath.Join(taskDir, disk.DirResearch), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, disk.FileTaskJSON),
		[]byte(`{"id":"old","name":"old","title":"T"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, disk.FileImplementJL),
		[]byte(`{"file":".specrune/tasks/09-25-old/research/x.md","reason":"r"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := RenameTask(root, task.RenameParams{Ref: oldName, NewSlug: "new"})
	if err != nil {
		t.Fatalf("RenameTask: %v", err)
	}
	if res.OldRel != ".specrune/tasks/09-25-old" || res.NewRel != ".specrune/tasks/09-25-new" {
		t.Fatalf("OldRel/NewRel 应为仓库相对形态（修复前 newDir 不存在，NewRel 退词法拼出穿越乱串）: %q -> %q",
			res.OldRel, res.NewRel)
	}
	if len(res.JSONL) != 1 || res.JSONL[0] != ".specrune/tasks/09-25-old/implement.jsonl" {
		t.Fatalf("被重写的 jsonl 路径应为仓库相对形态: %v", res.JSONL)
	}
	// 断言内容正确：磁盘落盘格式由宿主换行语义决定（Windows 是 CRLF），
	// 不假设行终止符。用 strings.TrimSpace 忽略尾随换行差异即可。
	raw, err := os.ReadFile(filepath.Join(disk.TasksDir(root), "09-25-new", disk.FileImplementJL))
	if err != nil {
		t.Fatal(err)
	}
	wantContent := `{"file":".specrune/tasks/09-25-new/research/x.md","reason":"r"}`
	if got := strings.TrimSpace(string(raw)); got != wantContent {
		t.Fatalf("manifest 引用未被改写为新路径（或以乱串落盘）:\n  got  %q\n  want %q", got, wantContent)
	}
}

// TestRenameReportedRefsBoundary 锁定 rename 的残留提及报告路径。
//
// 此前的边界锚定正则照搬上游 Python 的 lookbehind/lookahead 写法，而 Go 的
// RE2 不支持两种断言，Compile 当场 panic——任何 rename（含 --dry-run）都
// 过不去。此前 specrune 包没有任何 rename 测试，panic 一直没暴露。
//
// 同时锁三个边界语义：
//  1. 独立提及 → 报告（journal 是自由文本，只报告绝不改写）；
//  2. 更长任务名的一段 → 不报告（边界锚定的本意）；
//  3. 行首/行尾/标点邻接 → 报告（^、$ 与空白都是边界）。
func TestRenameReportedRefsBoundary(t *testing.T) {
	root := t.TempDir()
	oldName := "09-25-old"
	taskDir := filepath.Join(disk.TasksDir(root), oldName)
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, disk.FileTaskJSON),
		[]byte(`{"id":"old","name":"old","title":"T"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, "dev", "journal-1.md")
	if err := os.MkdirAll(filepath.Dir(journal), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(journal, []byte(strings.Join([]string{
		"see 09-25-old for context",     // 独立提及 → 报告
		"09-25-old-suffix is a sibling", // 更长名字的一段 → 不报告
		"prefix-09-25-old ditto",        // 同上，前侧边界
		"- 09-25-old done",              // 空白邻接 → 报告
		"09-25-old",                     // 整行即任务名（^ 与 $ 边界）
	}, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := RenameTask(root, task.RenameParams{Ref: oldName, NewSlug: "new", DryRun: true})
	if err != nil {
		t.Fatalf("dry-run 不应失败（回归：RE2 lookaround panic）: %v", err)
	}
	hits := map[int]bool{}
	for _, r := range res.Reported {
		if strings.Contains(filepath.ToSlash(r.Path), "workspace/dev/journal-1.md") {
			hits[r.Line] = true
		}
	}
	for _, want := range []int{1, 4, 5} {
		if !hits[want] {
			t.Errorf("第 %d 行的独立提及应被报告，实际: %v", want, res.Reported)
		}
	}
	for _, deny := range []int{2, 3} {
		if hits[deny] {
			t.Errorf("第 %d 行是更长名字的一段，不应被报告", deny)
		}
	}

	if _, err := RenameTask(root, task.RenameParams{Ref: oldName, NewSlug: "new"}); err != nil {
		t.Fatalf("rename 不应失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(disk.TasksDir(root), "09-25-new")); err != nil {
		t.Fatalf("目录未移动: %v", err)
	}
	raw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{"see 09-25-old for context", "09-25-old-suffix"} {
		if !strings.Contains(string(raw), keep) {
			t.Errorf("journal 只报告不改写，%q 不应变化", keep)
		}
	}
}
