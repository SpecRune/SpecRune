package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 本文件锁住一条对外契约：**剪枝剪掉的每一条清单路径都必须出现在输出里**，
// 且 `.specrune/` 侧那几条必须说清它们照样会被整目录处置。
//
// 为什么值得单独一个文件：剪枝在三处发生（update / uninstall / ablate），而它
// 是**写盘**动作——非 dry-run 下真的改 `.template-hashes.json`，撤销 uninstall
// 对那些路径的 unlink 授权。一个看不见的写盘动作比不写更糟：用户既没法判断
// 本工具是不是误认了所有权，也没法自行处置。「剪掉 1 条」与「什么也没说」对
// 用户是同一件事，所以计数不算报告。
//
// 夹具装两种「不可追溯」形态，因为它们走**两条不同的出口**：
//
//   - `.specrune/agents/zzz.md`：`InitializeHashes` 对 `.specrune/` 的无差别递归
//     扫描扫进来的、本工具从没生成过的文件。剪掉它撤掉的只是「这是本工具生成的」
//     这句声明——**文件照样会被 uninstall 整树删掉、被 ablate 整棵搬进恢复事务**。
//     报告若沿用「磁盘上的副本原地保留」那句话，对这一半条目就是**假的**，而用户
//     正是靠这句话决定要不要先去抢救文件。
//   - `.agents/skills/zzz/SKILL.md`：平台侧，磁盘上碰巧存在的用户技能。它的副本
//     确实原地保留，两类后果必须分开说。

// managedOrphan 是 `.specrune/` 侧不可追溯条目。
const managedOrphan = ".specrune/agents/zzz.md"

// platformOrphan 是平台侧不可追溯条目。
const platformOrphan = ".agents/skills/zzz/SKILL.md"

// initProjectWithOrphans 装一个含两种不可追溯形态的项目。
func initProjectWithOrphans(t *testing.T) (string, *App) {
	t.Helper()
	root, app := initProject(t)

	// 磁盘上都要有真实文件：uninstall / ablate 的删除计划按清单逐条 unlink，
	// 只有磁盘上存在的路径才构成那个计划的一部分。可追溯与否与磁盘无关
	// （判据是「追不到本工具的写入来源」），所以造文件不改变被测行为。
	for _, p := range []string{managedOrphan, platformOrphan} {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("orphan"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	hashes := specrune.LoadHashes(root)
	if len(hashes) == 0 {
		t.Fatal("夹具前提不成立：init 之后清单应是空的")
	}
	hashes[managedOrphan] = specrune.ComputeHash("orphan")
	hashes[platformOrphan] = specrune.ComputeHash("orphan")
	if err := specrune.SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}
	return root, app
}

// assertPrunedPathsListed 断言每条被剪掉的路径都以 `· path` 的形式出现在输出中。
//
// 刻意不用中文文案做判据：文案可以改，契约不能改。契约是「每条剪掉的路径可见」。
func assertPrunedPathsListed(t *testing.T, out string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if !strings.Contains(out, "    · "+p) {
			t.Errorf("剪掉的路径 %s 必须逐条列在输出里，实际输出:\n%s", p, out)
		}
	}
}

// TestUpdateReportsBothUntraceableForms 是本文件的主用例：两种形态在 update 侧
// 都必须被逐条报出，且 dry-run 不写盘。
func TestUpdateReportsBothUntraceableForms(t *testing.T) {
	root, app := initProjectWithOrphans(t)
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatalf("update --dry-run 失败: %v", err)
	}
	got := out.String()
	assertPrunedPathsListed(t, got, managedOrphan, platformOrphan)

	// 同一条路径只许出现一次。剪枝报告与差集报告都以 `· path` 呈现（标记刻意一致），
	// 而 `.specrune/` 侧的条目在剪枝规则 1 收窄之前走的是差集报告。两条路径同时报，
	// 用户就会看到同一批文件被列两遍——而两处给的成因说法并不相同。
	//
	// 之所以断言「恰好一次」而不是「至少一次」：多一次就是重复报告，与剪掉几条无关。
	for _, p := range []string{managedOrphan, platformOrphan} {
		if n := strings.Count(got, p); n != 1 {
			t.Errorf("%s 在 update 输出里应恰好出现 1 次（剪枝报告与差集报告不得重复报同一批文件），实际 %d 次:\n%s",
				p, n, got)
		}
	}

	// dry-run 不写盘，所以清单必须原样保留这两条。
	hashes := specrune.LoadHashes(root)
	for _, p := range []string{managedOrphan, platformOrphan} {
		if _, ok := hashes[p]; !ok {
			t.Errorf("dry-run 不得写盘：%s 应仍在清单里", p)
		}
	}
}

