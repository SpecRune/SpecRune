package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// req:cli-commands#safe-file-delete 的守护：safe-file-delete 首次投入使用。
//
// 分两层，因为它们守护的是不同的东西：
//
//	A 层（真实条目）：18 条条目在位、形状正确、哈希非空。
//	B 层（机制正确性）：用**合成内容**验证白名单真的生效——
//	    哈希命中才删、改过就跳过、缺失就跳过。
//
// B 层刻意不用仓库里那 6 个真实孤儿文件当输入：它们是本机制的**清理对象**，
// 一旦 update 跑过就不存在了。测试若依赖自己的清理目标，等于给自己埋一颗
// 「跑一次 update 就红」的雷。

// A 层：真实条目。
//
// 断言点从「数手写表」改成「查 AllMigrations() 的结果」：退役条目由登记簿 ×
// 当前资产自动生成，再数一遍表等于既验表又验生成逻辑，表被绕过也照样绿。
func TestChannelSkillDeleteEntriesAreWellFormed(t *testing.T) {
	if got, want := len(channelSkillFiles), 6; got != want {
		t.Fatalf("channelSkillFiles = %d 条, want %d", got, want)
	}
	if got, want := len(channelSkillRoots), 3; got != want {
		t.Fatalf("channelSkillRoots = %d 个, want %d（.agents / .claude / .pi 都要覆盖）", got, want)
	}

	var entries []MigrationItem
	var retired []MigrationItem
	for _, m := range AllMigrations() {
		if m.Type != MigrationSafeFileDelete {
			continue
		}
		if strings.HasPrefix(m.From, ".agents/skills/specrune-channel/") ||
			strings.HasPrefix(m.From, ".claude/skills/specrune-channel/") ||
			strings.HasPrefix(m.From, ".pi/skills/specrune-channel/") {
			entries = append(entries, m)
		} else {
			retired = append(retired, m)
		}
	}
	if got, want := len(entries), len(channelSkillFiles)*len(channelSkillRoots); got != want {
		t.Fatalf("channel 的 safe-file-delete 条目 = %d 条, want %d", got, want)
	}
	// 期望值同样从登记簿算：start 1 + session-insight 2，各三个根。
	wantRetired := 0
	for _, s := range retiredSkillSweeps(retiredSkills, liveSkillNames()) {
		wantRetired += len(s.Files) * len(channelSkillRoots)
	}
	if wantRetired == 0 {
		t.Fatal("退役条目为 0：登记簿没生效，下面关于退役条目的断言会空转")
	}
	if got := len(retired); got != wantRetired {
		t.Fatalf("退役技能的 safe-file-delete 条目 = %d 条, want %d（登记簿文件数 × 三个根）", got, wantRetired)
	}

	seen := map[string]bool{}
	for _, m := range append(entries, retired...) {
		if m.Version != "0.1.2" && m.Version != "0.6.7" {
			t.Errorf("%s 的 Version = %q, want 0.1.2 或 0.6.7", m.From, m.Version)
		}
		if len(m.AllowedHashes) != 1 || m.AllowedHashes[0] == "" {
			t.Errorf("%s 的 AllowedHashes 必须恰好一个非空哈希，实际 %v", m.From, m.AllowedHashes)
		}
		if !filepath.IsAbs(m.From) && m.From[0] == '/' {
			t.Errorf("%s 应为 POSIX 相对路径", m.From)
		}
		if seen[m.From] {
			t.Errorf("路径重复：%s", m.From)
		}
		seen[m.From] = true
		if m.Reason == "" {
			t.Errorf("%s 缺 Reason：删除不可逆，得说清为什么", m.From)
		}
	}

	// 三个路径根都要覆盖，否则停在旧版本或 Claude 安装层写过的用户会漏掉。
	for _, want := range []string{
		".agents/skills/specrune-channel/SKILL.md",
		".claude/skills/specrune-channel/SKILL.md",
		".pi/skills/specrune-channel/SKILL.md",
		".agents/skills/specrune-start/SKILL.md",
		".claude/skills/specrune-start/SKILL.md",
		".agents/skills/specrune-session-insight/SKILL.md",
		".agents/skills/specrune-session-insight/references/cli-quick-reference.md",
	} {
		if !seen[want] {
			t.Errorf("缺少条目 %s", want)
		}
	}
}

