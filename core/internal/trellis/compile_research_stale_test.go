package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// compile_research_stale_test.go 锁住需求规格 §49：编译期消费前版本核对。
// research 报告的证据卡锚定 rev 落后 HEAD 时，过期警告必须出现在注入块首段
// ——「过期」不可能不被看见；无卡、非 git、rev 相符则一概不标注（fail-soft，
// 环境问题与「没写卡」都不是过期）。

// staleGitRepo 造一个 git 仓库并提交两次：第一次提交后的 rev 是报告卡要
// 锚定的「过去」，第二次提交把 HEAD 推到它前面，制造过期。
func staleGitRepo(t *testing.T, taskName string) (root, taskDir, oldRev, headRevStr string) {
	t.Helper()
	root, taskDir = compileFixture(t, taskName)
	initGitRepo(t, root)
	oldRev = headRevision(root)
	if oldRev == "" {
		t.Fatal("git 仓库的第一次提交后 headRevision 不应为空")
	}
	// 报告与清单本身就是待提交内容：卡锚定 oldRev，再提交一次让 HEAD 前进。
	rel := ".trellis/tasks/" + taskName + "/research/r.md"
	writeSpecFile(t, root, rel, fmt.Sprintf(
		"---\nstatus: VERIFIED\nsources:\n  - path: .trellis/workflow.md\nrevision: %s\n---\n\n# 结论\n", oldRev))
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "调查结论"}`, rel))
	for _, args := range [][]string{
		{"add", "-A"},
		{"commit", "-q", "-m", "research"},
	} {
		if code, out, err := RunGit(args, root); err != nil || code != 0 {
			t.Fatalf("git %v 失败: code=%d err=%v out=%s", args, code, err, out)
		}
	}
	headRevStr = headRevision(root)
	if headRevStr == "" || headRevStr == oldRev {
		t.Fatalf("第二次提交应推进 HEAD: old=%q head=%q", oldRev, headRevStr)
	}
	return root, taskDir, oldRev, headRevStr
}

// §49.1 主行为：过期卡 → 注入块首段出现含两个 rev 缩写的警告，Warnings 同步。
func TestCompileStaleResearchNotice(t *testing.T) {
	root, taskDir, oldRev, headStr := staleGitRepo(t, "stale")

	res := compileFor(t, root, taskDir, "implement")
	if !strings.Contains(res.Block, "证据卡过期（§49.1）") {
		t.Fatalf("注入块应含过期警告:\n%s", res.Block)
	}
	if !strings.Contains(res.Block, shortRev(oldRev)) || !strings.Contains(res.Block, shortRev(headStr)) {
		t.Fatalf("警告应含锚定 rev %s 与当前 HEAD %s 的缩写:\n%s",
			shortRev(oldRev), shortRev(headStr), res.Block)
	}
	// 警告必须在标题行之后、正文之前——出现在块首段才是「跳不掉」。
	blk := res.Block
	header, rest, _ := strings.Cut(blk, "\n")
	if !strings.HasPrefix(header, "===") || !strings.HasPrefix(rest, "> [Trellis] 证据卡过期") {
		t.Fatalf("警告应紧跟标题行之后，实际标题 %q 后是:\n%s", header, rest)
	}
	if !hasPrefixIn(res.Warnings, "research 报告已过期") {
		t.Fatalf("Warnings 应同步记一条过期标注: %v", res.Warnings)
	}
}

// rev 相符是常态：调研刚完成、代码没再动，不该有任何标注。
func TestCompileFreshResearchNoNotice(t *testing.T) {
	root, taskDir := compileFixture(t, "fresh")
	initGitRepo(t, root)
	cur := headRevision(root)
	rel := ".trellis/tasks/fresh/research/r.md"
	writeSpecFile(t, root, rel, fmt.Sprintf(
		"---\nstatus: VERIFIED\nsources:\n  - path: .trellis/workflow.md\nrevision: %s\n---\n\n# 结论\n", cur))
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "调查结论"}`, rel))

	res := compileFor(t, root, taskDir, "implement")
	if strings.Contains(res.Block, "证据卡过期") {
		t.Fatal("rev 与 HEAD 相符的报告不应被标注过期")
	}
}

// 无卡与非 git 都是 fail-soft（§49.1 表末两行）：doctor 已单独警告无卡，
// 编译期不越权替旧格式编造版本结论。
func TestCompileStaleFailSoft(t *testing.T) {
	t.Run("无卡", func(t *testing.T) {
		root, taskDir, _, _ := staleGitRepo(t, "nocard")
		rel := ".trellis/tasks/nocard/research/r.md"
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)),
			[]byte("# 旧格式报告\n没有卡。\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res := compileFor(t, root, taskDir, "implement")
		if strings.Contains(res.Block, "证据卡过期") {
			t.Fatal("无卡报告不应被标注过期（doctor 的 warning，不是编译期的）")
		}
	})
	t.Run("非 git", func(t *testing.T) {
		root, taskDir := compileFixture(t, "nogit")
		rel := ".trellis/tasks/nogit/research/r.md"
		writeSpecFile(t, root, rel,
			"---\nstatus: VERIFIED\nsources: []\nrevision: a1b2c3d\n---\n\n# 结论\n")
		writeManifest(t, root, taskDir, "implement",
			fmt.Sprintf(`{"file": %q, "reason": "调查结论"}`, rel))
		res := compileFor(t, root, taskDir, "implement")
		if strings.Contains(res.Block, "证据卡过期") {
			t.Fatal("非 git 目录不应被标注过期（环境问题不是过期）")
		}
	})
}
