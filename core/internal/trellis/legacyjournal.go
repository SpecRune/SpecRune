package trellis

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 旧 journal 的解析原语（req:sessions-memory#read-side-single-generation）。
//
// 这些函数与下面的转换器同处一个文件，而**不再**被读侧 timeline.go 引用：
// 运行期读路径已收敛为只读逐会话记录，journal 解析知识隔离在这一次性转换里。
// 保留它们（而不是删除）是刻意的——「什么算一个 journal 条目」必须与迁移前
// 读侧是同一份定义，否则迁移会逐块分叉。
var (
	// sessionHeadingRe 把文件切成 `## Session N:` 条目。只读旧 journal。
	sessionHeadingRe = regexp.MustCompile(`^## Session (\d+):`)
	// journalTrailingRe 从 `journal-<N>` 取编号。
	journalTrailingRe = regexp.MustCompile(`(\d+)$`)
	// 字段抽取用的行首锚。**刻意不复用** `sessionHeadingRe`：`(?m)` 下的 `$` 在
	// Go 里只匹配 `\n` 前，CRLF 文件的 `\r` 会留在末尾，把 commit oid 粘上回车。
	timelineDateRe    = regexp.MustCompile(`^\*\*Date\*\*:[ \t]*(.*)$`)
	timelineTaskRe    = regexp.MustCompile(`^\*\*Task\*\*:[ \t]*(.*)$`)
	timelineBranchRe  = regexp.MustCompile(`^\*\*Branch\*\*:[ \t]*(.*)$`)
	timelinePackageRe = regexp.MustCompile(`\*\*Package\*\*:[ \t]*`)
)

// journalFileNum 从 `journal-<N>.md` 取编号；取不到时返回 0。
func journalFileNum(base string) int {
	stem := strings.TrimSuffix(base, ".md")
	if m := journalTrailingRe.FindStringSubmatch(stem); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	return 0
}

// timelineChunk 是一个 `## Session N:` 区块的行切片。
type timelineChunk struct {
	lines []string
}

// splitTimelineEntries 按 `## Session N:` 标题把行切成条目。
func splitTimelineEntries(lines []string) []timelineChunk {
	var chunks []timelineChunk
	var cur []string
	for _, line := range lines {
		if sessionHeadingRe.MatchString(line) {
			if len(cur) > 0 {
				chunks = append(chunks, timelineChunk{lines: cur})
			}
			cur = []string{line}
			continue
		}
		if len(cur) > 0 {
			cur = append(cur, line)
		}
	}
	if len(cur) > 0 {
		chunks = append(chunks, timelineChunk{lines: cur})
	}
	return chunks
}

