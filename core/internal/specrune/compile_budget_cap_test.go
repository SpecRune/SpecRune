package specrune

import (
	"fmt"
	"strings"
	"testing"
)

// 预算硬顶：三类由候选物化产生的追加（二进制索引行 / 候选索引行 / 目录超限
// 裁决）此前绕过 `HasRoom` 直接进块，`max_total_bytes` 被逐条顶穿——审计实测
// 候选 38、预算 900 时 `res.Bytes=6106`。
//
// 本文件钉住不变式 `max_total_bytes > 0 ⇒ res.Bytes <= max_total_bytes`，并
// 确认被放弃 notice 的事实仍 fail-visible（进 `res.Warnings`）——预算不足本身
// 不能被藏起来（req:injection-runtime#degradation-truthful）。
//
// **验收场景不含 prepend 豁免**（prd「不在范围」）：清单读不到 / 清单为空两条
// 单次故障路径说明不受预算约束。用例因此都必须放一个「必能放下的微型清单条目」
// 自证未落入那条分支，否则 `Entries` 为空会触发豁免 prepend，`res.Bytes` 超限
// 测到的就不是 notice 护栏了。
func TestCompileBudgetHardCap(t *testing.T) {
	// 参照审计复现：候选多、预算小。每个候选的完整块 + 索引行都放不下之后，
	// 事实必须降级到 Warnings，而不是继续往块里塞。
	const (
		candidates = 38
		budget     = 900
	)
	root, taskDir := compileFixture(t, "budgetcap")
	var lines []string
	for i := range candidates {
		rel := fmt.Sprintf(".specrune/spec/backend/cap-%02d.md", i)
		writeSpecFile(t, root, rel, fmt.Sprintf("# 规范 %02d\n%s\n", i, strings.Repeat("内容", 12)))
		lines = append(lines, fmt.Sprintf(`{"file": %q, "reason": "候选 %02d"}`, rel, i))
	}
	writeManifest(t, root, taskDir, "implement", lines...)

	res, err := CompileContext(CompileParams{
		RepoRoot: root, TaskRef: taskDir, Agent: "implement", Budget: budget,
	})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if res.Bytes > budget {
		t.Fatalf("预算硬顶被顶穿：res.Bytes=%d > max_total_bytes=%d\n块内容:\n%s", res.Bytes, budget, res.Block)
	}
	// res.Bytes 是 len(res.Block) 的直接度量，两者必须同源——否则「不破顶」的
	// 断言量错了对象。
	if res.Bytes != len(res.Block) {
		t.Errorf("res.Bytes 必须等于 len(res.Block)：%d != %d", res.Bytes, len(res.Block))
	}
	// 场景自证：候选多到预算必然耗尽，必须有被放弃的索引行事实进 Warnings；
	// 若一条都没有，说明根本没走到降级分支，上面「不破顶」是空断言。
	if !hasPrefixIn(res.Warnings, "候选因注入预算耗尽被淘汰") {
		t.Fatalf("预算耗尽时被放弃的索引行事实必须进 Warnings，实际 %v", res.Warnings)
	}
	// BudgetDrops 是客户端告警的判据：靠 Reason 文案反推会随改写漂移，所以这条
	// 计数必须真在裁决处累加。
	if res.BudgetDrops == 0 {
		t.Fatalf("预算耗尽必须计入 BudgetDrops，实际 0（Dropped=%d）", len(res.Dropped))
	}
	if res.BudgetDrops > len(res.Dropped) {
		t.Fatalf("BudgetDrops(%d) 不可能多于 Dropped(%d)", res.BudgetDrops, len(res.Dropped))
	}
}