// B 层：机制正确性。合成内容，不依赖真实孤儿文件。
func TestSafeFileDeleteOnlyDeletesUnmodifiedContent(t *testing.T) {
	const (
		rel      = ".agents/skills/ghost/SKILL.md"
		original = "原始内容"
		edited   = "原始内容（用户改过一个字）"
	)

	migrations := []MigrationItem{{
		Type:          MigrationSafeFileDelete,
		From:          rel,
		Version:       "0.1.2",
		Description:   "合成用例",
		AllowedHashes: []string{ComputeHash(original)},
	}}
	abs := func(cwd string) string { return filepath.Join(cwd, filepath.FromSlash(rel)) }

	// ① 哈希命中 → delete → 文件真的消失。
	t.Run("未改动则删除", func(t *testing.T) {
		cwd := newSafeDeleteRepo(t)
		writeFileForTest(t, abs(cwd), original)

		got := classifyOne(t, migrations, cwd, rel)
		if got.Action != "delete" {
			t.Fatalf("Action = %q, want delete", got.Action)
		}
		if n := ExecuteSafeFileDeletes([]SafeFileDelete{got}, cwd); n != 1 {
			t.Errorf("ExecuteSafeFileDeletes = %d, want 1", n)
		}
		if _, err := os.Stat(abs(cwd)); !os.IsNotExist(err) {
			t.Error("文件未被删除")
		}
	})

	// ② **反向断言（最关键）**：用户改过内容 → 必须跳过，且文件留下。
	// 只测「能删」的话，白名单彻底失效也照样全绿。
	t.Run("改动过则跳过并保留", func(t *testing.T) {
		cwd := newSafeDeleteRepo(t)
		writeFileForTest(t, abs(cwd), edited)

		got := classifyOne(t, migrations, cwd, rel)
		if got.Action != "skip-modified" {
			t.Fatalf("Action = %q, want skip-modified（改过的文件绝不能删）", got.Action)
		}
		if n := ExecuteSafeFileDeletes([]SafeFileDelete{got}, cwd); n != 0 {
			t.Errorf("ExecuteSafeFileDeletes = %d, want 0", n)
		}
		if _, err := os.Stat(abs(cwd)); err != nil {
			t.Error("用户改过的文件被删了——哈希白名单没起作用")
		}
	})

	// ③ 缺失文件 → skip-missing，不报错（存量仓库上大量条目会走到这里）。
	t.Run("缺失则跳过", func(t *testing.T) {
		cwd := newSafeDeleteRepo(t)
		if got := classifyOne(t, migrations, cwd, rel); got.Action != "skip-missing" {
			t.Errorf("Action = %q, want skip-missing", got.Action)
		}
	})

	// ④ 当前模板重新拥有的路径不产生条目——某版本可能有意恢复这条路径。
	t.Run("模板重新拥有则不删", func(t *testing.T) {
		cwd := newSafeDeleteRepo(t)
		writeFileForTest(t, abs(cwd), original)

		classified := ClassifySafeFileDeletes(migrations, cwd, nil, map[string]bool{rel: true}, false)
		for _, c := range classified {
			if c.Action == "delete" {
				t.Error("模板仍拥有的路径被判为 delete")
			}
		}
	})
}