// entryTimelineNum 从 `## Session N: title` 标题行取编号。
func entryTimelineNum(heading string) int {
	m := sessionHeadingRe.FindStringSubmatch(strings.TrimRight(heading, "\r"))
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// parseTimelineEntry 抽一条 legacy journal 条目的字段。
func parseTimelineEntry(chunk timelineChunk) TimelineEntry {
	e := TimelineEntry{Num: entryTimelineNum(chunk.lines[0])}
	if e.Num == 0 {
		return e
	}
	// 标题 = 标题行 `## Session N: ` 之后的剩余部分。
	if _, after, ok := strings.Cut(chunk.lines[0], ": "); ok {
		e.Title = strings.TrimSpace(after)
	}

	e.Commits, e.Status, e.NextStep = timelineSections(chunk.lines[1:])

	section := ""
	for _, line := range chunk.lines[1:] {
		if h, ok := strings.CutPrefix(line, "### "); ok {
			name := strings.TrimSpace(h)
			if timelineSectionEnds[name] {
				section = name
			} else {
				section = "" // 未知小节：里面的行不该被字段正则误吃
			}
			continue
		}
		// 头部字段只在无小节时匹配，命中即定值——同名键首次出现才是标题行的字段。
		if section != "" {
			continue
		}
		if e.Date == "" {
			if m := timelineDateRe.FindStringSubmatch(line); m != nil {
				e.Date = strings.TrimSpace(m[1])
			}
		}
		if e.Task == "" {
			if m := timelineTaskRe.FindStringSubmatch(line); m != nil {
				e.Task = strings.TrimSpace(timelinePackageRe.ReplaceAllString(m[1], ""))
			}
		}
		if e.Branch == "" {
			if m := timelineBranchRe.FindStringSubmatch(line); m != nil {
				e.Branch = strings.Trim(strings.TrimSpace(m[1]), "`")
			}
		}
	}
	return e
}

// 旧 journal → 逐会话记录的一次性转换（req:sessions-memory#journal-to-session-conversion）。
//
// 这是 `import` 统一迁移入口中的一步：在 `.trellis` 整树搬迁到 `.specrune`
// 之后、幂等补缺之前，把 `.specrune/workspace/<dev>/journal-*.md` 的每个
// `## Session N:` 块逐字转成 `.specrune/sessions/<id>.md`（Phase 3）。
//
// 保真底线（用户裁决）：
//   - 全部可解析条目**逐字保留**：正文原样进记录，不做摘要/改写；
//   - 坏块跳过并**逐条报告**，不因个别坏块让整批失败；
//   - **显示顺序不变**：合成的 created 严格递增，使迁移后 collectTimeline
//     的排序结果与迁移前逐条一致（AC 1）。
//
// 源 journal 在转换成功后移除——原件已在 import 全量备份中，工作区旧
// journal 因此为空，运行期读路径不会再读到两份（AC 5）。
//
// 解析复用 legacy 读侧的 `journalFiles` / `splitTimelineEntries` /
// `parseTimelineEntry`，保证「什么算一个条目」与迁移前读侧**同一份定义**，
// 两侧各判一次必然分叉。Phase 4 删除 legacy 读代码时，这些函数会从
// timeline.go / session.go 移入本文件（本文件即为它们的下一个归宿）。

// LegacyBadBlock 是一条被跳过的坏块（无 `## Session N:` 标题或 Num==0）。
type LegacyBadBlock struct {
	// Source 是源 journal 的仓库相对 POSIX 路径。
	Source string
	// Seq 是坏块在文件内的块序号（1 起；整个文件无任何块时为 0）。
	Seq int
	// Reason 是跳过原因，供 import 报告逐条展示。
	Reason string
}

// LegacyJournalReport 是一次 journal→记录转换的结果。
type LegacyJournalReport struct {
	// Converted 是本次新写入的记录数。
	Converted int
	// Existing 是因 legacy_source 已存在而跳过的条目数（幂等重入）。
	Existing int
	// Removed 是转换后被移除的源 journal（仓库相对 POSIX 路径）。
	Removed []string
	// Retained 是因含坏块而**保留未删**的源 journal（仓库相对 POSIX 路径）。
	//
	// 「报告 ≠ 保护」：坏块此前只被计入 BadBlocks 就照删源文件，用户看到
	// 「跳过了坏块」却已拿不回内容。含坏块的源文件必须留在磁盘上，其余已
	// 完整转换的照常删除（req:sessions-memory#journal-to-session-conversion）。
	Retained []string
	// BadBlocks 是被跳过的坏块，逐条报告。
	BadBlocks []LegacyBadBlock
}

// legacyJournalCandidate 是扫描阶段的一个可解析条目（尚未合成 created/ID）。
type legacyJournalCandidate struct {
	developer string
	fileNum   int
	seq       int // 块在文件内的序（0 起，与 collectTimeline 的 legacy seq 一致）
	source    string
	entry     TimelineEntry
	body      string // 旧 journal 块原文（逐字）
	when      time.Time
	hasWhen   bool
	created   time.Time // 合成后的严格递增时间
}

// CountLegacyJournals 只扫描不落盘，供 `--dry-run` 报告
// 「将转换 N 条 / 将跳过 M 个坏块」。root 仅用于把来源写成仓库相对路径，
// workspaceDir 是待扫描的 workspace 根（旧根或新根）。
func CountLegacyJournals(root, workspaceDir string) (int, []LegacyBadBlock) {
	cands, bad := scanLegacyJournals(root, workspaceDir)
	return len(cands), bad
}

// ConvertLegacyJournals 把 root 下 `.specrune/workspace/*/journal-*.md`
// 逐块转为 `.specrune/sessions/<id>.md`，全部写成功后移除源 journal。
//
// 幂等：已存在 frontmatter 来源键 `legacy_source` 的条目跳过（Existing++）。
// 任一记录写失败即返回错误且不执行移除（源文件保持现场）。
func ConvertLegacyJournals(root string) (*LegacyJournalReport, error) {
	report := &LegacyJournalReport{}
	workspaceDir := filepath.Join(root, DirWorkflow, DirWorkspace)
	cands, bad := scanLegacyJournals(root, workspaceDir)
	report.BadBlocks = bad

	// 存量记录：ID 查重集 + 来源键集（幂等重入）。
	existingIDs := map[string]bool{}
	existingSources := map[string]bool{}
	for _, path := range sessionRecordFiles(root) {
		existingIDs[strings.TrimSuffix(filepath.Base(path), ".md")] = true
		if raw, err := os.ReadFile(path); err == nil {
			if fields, _, ok := parseSessionRecordFrontmatter(PyReadLines(string(raw))); ok {
				if src := fields["legacy_source"]; src != "" {
					existingSources[src] = true
				}
			}
		}
	}

	// 先剔除已迁移来源，再合成 created——已存在的记录保持原样不重写。
	var pending []legacyJournalCandidate
	for _, c := range cands {
		if existingSources[legacySourceKey(c.developer, c.fileNum, c.seq)] {
			report.Existing++
			continue
		}
		pending = append(pending, c)
	}
	assignLegacyCreated(pending)

	sessionsDir := SessionRecordsDir(root)
	for _, c := range pending {
		id := legacyRecordID(c, existingIDs)
		existingIDs[id] = true
		rec := SessionRecord{
			ID:           id,
			Created:      c.created.UTC().Format(time.RFC3339),
			Developer:    c.developer,
			Branch:       c.entry.Branch,
			Task:         c.entry.Task,
			Status:       c.entry.Status,
			Title:        c.entry.Title,
			LegacySource: legacySourceKey(c.developer, c.fileNum, c.seq),
			RawBody:      c.body,
		}
		if err := WriteTextHostNewline(filepath.Join(sessionsDir, id+".md"), renderSessionRecord(rec), 0o644); err != nil {
			return report, fmt.Errorf("写记录失败 %s: %w", id, err)
		}
		report.Converted++
	}

	removed, retained, rerr := removeLegacyJournalFiles(root, workspaceDir, bad)
	report.Removed = removed
	report.Retained = retained
	if rerr != nil {
		return report, rerr
	}
	return report, nil
}

// scanLegacyJournals 枚举 workspaceDir 下的全部开发者目录与 journal 文件，
// 逐块解析。返回可解析条目（未合成 created/ID）与坏块清单。
func scanLegacyJournals(root, workspaceDir string) ([]legacyJournalCandidate, []LegacyBadBlock) {
	devEntries, err := os.ReadDir(workspaceDir)
	if err != nil {
		return nil, nil
	}
	var candidates []legacyJournalCandidate
	var bad []LegacyBadBlock
	for _, de := range devEntries {
		if !de.IsDir() {
			continue
		}
		dev := de.Name()
		devDir := filepath.Join(workspaceDir, dev)
		for _, f := range journalFiles(devDir) {
			raw, err := os.ReadFile(f)
			if err != nil {
				bad = append(bad, LegacyBadBlock{Source: relPosix(root, f), Seq: 0, Reason: "读取失败: " + err.Error()})
				continue
			}
			chunks := splitTimelineEntries(PyReadLines(string(raw)))
			if len(chunks) == 0 {
				if strings.TrimSpace(string(raw)) != "" {
					bad = append(bad, LegacyBadBlock{Source: relPosix(root, f), Seq: 0, Reason: "文件内无 `## Session N:` 块"})
				}
				continue
			}
			num := journalFileNum(filepath.Base(f))
			for i, chunk := range chunks {
				e := parseTimelineEntry(chunk)
				if e.Num <= 0 {
					bad = append(bad, LegacyBadBlock{Source: relPosix(root, f), Seq: i + 1, Reason: "无 `## Session N:` 标题（Num==0）"})
					continue
				}
				c := legacyJournalCandidate{
					developer: dev,
					fileNum:   num,
					seq:       i,
					source:    relPosix(root, f),
					entry:     e,
					body:      strings.Join(chunk.lines, "\n"),
				}
				if t, terr := time.Parse("2006-01-02", e.Date); terr == nil {
					c.when, c.hasWhen = t, true
				}
				candidates = append(candidates, c)
			}
		}
	}
	return candidates, bad
}

// assignLegacyCreated 给候选合成**严格递增**的 created，使其相对顺序与
// 迁移前 `collectTimeline` 的 legacy 排序逐条一致：
//
//   - 排序键与 `timelineItemLess` 对齐——无 Date 者视为最旧排在前，
//     然后 Date（日粒度），同日再按 fileNum、seq；
//   - 同一天的条目在 00:00:00 基础上按序递增秒，跨天按 Date 自然分先后。
//
// 追加 developer 作同日同文件的兜底定序键，让多开发者目录也有确定性总序；
// 单开发者时它不影响与迁移前一致的相对顺序。无 Date 的条目落到 1970-01-01
// （保证排在所有真实日期之前——与 legacy「无日期者更旧」一致）。
func assignLegacyCreated(cands []legacyJournalCandidate) {
	sort.SliceStable(cands, func(i, j int) bool { return legacyCandidateLess(cands[i], cands[j]) })
	const noDateDay = "1970-01-01"
	day := func(c legacyJournalCandidate) string {
		if c.hasWhen {
			return c.when.Format("2006-01-02")
		}
		return noDateDay
	}
	for i := 0; i < len(cands); {
		d := day(cands[i])
		j := i
		for j < len(cands) && day(cands[j]) == d {
			j++
		}
		base, _ := time.Parse("2006-01-02", d)
		for k := i; k < j; k++ {
			cands[k].created = base.Add(time.Duration(k-i) * time.Second)
		}
		i = j
	}
}

func legacyCandidateLess(a, b legacyJournalCandidate) bool {
	switch {
	case a.hasWhen && b.hasWhen:
		if !a.when.Equal(b.when) {
			return a.when.Before(b.when)
		}
	case a.hasWhen != b.hasWhen:
		return !a.hasWhen
	}
	if a.developer != b.developer {
		return a.developer < b.developer
	}
	if a.fileNum != b.fileNum {
		return a.fileNum < b.fileNum
	}
	if a.seq != b.seq {
		return a.seq < b.seq
	}
	return a.source < b.source
}

// legacyRecordID 生成 `<created 的 UTC YYYYMMDDTHHMMSS>-<4hex>`。hex 由
// (developer, fileNum, seq) 确定性派生（同一来源重复转换得同一 ID）；
// 命中存量或本批已用 ID 时换随机位，仍冲突则加长随机位兜底。
func legacyRecordID(c legacyJournalCandidate, exists map[string]bool) string {
	base := c.created.UTC().Format(sessionRecordIDLayout)
	if id := base + "-" + legacySourceHex(c.developer, c.fileNum, c.seq); !exists[id] {
		return id
	}
	for i := 0; i < 64; i++ {
		if id := base + "-" + randomHex(sessionRecordIDHexLen); !exists[id] {
			return id
		}
	}
	return base + "-" + randomHex(16)
}

// legacySourceHex 从 (developer, fileNum, seq) 确定性派生 4 位 hex。
func legacySourceHex(dev string, fileNum, seq int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d", dev, fileNum, seq)))
	return hex.EncodeToString(sum[:])[:sessionRecordIDHexLen]
}

// legacySourceKey 是记录 frontmatter `legacy_source` 的取值，幂等重入的判据。
func legacySourceKey(dev string, fileNum, seq int) string {
	return fmt.Sprintf("%s|%d|%d", dev, fileNum, seq)
}

// removeLegacyJournalFiles 移除 workspaceDir 下**不含坏块**的 `journal-*.md`
// （原件已在全量备份中），返回被移除与被保留的仓库相对 POSIX 路径清单。
//
// 含坏块的源文件必须保留：坏块已逐条报给用户，若仍删源文件，用户拿不回内容
// ——报告 ≠ 保护。其余已完整转换的文件照常删除（按文件粒度，不让一个坏块
// 永久阻塞全部清理）。判据是 bad 里的 Source 集合。
func removeLegacyJournalFiles(root, workspaceDir string, bad []LegacyBadBlock) (removed, retained []string, err error) {
	devEntries, err := os.ReadDir(workspaceDir)
	if err != nil {
		return nil, nil, nil
	}
	keep := make(map[string]bool, len(bad))
	for _, b := range bad {
		keep[b.Source] = true
	}
	for _, de := range devEntries {
		if !de.IsDir() {
			continue
		}
		for _, f := range journalFiles(filepath.Join(workspaceDir, de.Name())) {
			rel := relPosix(root, f)
			if keep[rel] {
				retained = append(retained, rel)
				continue
			}
			if err := os.Remove(f); err != nil {
				return removed, retained, fmt.Errorf("移除源 journal 失败 %s: %w", f, err)
			}
			removed = append(removed, rel)
		}
	}
	return removed, retained, nil
}