// 预算丢弃与「清单写错 / 文件读不到 / 二进制 / 目录上限」是两种故障，处方相反：
// 前者加预算或精简，后者修清单或改内容。BudgetDrops 只数前者，否则 --budget 告警
// 会对一个拼错的路径喊「加预算」。三类非预算原因逐条列全——只测缺失路径时，
// 二进制与目录上限误计的分支仍会全绿。
func TestCompileBudgetDropsExcludeNonBudgetFailures(t *testing.T) {
	root, taskDir := compileFixture(t, "budgetnondrop")
	const tiny = ".specrune/spec/backend/tiny.md"
	writeSpecFile(t, root, tiny, "x")
	const binary = ".specrune/spec/backend/blob.bin"
	writeSpecFile(t, root, binary, string([]byte{0x00, 0x01, 0x02, 0x00}))
	pkg := ".specrune/spec/backend/bigpkg"
	for i := range maxDirectoryFiles + 1 {
		writeSpecFile(t, root, fmt.Sprintf("%s/spec-%02d.md", pkg, i), "# 规范\n内容\n")
	}
	writeManifest(t, root, taskDir, "implement",
		fmt.Sprintf(`{"file": %q, "reason": "存在"}`, tiny),
		fmt.Sprintf(`{"file": %q, "reason": "二进制，未内联"}`, binary),
		fmt.Sprintf(`{"file": %q, "type": "directory", "reason": "超过目录文件上限"}`, pkg),
		`{"file": ".specrune/spec/backend/nope.md", "reason": "路径写错"}`)

	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: "implement"})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	// 三类非预算丢弃各一条：缺失路径、二进制正文、目录超限裁决。
	for _, file := range []string{".specrune/spec/backend/nope.md", binary, pkg} {
		if droppedFor(res, file) == nil {
			t.Fatalf("%s 必须落 Dropped（非预算原因也要可追溯）: %+v", file, res.Dropped)
		}
	}
	if res.BudgetDrops != 0 {
		t.Fatalf("非预算原因的丢弃不得计入 BudgetDrops，实际 %d: %+v", res.BudgetDrops, res.Dropped)
	}
}

// research 导航的预算遗漏也计入 BudgetDrops：导航条目没有正文，唯一的「未交付」
// 就是预算，客户端告警必须能说出条数而不是只报「触顶」。
func TestResearchNavigationBudgetOmissionsCounted(t *testing.T) {
	root := t.TempDir()
	for i := range 40 {
		writeSpecFile(t, root, fmt.Sprintf(".specrune/spec/topic-%03d.md", i), "# Topic\n")
	}
	const budget = 1000
	res, err := CompileContext(CompileParams{RepoRoot: root, Agent: "research", Budget: budget})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	if res.Bytes > budget {
		t.Fatalf("导航顶穿预算：%d > %d", res.Bytes, budget)
	}
	if res.BudgetDrops == 0 {
		t.Fatalf("导航遗漏必须计入 BudgetDrops: entries=%d dropped=%+v", len(res.Entries), res.Dropped)
	}
	if res.BudgetDrops != len(res.Dropped) {
		t.Fatalf("本场景所有 Dropped 都是预算遗漏：BudgetDrops=%d Dropped=%d", res.BudgetDrops, len(res.Dropped))
	}
}