// TestRetiredSkillRegistryMatchesAssets 是登记簿与嵌入资产的双向一致守护。
//
// 单向断言留不住漏写的最后一段：资产里新增一个技能却被当成「退役」写进登记簿，
// 或者登记簿里某条已悄悄回到资产，都不会让任何删除条目出错——条目只是不再产出，
// 或者永远产出。所以两个方向都要红，且要指名是哪个技能。
func TestRetiredSkillRegistryMatchesAssets(t *testing.T) {
	live := liveSkillNames()
	if len(live) == 0 {
		t.Fatal("资产里没有任何技能：本守护会空转")
	}

	known := map[string]bool{}
	for _, s := range retiredSkills {
		if known[s.Skill] {
			t.Errorf("登记簿里 %s 出现两次", s.Skill)
		}
		known[s.Skill] = true
		if live[s.Skill] {
			t.Errorf("登记簿里的 %s 仍在嵌入资产中：它没有被退役，不该出现在登记簿里", s.Skill)
		}
		if s.Version == "" {
			t.Errorf("%s 缺退役版本", s.Skill)
		}
		if s.Reason == "" {
			t.Errorf("%s 缺删除理由（删除不可逆，用户得看得到为什么）", s.Skill)
		}
		if len(s.Files) == 0 {
			t.Errorf("%s 没有登记任何文件：不会有条目产出", s.Skill)
		}
		for rel, body := range s.Files {
			if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") {
				t.Errorf("%s 的文件路径 %q 必须是相对技能目录的 POSIX 路径", s.Skill, rel)
			}
			if body == "" {
				t.Errorf("%s/%s 的正文为空：哈希会对上所有空文件", s.Skill, rel)
			}
		}
	}

	// 另一方向：已知退役名单必须真的产出条目。上面口径是「登记簿 ⊇ 资产外技能」，
	// 这条保证「登记簿没有漏掉任何一个已退役技能」——漏写不会报错，只会让残留活下来。
	produced := map[string]bool{}
	for _, m := range AllMigrations() {
		if m.Type != MigrationSafeFileDelete {
			continue
		}
		for _, s := range retiredSkills {
			if strings.HasPrefix(m.From, ".agents/skills/"+s.Skill+"/") {
				produced[s.Skill] = true
			}
		}
	}
	for _, s := range retiredSkills {
		if !produced[s.Skill] {
			t.Errorf("登记簿里的 %s 没有产出任何 safe-file-delete 条目", s.Skill)
		}
	}
}

// TestRetiredSkillDeletesPreserveModifiedCopies 把 R4 钉在**真实登记簿条目**上。
//
// B 层那个用例喂的是合成条目：它证明的是分类器这一层，证明不了登记簿产出的
// 白名单真的等于退役正文——哈希算错任何一个字节，副本会被静默判成
// skip-modified、永远留着，而合成用例照样全绿。所以这里拿 AllMigrations()
// 里的真实条目跑一遍：原样写入 → 必须 delete，改一个字节 → 必须保留。
func TestRetiredSkillDeletesPreserveModifiedCopies(t *testing.T) {
	sweeps := retiredSkillSweeps(retiredSkills, liveSkillNames())
	if len(sweeps) == 0 {
		t.Fatal("没有退役技能：本用例会空转")
	}
	for _, s := range sweeps {
		for rel, body := range s.Files {
			from := ".agents/skills/" + s.Skill + "/" + rel
			t.Run(s.Skill+"/"+rel, func(t *testing.T) {
				t.Run("原样副本被删除", func(t *testing.T) {
					cwd := newSafeDeleteRepo(t)
					abs := filepath.Join(cwd, filepath.FromSlash(from))
					writeFileForTest(t, abs, body)

					got := classifyOne(t, AllMigrations(), cwd, from)
					if got.Action != "delete" {
						t.Fatalf("Action = %q, want delete（白名单与退役正文不符？）", got.Action)
					}
					if n := ExecuteSafeFileDeletes([]SafeFileDelete{got}, cwd); n != 1 {
						t.Errorf("ExecuteSafeFileDeletes = %d, want 1", n)
					}
					if _, err := os.Stat(abs); !os.IsNotExist(err) {
						t.Error("未改动的退役副本未被删除")
					}
				})

				// 反向断言：R4 的承诺是「用户改过就保留」，只测能删等于没测。
				t.Run("改过的副本被保留", func(t *testing.T) {
					cwd := newSafeDeleteRepo(t)
					abs := filepath.Join(cwd, filepath.FromSlash(from))
					writeFileForTest(t, abs, body+"\n用户加了一行")

					got := classifyOne(t, AllMigrations(), cwd, from)
					if got.Action != "skip-modified" {
						t.Fatalf("Action = %q, want skip-modified（改过的副本绝不能删）", got.Action)
					}
					if n := ExecuteSafeFileDeletes([]SafeFileDelete{got}, cwd); n != 0 {
						t.Errorf("ExecuteSafeFileDeletes = %d, want 0", n)
					}
					if _, err := os.Stat(abs); err != nil {
						t.Error("用户改过的退役副本被删了——哈希白名单没起作用")
					}
				})
			})
		}
	}
}