func TestUninstallReportsPrunedPaths(t *testing.T) {
	_, app := initProjectWithOrphans(t)
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUninstall([]string{"--dry-run"}); err != nil {
		t.Fatalf("uninstall --dry-run 失败: %v", err)
	}
	assertPrunedPathsListed(t, out.String(), managedOrphan, platformOrphan)
}

func TestAblateReportsPrunedPaths(t *testing.T) {
	root, app := initProjectWithOrphans(t)
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdAblate([]string{"--dry-run", "--repo", root}); err != nil {
		t.Fatalf("ablate --dry-run 失败: %v", err)
	}
	assertPrunedPathsListed(t, out.String(), managedOrphan, platformOrphan)
	// ablate 的剪枝恒为 Persist=false，措辞必须留着「在内存里」——那是用户判断
	// 「清单有没有被改」的唯一依据。
	if !strings.Contains(out.String(), "内存里") {
		t.Errorf("ablate 的剪枝不写盘，措辞必须点明「在内存里」，实际输出:\n%s", out.String())
	}
}

// TestUninstallPlanDoesNotClaimUserFileAsOurs 是 R2 的主用例（需求规格 dry-run
// 诚实性）：一个躺在 `.specrune/` 下、本工具从没生成过的文件，不得在卸载计划里
// 被呈现为本工具的受管文件。
//
// 契约拆成三条可机械断言的部分：
//
//  1. 该路径出现在「不可追溯剪枝」那块，且**不**出现在「将删除（N 项受管条目）」
//     的清单里——剪枝在建计划之前跑，所以计划只可能包含追得到写入来源的条目。
//  2. 计划里必须说清 `.specrune/` 里任何文件都会被删，包括「本工具从没生成过」的。
//     少了后半句，用户会以为除列举的几类之外的就都是本工具的，于是自己丢进去的
//     笔记被删掉时毫无预警。
func TestUninstallPlanDoesNotClaimUserFileAsOurs(t *testing.T) {
	root, app := initProjectWithOrphans(t)
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUninstall([]string{"--dry-run", "--repo", root}); err != nil {
		t.Fatalf("uninstall --dry-run 失败: %v", err)
	}
	got := out.String()

	deletions := sectionBetween(t, got, "将删除（", "\n将修改")
	if strings.Contains(deletions, managedOrphan) {
		t.Errorf("%s 不是本工具生成的，绝不能被列进「将删除」的受管条目里:\n%s", managedOrphan, got)
	}
	if !strings.Contains(got, "任何你自己放进去、本工具从没生成过的东西") {
		t.Errorf("卸载计划必须说清 .specrune/ 里不是本工具生成的文件也会被删:\n%s", got)
	}
	// `.specrune/` 侧剪枝条目的后果必须被单独限定，否则「原地保留」那句对它是假的。
	if !strings.Contains(got, "但它们仍会随整个 "+specrune.DirWorkflow+"/ 被整树删除") {
		t.Errorf("剪掉 .specrune/ 条目必须说清文件照样会被整树删除:\n%s", got)
	}
}

// TestAblatePlanSaysMovedNotDeleted 是 ablate 侧的对称用例。
//
// 措辞必须区分**搬**与**删**：ablate 把整棵 `.specrune/` 搬进恢复事务、restore
// 能搬回来，把这个可逆操作说成删除，会让用户以为已经不可逆而放弃 ablate。
func TestAblatePlanSaysMovedNotDeleted(t *testing.T) {
	root, app := initProjectWithOrphans(t)
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdAblate([]string{"--dry-run", "--repo", root}); err != nil {
		t.Fatalf("ablate --dry-run 失败: %v", err)
	}
	got := out.String()

	if !strings.Contains(got, "但它们仍会随整棵 "+specrune.DirWorkflow+"/ 被搬进恢复事务") {
		t.Errorf("ablate 侧剪掉的 .specrune/ 条目必须说清是「搬进恢复事务」而非删除:\n%s", got)
	}
	if !strings.Contains(got, "它们会被搬走而不是删掉") {
		t.Errorf("消融计划必须点明 .specrune/ 是被搬走而不是删掉:\n%s", got)
	}
}

// TestPrintPrunedManifestKeys 一条路径一行：不截断、不折叠。
//
// 上限取样太弱的话，真正的回归（又退回只打计数）照样能过；这里断言行数与
// 条数相等，逼着调用方把全部条目交出来。
func TestPrintPrunedManifestKeys(t *testing.T) {
	paths := []string{".a/x.md", ".b/y.md", ".c/z.md"}
	app := &App{Stdout: &strings.Builder{}}
	var out strings.Builder
	app.Stdout = &out

	app.printPrunedManifestKeys(paths, "  header:", "  note")

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 1+len(paths)+1 {
		t.Fatalf("应逐条输出 %d 条路径 + 表头 + 注记，实际 %d 行:\n%s",
			len(paths), len(lines), out.String())
	}
	if lines[0] != "  header:" {
		t.Errorf("首行应是表头，实际 %q", lines[0])
	}
	if !strings.HasSuffix(lines[len(lines)-1], "note") {
		t.Errorf("末行应是注记，实际 %q", lines[len(lines)-1])
	}
	for i, p := range paths {
		if got := lines[1+i]; got != "    · "+p {
			t.Errorf("第 %d 行应是「    · %s」，实际 %q", i+1, p, got)
		}
	}
}

