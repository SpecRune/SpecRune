package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis"
)

// 本文件锁住一条对外契约：**剪枝剪掉的每一条清单路径都必须出现在输出里。**
//
// 为什么值得单独一个文件：剪枝在三处发生（update / uninstall / ablate），而它
// 是**写盘**动作——非 dry-run 下真的改 `.template-hashes.json`，撤销 uninstall
// 对那些路径的 unlink 授权。一个看不见的写盘动作比不写更糟：用户既没法判断
// 本工具是不是误认了所有权，也没法自行处置。「剪掉 1 条」与「什么也没说」对
// 用户是同一件事，所以计数不算报告。
//
// 夹具同时装两种孤儿形态，因为它们走**两条不同的出口**：
//
//   - `.trellis/agents/zzz.md`：剪枝保留规则 1 恒保留 `.trellis/`，所以它活到
//     差集报告（printChangeSummary 的 `NoLongerDistributed` 块）。
//   - `.agents/skills/zzz/SKILL.md`：剪枝先剪掉并 persist，分析根本看不到它。
//     它也是孤儿在本仓库**第一次发作**的形态（`specrune-channel`）。
//
// 判据必须同时覆盖两者：只修一条出口，另一种孤儿仍然是隐形的。

// trellisOrphan 是 `.trellis/` 侧孤儿，走差集报告。
const trellisOrphan = ".trellis/agents/zzz.md"

// platformOrphan 是平台侧孤儿，走剪枝逐条列表。
const platformOrphan = ".agents/skills/zzz/SKILL.md"

// initProjectWithOrphans 装一个含两种孤儿形态的项目。
func initProjectWithOrphans(t *testing.T) (string, *App) {
	t.Helper()
	root, app := initProject(t)

	// 磁盘上都要有真实文件：uninstall / ablate 的删除计划按清单逐条 unlink，
	// 只有磁盘上存在的路径才构成那个计划的一部分。孤儿与否与磁盘无关
	// （判据是「清单有、当前模板集没有」），所以造文件不改变被测行为。
	for _, p := range []string{trellisOrphan, platformOrphan} {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("orphan"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	hashes := trellis.LoadHashes(root)
	if len(hashes) == 0 {
		t.Fatal("夹具前提不成立：init 之后清单应是空的")
	}
	hashes[trellisOrphan] = trellis.ComputeHash("orphan")
	hashes[platformOrphan] = trellis.ComputeHash("orphan")
	if err := trellis.SaveHashes(root, hashes); err != nil {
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

// TestUpdateReportsBothOrphanForms 是本文件的主用例（需求规格 §46.4/§46.5）：
// 两种孤儿形态，任一路径下用户都必须能看到具体是哪个文件。
func TestUpdateReportsBothOrphanForms(t *testing.T) {
	root, app := initProjectWithOrphans(t)
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatalf("update --dry-run 失败: %v", err)
	}
	assertPrunedPathsListed(t, out.String(), platformOrphan)
	if !strings.Contains(out.String(), trellisOrphan) {
		t.Errorf(".trellis/ 侧孤儿必须出现在差集报告里，实际输出:\n%s", out.String())
	}
	// dry-run 不写盘，所以清单必须原样保留这两条。
	hashes := trellis.LoadHashes(root)
	if _, ok := hashes[platformOrphan]; !ok {
		t.Errorf("dry-run 不得写盘：%s 应仍在清单里", platformOrphan)
	}
}

func TestUninstallReportsPrunedPaths(t *testing.T) {
	_, app := initProjectWithOrphans(t)
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUninstall([]string{"--dry-run"}); err != nil {
		t.Fatalf("uninstall --dry-run 失败: %v", err)
	}
	// uninstall 侧的括号限定（「不是当前版本分发的资产」）不能因为加列表而丢掉。
	assertPrunedPathsListed(t, out.String(), platformOrphan)
}

func TestAblateReportsPrunedPaths(t *testing.T) {
	root, app := initProjectWithOrphans(t)
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdAblate([]string{"--dry-run", "--repo", root}); err != nil {
		t.Fatalf("ablate --dry-run 失败: %v", err)
	}
	assertPrunedPathsListed(t, out.String(), platformOrphan)
	// ablate 的剪枝恒为 Persist=false，措辞必须留着「在内存里」——那是用户判断
	// 「清单有没有被改」的唯一依据。
	if !strings.Contains(out.String(), "内存里") {
		t.Errorf("ablate 的剪枝不写盘，措辞必须点明「在内存里」，实际输出:\n%s", out.String())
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