// TestRetiredSkillDeletesCoverClaudeRoot 钉住 .claude/skills 清理根：旧版 Claude
// 安装层实际写过这个路径，漏掉根会让未改动副本永远残留。
func TestRetiredSkillDeletesCoverClaudeRoot(t *testing.T) {
	sweeps := retiredSkillSweeps(retiredSkills, liveSkillNames())
	var target retiredSkillSource
	for _, s := range sweeps {
		if s.Skill == "specrune-start" {
			target = s
			break
		}
	}
	if target.Skill == "" {
		t.Fatal("登记簿里缺 specrune-start：本用例会空转")
	}
	body := target.Files["SKILL.md"]
	from := ".claude/skills/" + target.Skill + "/SKILL.md"

	t.Run("原样副本被删除", func(t *testing.T) {
		cwd := newSafeDeleteRepo(t)
		abs := filepath.Join(cwd, filepath.FromSlash(from))
		writeFileForTest(t, abs, body)

		got := classifyOne(t, AllMigrations(), cwd, from)
		if got.Action != "delete" {
			t.Fatalf("Action = %q, want delete（.claude/skills 根未覆盖？）", got.Action)
		}
		if n := ExecuteSafeFileDeletes([]SafeFileDelete{got}, cwd); n != 1 {
			t.Errorf("ExecuteSafeFileDeletes = %d, want 1", n)
		}
		if _, err := os.Stat(abs); !os.IsNotExist(err) {
			t.Error("未改动的 .claude/skills 退役副本未被删除")
		}
	})

	t.Run("改过的副本被保留", func(t *testing.T) {
		cwd := newSafeDeleteRepo(t)
		abs := filepath.Join(cwd, filepath.FromSlash(from))
		writeFileForTest(t, abs, body+"\n用户加了一行")

		got := classifyOne(t, AllMigrations(), cwd, from)
		if got.Action != "skip-modified" {
			t.Fatalf("Action = %q, want skip-modified（改过的副本绝不能删）", got.Action)
		}
		if n := ExecuteSafeFileDeletes([]SafeFileDelete{got}, cwd); n != 0 {
			t.Errorf("ExecuteSafeFileDeletes = %d, want 0", n)
		}
		if _, err := os.Stat(abs); err != nil {
			t.Error("用户改过的 .claude/skills 退役副本被删了")
		}
	})
}

// TestRetiredSkillSweepsSkipsRestoredSkill 钉 R7 的撤回语义：技能回到资产即不再清理。
//
// 用测试内构造的 sweeps 而非改全局资产——否则改回来失败一次，后续用例全被污染。
func TestRetiredSkillSweepsSkipsRestoredSkill(t *testing.T) {
	registry := []retiredSkillSource{
		{Skill: "ghost", Version: "1.0.0", Reason: "合成用例", Files: map[string]string{"SKILL.md": "x"}},
		{Skill: "live", Version: "1.0.0", Reason: "合成用例", Files: map[string]string{"SKILL.md": "y"}},
	}

	sweeps := retiredSkillSweeps(registry, map[string]bool{"live": true})
	if len(sweeps) != 1 || sweeps[0].Skill != "ghost" {
		t.Fatalf("sweeps = %v, want 只剩 ghost（回到资产的那个不该被清理）", sweeps)
	}
	for _, item := range retiredSkillDeletes(sweeps) {
		if strings.Contains(item.From, "/live/") {
			t.Errorf("已重新分发的技能仍产出删除条目：%s", item.From)
		}
	}
}

