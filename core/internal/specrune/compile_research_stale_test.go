package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// compile_research_stale_test.go 锁住 req:sessions-memory#task-worktree-path-record：编译期消费前版本核对。
// research 报告的证据卡锚定 rev 落后 HEAD 时，过期警告必须出现在注入块首段
// ——「过期」不可能不被看见；无卡、非 git、rev 相符则一概不标注（fail-soft，
// 环境问题与「没写卡」都不是过期）。

// initGitRepo 建一个可提交的仓库（编译期版本核对等用例需要真实 git 才能验
// rev 比对）。
func initGitRepo(t *testing.T, root string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "test"},
		{"config", "commit.gpgsign", "false"},
		{"add", "-A"},
		{"commit", "-q", "-m", "init"},
	} {
		if code, out, err := disk.RunGit(args, root); err != nil || code != 0 {
			t.Fatalf("git %v 失败: code=%d err=%v out=%s", args, code, err, out)
		}
	}
}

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
	rel := ".specrune/tasks/" + taskName + "/research/r.md"
	writeSpecFile(t, root, rel, fmt.Sprintf(
		"---\nstatus: VERIFIED\nsources:\n  - path: .specrune/workflow.md\nrevision: %s\n---\n\n# 结论\n", oldRev))
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "调查结论"}`, rel))
	for _, args := range [][]string{
		{"add", "-A"},
		{"commit", "-q", "-m", "research"},
	} {
		if code, out, err := disk.RunGit(args, root); err != nil || code != 0 {
			t.Fatalf("git %v 失败: code=%d err=%v out=%s", args, code, err, out)
		}
	}
	headRevStr = headRevision(root)
	if headRevStr == "" || headRevStr == oldRev {
		t.Fatalf("第二次提交应推进 HEAD: old=%q head=%q", oldRev, headRevStr)
	}
	return root, taskDir, oldRev, headRevStr
}

// req:sessions-memory#worktree-path-behavior 主行为：过期卡 → 注入块首段出现含两个 rev 缩写的警告，Warnings 同步。
func TestCompileStaleResearchNotice(t *testing.T) {
	root, taskDir, oldRev, headStr := staleGitRepo(t, "stale")

	res := compileFor(t, root, taskDir, "implement")
	if !strings.Contains(res.Block, "证据卡过期（req:sessions-memory#worktree-path-behavior）") {
		t.Fatalf("注入块应含过期警告:\n%s", res.Block)
	}
	if !strings.Contains(res.Block, shortRev(oldRev)) || !strings.Contains(res.Block, shortRev(headStr)) {
		t.Fatalf("警告应含锚定 rev %s 与当前 HEAD %s 的缩写:\n%s",
			shortRev(oldRev), shortRev(headStr), res.Block)
	}
	// 警告必须在标题行之后、正文之前——出现在块首段才是「跳不掉」。
	blk := res.Block
	header, rest, _ := strings.Cut(blk, "\n")
	if !strings.HasPrefix(header, "===") || !strings.HasPrefix(rest, "> [SpecRune] 证据卡过期") {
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
	rel := ".specrune/tasks/fresh/research/r.md"
	writeSpecFile(t, root, rel, fmt.Sprintf(
		"---\nstatus: VERIFIED\nsources:\n  - path: .specrune/workflow.md\nrevision: %s\n---\n\n# 结论\n", cur))
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "调查结论"}`, rel))

	res := compileFor(t, root, taskDir, "implement")
	if strings.Contains(res.Block, "证据卡过期") {
		t.Fatal("rev 与 HEAD 相符的报告不应被标注过期")
	}
}

// 卡锚定 HEAD 的短缩写（7 位）同算锚定当前：手写卡、外部工具落盘常见
// 短 rev，全量比对会把它们永久误标过期。反面：旧 rev 的短缩写不是
// HEAD 前缀，仍然过期——前缀匹配不是「短就放过」。
func TestCompileShortRevAnchoredIsFresh(t *testing.T) {
	root, taskDir, oldRev, headStr := staleGitRepo(t, "shortrev")
	rel := ".specrune/tasks/shortrev/research/r.md"
	writeSpecFile(t, root, rel, fmt.Sprintf(
		"---\nstatus: VERIFIED\nsources:\n  - path: .specrune/workflow.md\nrevision: %s\n---\n\n# 结论\n", headStr[:7]))
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "调查结论"}`, rel))

	res := compileFor(t, root, taskDir, "implement")
	if strings.Contains(res.Block, "证据卡过期") {
		t.Fatal("HEAD 短缩写锚定的卡不应被标注过期（同 commit 的缩写）")
	}

	writeSpecFile(t, root, rel, fmt.Sprintf(
		"---\nstatus: VERIFIED\nsources:\n  - path: .specrune/workflow.md\nrevision: %s\n---\n\n# 结论\n", oldRev[:7]))
	res = compileFor(t, root, taskDir, "implement")
	if !strings.Contains(res.Block, "证据卡过期") {
		t.Fatal("旧 rev 的短缩写（非 HEAD 前缀）仍应被标注过期")
	}
}

// 预算护栏：过期警告是物化判定之后加的账，无条件插入会顶穿
// max_total_bytes——放不下时降级为 Warnings 单独一条，fail-visible
// 但不破顶。
func TestCompileStaleNoticeBudgetGuard(t *testing.T) {
	root, taskDir, _, _ := staleGitRepo(t, "staleb")

	// 宽预算先编译一次：前提自证，警告原样在块内，且能拿到警告文本长度。
	res := compileFor(t, root, taskDir, "implement")
	if !strings.Contains(res.Block, "证据卡过期") {
		t.Fatal("前提自证：宽预算下警告应在块内")
	}
	rel := ".specrune/tasks/staleb/research/r.md"
	notice := researchStaleNotice(root, materialized{Rel: rel}, func() string { return headRevision(root) })
	if notice == "" {
		t.Fatal("前提自证：researchStaleNotice 应返回警告文本")
	}

	// 预算 = 宽松总量 - 警告长度 + 小余量：正文远在界内、警告放不下
	// （余量远小于警告长度，不会反向放行）。
	res, err := CompileContext(CompileParams{
		RepoRoot: root, TaskRef: taskDir, Agent: "implement",
		Budget: len(res.Block) - len(notice) + 10,
	})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if strings.Contains(res.Block, "证据卡过期") {
		t.Fatalf("预算放不下时块内不应再插警告:\n%s", res.Block)
	}
	if !hasPrefixIn(res.Warnings, "research 报告已过期，但注入预算已耗尽") {
		t.Fatalf("降级警告应进 Warnings: %v", res.Warnings)
	}
}

// 无卡与非 git 都是 fail-soft（req:sessions-memory#worktree-path-behavior 表末两行）：doctor 已单独警告无卡，
// 编译期不越权替旧格式编造版本结论。
func TestCompileStaleFailSoft(t *testing.T) {
	t.Run("无卡", func(t *testing.T) {
		root, taskDir, _, _ := staleGitRepo(t, "nocard")
		rel := ".specrune/tasks/nocard/research/r.md"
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
		rel := ".specrune/tasks/nogit/research/r.md"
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