// TestPruneNotesQualifiesBothGroups 锁住两组后果各自按需出现。
//
// 「.specrune/ 之外原地保留」与「.specrune/ 之内照样被整树处置」方向完全相反，
// 漏掉任一句都会让用户对某一批条目做出错误判断（前者是以为安全了，后者是
// 以为不必抢救）。所以两组都必须出现，且各组只在非空时出现——只剪掉一侧时
// 讲另一侧的处置，等于讲一件不会发生的事。
func TestPruneNotesQualifiesBothGroups(t *testing.T) {
	// 两组都在：两句都要出现。
	both := pruneNotes([]string{".agents/x.md", ".specrune/notes.md"}, "…后果…")
	joined := strings.Join(both, "\n")
	if !strings.Contains(joined, "之外的 1 条") || !strings.Contains(joined, "原地保留") {
		t.Errorf("`.specrune/` 之外那一条的「原地保留」必须说出来:\n%s", joined)
	}
	if !strings.Contains(joined, "里的 1 条") || !strings.Contains(joined, "…后果…") {
		t.Errorf("`.specrune/` 里那一条的整目录后果必须说出来:\n%s", joined)
	}

	// 只有外侧：不得凭空讲 `.specrune/` 里的处置。
	onlyOutside := pruneNotes([]string{".agents/x.md"}, "…后果…")
	if strings.Contains(strings.Join(onlyOutside, "\n"), "⚠") {
		t.Errorf("没有 .specrune/ 条目时不该输出那句警告:\n%v", onlyOutside)
	}

	// 只有内侧：不得凭空说「原地保留」——它对这一批一个都不适用，而用户很可能
	// 就在那半句上停住并以为安全了。
	onlyInside := pruneNotes([]string{".specrune/notes.md"}, "…后果…")
	inside := strings.Join(onlyInside, "\n")
	if strings.Contains(inside, "原地保留") {
		t.Errorf("没有 .specrune/ 之外的条目时不得说「原地保留」:\n%s", inside)
	}
	if !strings.Contains(inside, "…后果…") {
		t.Errorf("`.specrune/` 里那一条的后果必须说出来:\n%s", inside)
	}

	// 注记不得断言判据答不了的事实（R2 的硬约束，剪枝规则收窄后才真正成立）。
	//
	// 判据只回答「不在当前分发的资产表里，也不在任何待执行迁移的源之下」。它
	// **分不清**「本工具从没写过这个文件」与「本工具写过、但当前版本已停分发」——
	// 后者（已停分发的 specrune-channel 那批）同样落进这个差集。所以「从没生成过」
	// 是拿推测当结论：它会让一个本工具确实写过、只是不再维护的文件被说成用户的
	// 文件，而这正是 req:core/manifest-diff#manifest-diff-wording 第 4 条禁止的那类所有权断言。
	//
	// 对外能说的只有「现在不认领」——它恰好就是判据真正证明的那件事。
	for _, notes := range [][]string{both, onlyOutside, onlyInside} {
		if text := strings.Join(notes, "\n"); strings.Contains(text, "从没生成过") {
			t.Errorf("剪枝注记不得断言「从没生成过」——判据只知「当前不认领」，分不清「从没写过」与「写过但已停分发」:\n%s", text)
		}
	}
	// 括号必须闭合：注记按行打印，uninstall / ablate 拿到返回值后没人替它收尾，
	// 留一个悬空的全角括号在用户面前。
	if !strings.HasSuffix(inside, "）") {
		t.Errorf("剪枝注记的括号必须闭合:\n%s", inside)
	}
}

// sectionBetween 取出 out 里 start 到 stop 之间的片段（含 start、不含 stop）。
//
// start 找不到时必须 fail 而不是返回空串：调用方拿它断言「某路径**不**在这段里」，
// 空串会让断言真空通过——表头一改键，这个用例就变成一条永远绿的废测试。stop 找不到
// 则是合法的（末尾那块后面没有下一节），返回到结尾。
func sectionBetween(t *testing.T, out, start, stop string) string {
	t.Helper()
	i := strings.Index(out, start)
	if i < 0 {
		t.Fatalf("输出里找不到表头 %q，断言无法定位到对应小节:\n%s", start, out)
	}
	rest := out[i:]
	before, _, ok := strings.Cut(rest, stop)
	if !ok {
		return rest
	}
	return before
}