// TestRetiredSkillRenamesAreDropped 钉 R6：同一技能既更名又退役时，更名条目必须被剔除。
//
// 两种语义相反：更名把旧路径搬到新名，删除要求两者都不存在。共存时改名先搬走目录，
// 删除条目只认新名，被 dirSafeToReplace 整体保留的旧目录就永远漏删。
// 判据必须精确相等：更名条目也指向 `.pi/agents/…` 这类相邻路径，前缀匹配会误伤。
func TestRetiredSkillRenamesAreDropped(t *testing.T) {
	sweeps := []retiredSkillSource{{Skill: "specrune-start", Version: "0.6.7", Reason: "合成用例"}}
	items := []MigrationItem{
		{Type: MigrationRename, From: ".agents/skills/specrune-start", To: ".agents/skills/specrune-start-next"},
		{Type: MigrationRename, From: ".pi/skills/specrune-start", To: ".pi/skills/specrune-start-next"},
		// 前缀相同但不是退役目录本身：必须留下。
		{Type: MigrationRename, From: ".pi/agents/specrune-start.md", To: ".pi/agents/specrune-review.md"},
		{Type: MigrationRename, From: ".agents/skills/specrune-start-extra", To: ".agents/skills/x"},
		{Type: MigrationRename, From: ".agents/skills/specrune-check", To: ".agents/skills/specrune-review"},
	}

	kept := map[string]bool{}
	for _, item := range dropRenamesOfRetiredSkills(items, sweeps) {
		kept[item.From] = true
	}
	for _, banned := range []string{".agents/skills/specrune-start", ".pi/skills/specrune-start"} {
		if kept[banned] {
			t.Errorf("退役技能的更名条目未被剔除：%s", banned)
		}
	}
	for _, want := range []string{
		".pi/agents/specrune-start.md",
		".agents/skills/specrune-start-extra",
		".agents/skills/specrune-check",
	} {
		if !kept[want] {
			t.Errorf("剔除逻辑误伤了不相关条目：%s", want)
		}
	}
}

// TestRetiredSkillEntriesMatchFrozenHashes 是登记簿的 provenance 门禁。
//
// 正文抄错一个字节不会报错，只会让白名单失配、清理静默失效——正是本任务要
// 消灭的失效模式。这三个值取自 9a1fd48^ 的嵌入资产、经 ComputeHash 复算，
// 改它必须重走 provenance 流程（git show 取正文再核），不能凭印象改。
func TestRetiredSkillEntriesMatchFrozenHashes(t *testing.T) {
	frozen := map[string]map[string]string{
		"specrune-start": {
			"SKILL.md": "37ae5e38c913b0dacee7d982bf38d82572f4ab82880e06e614c45786aa3bff58",
		},
		"specrune-session-insight": {
			"SKILL.md":                          "b9c99d9d869d9969c19ec9194e8235136b02efe91703af48b1b07f9943d8a0db",
			"references/cli-quick-reference.md": "9d25b5812125eeb41e7845ccf1751e064c5a9dbacabdf540bc478b91e2bf7e78",
		},
	}

	got := map[string]map[string]string{}
	for _, s := range retiredSkills {
		got[s.Skill] = map[string]string{}
		for rel, body := range s.Files {
			got[s.Skill][rel] = ComputeHash(body)
		}
	}
	if len(got) != len(frozen) {
		t.Fatalf("登记簿技能数 = %d, want %d", len(got), len(frozen))
	}
	for skill, files := range frozen {
		if len(got[skill]) != len(files) {
			t.Errorf("%s 登记的文件数 = %d, want %d", skill, len(got[skill]), len(files))
		}
		for rel, want := range files {
			if got[skill][rel] != want {
				t.Errorf("%s/%s 的指纹与冻结值不符：\n  登记簿 = %s\n  冻结值 = %s\n"+
					"  正文取自 9a1fd48^；失配说明抄错或换行/BOM 被改动，改正文而不是改这里。",
					skill, rel, got[skill][rel], want)
			}
		}
	}
}

