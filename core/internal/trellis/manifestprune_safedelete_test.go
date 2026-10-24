package trellis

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
//	A 层（真实条目）：12 条条目在位、形状正确、哈希非空。
//	B 层（机制正确性）：用**合成内容**验证白名单真的生效——
//	    哈希命中才删、改过就跳过、缺失就跳过。
//
// B 层刻意不用仓库里那 6 个真实孤儿文件当输入：它们是本机制的**清理对象**，
// 一旦 update 跑过就不存在了。测试若依赖自己的清理目标，等于给自己埋一颗
// 「跑一次 update 就红」的雷。

// A 层：真实条目。
func TestChannelSkillDeleteEntriesAreWellFormed(t *testing.T) {
	if got, want := len(channelSkillFiles), 6; got != want {
		t.Fatalf("channelSkillFiles = %d 条, want %d", got, want)
	}
	if got, want := len(channelSkillRoots), 2; got != want {
		t.Fatalf("channelSkillRoots = %d 个, want %d（.agents 与 .pi 都要覆盖）", got, want)
	}

	var entries []MigrationItem
	var retired []MigrationItem
	for _, m := range AllMigrations() {
		if m.Type != MigrationSafeFileDelete {
			continue
		}
		if strings.HasPrefix(m.From, ".agents/skills/specrune-channel/") ||
			strings.HasPrefix(m.From, ".pi/skills/specrune-channel/") {
			entries = append(entries, m)
		} else {
			retired = append(retired, m)
		}
	}
	if got, want := len(entries), len(channelSkillFiles)*len(channelSkillRoots); got != want {
		t.Fatalf("channel 的 safe-file-delete 条目 = %d 条, want %d", got, want)
	}
	if got, want := len(retired), 6; got != want {
		t.Fatalf("10-24 退役技能的 safe-file-delete 条目 = %d 条, want %d（start 1 + session-insight 2，各两根）", got, want)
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
	// 两个路径根都要覆盖，否则停在 0.1.1 之前的用户漏掉。
	for _, want := range []string{
		".agents/skills/specrune-channel/SKILL.md",
		".pi/skills/specrune-channel/SKILL.md",
		".agents/skills/specrune-start/SKILL.md",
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

// classifyOne 只关心某一条路径的分类结果。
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
// 若混进 MigrationsForVersion，会连带两个后果：空升级打印「分析迁移…」噪声；
// MigrationMetadataFor 据此把普通升级误判成破坏性——后者违反 req:cli-commands#delete-decision-record 判据 3，
// 且今天的无害只是因为硬闸门恰好还要求 pendingCount > 0，属偶然耦合。
func TestSafeFileDeleteExcludedFromVersionRange(t *testing.T) {
	for _, item := range MigrationsForVersion("0.1.1", "0.1.2") {
		if item.Type == MigrationSafeFileDelete {
			t.Errorf("safe-file-delete 不该出现在版本区间结果里: %s", item.From)
		}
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

// TestMigrationMetadataNotBreakingForSafeDeleteOnly 钉 req:cli-commands#delete-decision-record 判据 3：
// 只有 safe-file-delete 的版本区间不得被判为破坏性升级。
func TestMigrationMetadataNotBreakingForSafeDeleteOnly(t *testing.T) {
	md := MigrationMetadataFor("0.1.1", "0.1.2")
	if md.Breaking || md.RecommendMigrate {
		t.Errorf("仅含 safe-file-delete 的区间被判为破坏性升级：%+v", md)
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