// 二进制索引行与目录超限裁决也受同一预算护栏——「同族形态逐条列全」：
// 只测索引行时，漏改的那两类必然全绿。
func TestCompileNoticeBudgetGuards(t *testing.T) {
	const tiny = ".specrune/spec/backend/tiny.md"
	// 预算小到放得下微型条目（约 41 字节）、放不下任何一个 notice（≥100 字节）。
	const budget = 60

	t.Run("二进制索引行", func(t *testing.T) {
		root, taskDir := compileFixture(t, "binbudget")
		writeSpecFile(t, root, tiny, "x")
		rel := ".specrune/spec/backend/blob.bin"
		// NUL 字节即触达 IsBinaryContent，内容从不进正文。
		writeSpecFile(t, root, rel, string([]byte{0x00, 0x01, 0x02, 0x00}))
		writeManifest(t, root, taskDir, "implement",
			fmt.Sprintf(`{"file": %q, "reason": "微型可容纳"}`, tiny),
			fmt.Sprintf(`{"file": %q, "reason": "二进制"}`, rel))

		res, err := CompileContext(CompileParams{
			RepoRoot: root, TaskRef: taskDir, Agent: "implement", Budget: budget,
		})
		if err != nil {
			t.Fatalf("编译失败: %v", err)
		}
		if !inEntriesFor(res, tiny) {
			t.Fatalf("前提自证失败：微型条目应在正文里（否则触发豁免 prepend）: %+v", res.Entries)
		}
		if res.Bytes > budget {
			t.Fatalf("二进制索引行路径顶穿了预算：res.Bytes=%d > %d", res.Bytes, budget)
		}
		if d := droppedFor(res, rel); d == nil {
			t.Fatalf("二进制候选仍须落 Dropped：%+v", res.Dropped)
		} else if !strings.Contains(d.Reason, "预算") {
			t.Errorf("Dropped 原因应点明预算耗尽，实际 %q", d.Reason)
		}
		if !hasPrefixIn(res.Warnings, "二进制文件索引行因注入预算耗尽") {
			t.Errorf("索引行放不下时事实必须进 Warnings，实际 %v", res.Warnings)
		}
		if res.BudgetDrops == 0 {
			t.Fatalf("预算耗尽导致的二进制索引行丢弃必须计入 BudgetDrops: %+v", res.Dropped)
		}
	})

	t.Run("目录超限裁决", func(t *testing.T) {
		root, taskDir := compileFixture(t, "dirbudget")
		writeSpecFile(t, root, tiny, "x")
		pkg := ".specrune/spec/bigpkg"
		for i := range maxDirectoryFiles + 5 {
			writeSpecFile(t, root, fmt.Sprintf("%s/spec-%02d.md", pkg, i),
				fmt.Sprintf("# 规范 %02d\n内容\n", i))
		}
		writeManifest(t, root, taskDir, "implement",
			fmt.Sprintf(`{"file": %q, "reason": "微型可容纳"}`, tiny),
			fmt.Sprintf(`{"file": %q, "type": "directory", "reason": "规范包 bigpkg"}`, pkg))

		res, err := CompileContext(CompileParams{
			RepoRoot: root, TaskRef: taskDir, Agent: "implement", Budget: budget,
		})
		if err != nil {
			t.Fatalf("编译失败: %v", err)
		}
		if !inEntriesFor(res, tiny) {
			t.Fatalf("前提自证失败：微型条目应在正文里（否则触发豁免 prepend）: %+v", res.Entries)
		}
		if res.Bytes > budget {
			t.Fatalf("目录超限路径顶穿了预算：res.Bytes=%d > %d", res.Bytes, budget)
		}
		if d := droppedFor(res, pkg); d == nil {
			t.Fatalf("目录超限仍须落 Dropped（裁决可追溯）：%+v", res.Dropped)
		}
		if !hasPrefixIn(res.Warnings, "目录 "+pkg+" 的超限截断裁决因注入预算耗尽") {
			t.Errorf("裁决放不下时事实必须进 Warnings，实际 %v", res.Warnings)
		}
		if res.BudgetDrops == 0 {
			t.Fatalf("预算耗尽导致的目录裁决丢弃必须计入 BudgetDrops: %+v", res.Dropped)
		}
	})
}

// 预算从极小到大扫一遍，逐档确认不破顶——单一预算值可能恰好落在边界外，
// 扫档才能把「某一段区间仍会顶穿」抓出来。
func TestCompileBudgetNeverExceedsForAllSizes(t *testing.T) {
	const tiny = ".specrune/spec/backend/tiny.md"
	root, taskDir := compileFixture(t, "budgetsweep")
	writeSpecFile(t, root, tiny, "x")
	lines := []string{fmt.Sprintf(`{"file": %q, "reason": "微型可容纳"}`, tiny)}
	for i := range 12 {
		rel := fmt.Sprintf(".specrune/spec/backend/sw-%02d.md", i)
		writeSpecFile(t, root, rel, fmt.Sprintf("# 规范 %02d\n%s\n", i, strings.Repeat("x", 40)))
		lines = append(lines, fmt.Sprintf(`{"file": %q, "reason": "候选 %02d"}`, rel, i))
	}
	writeManifest(t, root, taskDir, "implement", lines...)

	// 起点 45 > 微型条目完整块（约 41 字节）：保证每档都有条目在正文里，
	// 不触发豁免 prepend。
	for budget := 45; budget <= 1200; budget += 7 {
		res, err := CompileContext(CompileParams{
			RepoRoot: root, TaskRef: taskDir, Agent: "implement", Budget: budget,
		})
		if err != nil {
			t.Fatalf("预算 %d 编译失败: %v", budget, err)
		}
		if !inEntriesFor(res, tiny) {
			t.Fatalf("预算 %d：微型条目未进正文，扫档落入豁免 prepend 分支", budget)
		}
		if res.Bytes > budget {
			t.Fatalf("预算 %d 被顶穿：res.Bytes=%d\n块内容:\n%s", budget, res.Bytes, res.Block)
		}
	}
}

func droppedFor(res *CompileResult, file string) *DroppedEntry {
	for i := range res.Dropped {
		if res.Dropped[i].File == file {
			return &res.Dropped[i]
		}
	}
	return nil
}

func inEntriesFor(res *CompileResult, file string) bool {
	for i := range res.Entries {
		if res.Entries[i].File == file {
			return true
		}
	}
	return false
}