// TestRetiredSkillDeletesKeepPublishedShape 钉已发布条目的对外形状。
//
// Version 必须是真实 tag 的字面量：safe-file-delete 不进版本区间，但它会出现在
// 诊断里；`v0.6.6-26-g…` 这种构建期串落进来就是无法回改的污染。
// 顺序也必须稳定——条目每次跑都换序，会让「这次到底改了什么」没法用 diff 看。
func TestRetiredSkillDeletesKeepPublishedShape(t *testing.T) {
	sweeps := retiredSkillSweeps(retiredSkills, liveSkillNames())
	items := retiredSkillDeletes(sweeps)
	if len(items) == 0 {
		t.Fatal("没有退役条目")
	}

	index := map[string]int{}
	for i, item := range items {
		index[item.From] = i
		if item.Version != "0.6.7" {
			t.Errorf("%s 的 Version = %q, want 字面量 0.6.7", item.From, item.Version)
		}
		if strings.Contains(item.Version, "-g") || strings.HasSuffix(item.Version, "-dev") {
			t.Errorf("%s 的 Version 像构建期产物：%q", item.From, item.Version)
		}
	}

	// 每个技能在 channelSkillRoots 的每个根下按相对路径排序；根在外层，
	// 与改造前手写表（root → skill → rel）的产出顺序逐条一致。
	want := []string{
		".agents/skills/specrune-start/SKILL.md",
		".claude/skills/specrune-start/SKILL.md",
		".pi/skills/specrune-start/SKILL.md",
		".agents/skills/specrune-session-insight/SKILL.md",
		".agents/skills/specrune-session-insight/references/cli-quick-reference.md",
		".claude/skills/specrune-session-insight/SKILL.md",
		".claude/skills/specrune-session-insight/references/cli-quick-reference.md",
		".pi/skills/specrune-session-insight/SKILL.md",
		".pi/skills/specrune-session-insight/references/cli-quick-reference.md",
	}
	if len(sweeps) == len(retiredSkills) {
		if len(items) != len(want) {
			t.Fatalf("退役条目 = %d 条, want %d", len(items), len(want))
		}
		for i, from := range want {
			if items[i].From != from {
				t.Errorf("第 %d 条 = %s, want %s（顺序变化会让 update 输出失去可比性）", i, items[i].From, from)
			}
		}
	}
	if len(index) != len(items) {
		t.Error("退役条目里有重复路径")
	}
}

func classifyOne(t *testing.T, migrations []MigrationItem, cwd, rel string) SafeFileDelete {
	t.Helper()
	classified := ClassifySafeFileDeletes(migrations, cwd, nil, map[string]bool{}, false)
	for _, c := range classified {
		if c.Item.From == rel {
			return c
		}
	}
	t.Fatalf("未找到 %s 的分类结果", rel)
	return SafeFileDelete{}
}

// newSafeDeleteRepo 造一个含 .specrune/ 的最小仓库。
// RemoveHash 会 LoadHashes→SaveHashes，缺目录会直接失败。
func newSafeDeleteRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o700); err != nil {
		t.Fatalf("建 .specrune 失败: %v", err)
	}
	return root
}

func writeFileForTest(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
}

// TestChannelSkillHashesMatchGolden 是本任务最要紧的一条断言。
//
// 前面那些用例守护的是**机制**（哈希命中才删），但没人守护**这份白名单的
// 哈希值本身**。开发期间 forum.md 的哈希从换行的终端输出里手抄错了一位
// （…522b 写成 …522e），机制安静地判成 skip-modified，那个文件没被清理——
// 直到实跑 update 才暴露。哈希失配不报错，这正是 req:cli-commands#delete-contract 列的头号风险。
//
// testdata/channel-skill-hashes.txt 是取自 git 历史（f128ae9^）经真正
// ComputeHash 核验过的权威副本。改它需要重走 provenance 流程，不能凭印象改。
func TestChannelSkillHashesMatchGolden(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "channel-skill-hashes.txt"))
	if err != nil {
		t.Fatalf("读黄金文件失败: %v", err)
	}

	golden := map[string]string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			t.Fatalf("黄金文件格式不对（应为 路径<TAB>哈希）: %q", line)
		}
		golden[parts[0]] = parts[1]
	}

	if len(golden) != len(channelSkillFiles) {
		t.Fatalf("黄金文件 %d 条, channelSkillFiles %d 条", len(golden), len(channelSkillFiles))
	}
	for _, f := range channelSkillFiles {
		want, ok := golden[f.rel]
		if !ok {
			t.Errorf("黄金文件缺 %s", f.rel)
			continue
		}
		if f.hash != want {
			t.Errorf("%s 的哈希与黄金文件不符：\n  manifestprune.go = %s\n  黄金文件        = %s\n"+
				"  若确认新值正确，改 testdata/channel-skill-hashes.txt 并说明 provenance；"+
				"若抄错了，改 manifestprune.go。", f.rel, f.hash, want)
		}
	}
}

// TestSafeFileDeleteExcludedFromVersionRange 钉 req:cli-commands#delete-contract 的版本区间排除。
//
// safe-file-delete 由 ClassifySafeFileDeletes 读全量清单判定，不按版本生效。
// 若混进 MigrationsForVersion，空升级会打印「分析迁移…」噪声，还会把纯清理升级
// 误读成需要迁移的升级。这条排除必须守住。
func TestSafeFileDeleteExcludedFromVersionRange(t *testing.T) {
	for _, item := range MigrationsForVersion("0.1.1", "0.1.2") {
		if item.Type == MigrationSafeFileDelete {
			t.Errorf("safe-file-delete 不该出现在版本区间结果里: %s", item.From)
		}
	}
	// 该区间里只有 safe-file-delete 条目，排除后必须为空——这正是被删掉的
	// MigrationMetadataFor 用例原本锁的「纯清理升级不算迁移」。
	if got := len(MigrationsForVersion("0.1.1", "0.1.2")); got != 0 {
		t.Errorf("仅有 safe-file-delete 的区间不应产生迁移项，实际 %d 条", got)
	}
	// 反向：全量清单里必须仍然有它们（否则机制被整体关掉了）。
	var total int
	for _, item := range AllMigrations() {
		if item.Type == MigrationSafeFileDelete {
			total++
		}
	}
	if total == 0 {
		t.Error("AllMigrations() 里不该没有 safe-file-delete 条目")
	}
}

// TestSafeFileDeleteRespectsProtections 覆盖 req:cli-commands#delete-guard 承诺但此前漏测的两个分支。
func TestSafeFileDeleteRespectsProtections(t *testing.T) {
	rel := ".specrune/spec/backend/quality-guidelines.md"
	migrations := []MigrationItem{{
		Type:          MigrationSafeFileDelete,
		From:          rel,
		Version:       "0.1.2",
		Description:   "合成用例",
		AllowedHashes: []string{"whatever"},
	}}

	t.Run("受保护路径不删", func(t *testing.T) {
		cwd := newSafeDeleteRepo(t)
		abs := filepath.Join(cwd, filepath.FromSlash(rel))
		writeFileForTest(t, abs, "whatever")
		classified := ClassifySafeFileDeletes(migrations, cwd, nil, map[string]bool{}, false)
		if len(classified) != 1 || classified[0].Action != "skip-protected" {
			t.Fatalf("Action = %v, want skip-protected", classified)
		}
		if ExecuteSafeFileDeletes(classified, cwd) != 0 {
			t.Error("受保护路径被删了")
		}
		if _, err := os.Stat(abs); err != nil {
			t.Error("受保护文件消失")
		}
	})

	t.Run("命中 update.skip 则跳过", func(t *testing.T) {
		// 路径必须**不受保护**：分类里保护检查排在 update-skip 之前
		//（updater.go 的 IsProtectedPath 先于 pathSkipped），拿受保护路径
		// 来测这条分支只会拿到 skip-protected，测不到想要的东西。
		// 保护优先于 skip 是刻意的——它是更强的保证。
		rel := ".agents/skills/ghost/SKILL.md"
		migrations := []MigrationItem{{
			Type:          MigrationSafeFileDelete,
			From:          rel,
			Version:       "0.1.2",
			Description:   "合成用例",
			AllowedHashes: []string{"whatever"},
		}}
		cwd := newSafeDeleteRepo(t)
		abs := filepath.Join(cwd, filepath.FromSlash(rel))
		writeFileForTest(t, abs, "whatever")

		classified := ClassifySafeFileDeletes(migrations, cwd, []string{".agents/skills"}, map[string]bool{}, false)
		if len(classified) != 1 || classified[0].Action != "skip-update-skip" {
			t.Fatalf("Action = %v, want skip-update-skip", classified)
		}
		if ExecuteSafeFileDeletes(classified, cwd) != 0 {
			t.Error("命中 skip 的路径被删了")
		}
		if _, err := os.Stat(abs); err != nil {
			t.Error("命中 skip 的文件消失")
		}
	})
}
