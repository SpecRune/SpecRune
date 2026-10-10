package trellis

// 会话记忆读侧：把逐会话记录（`.specrune/sessions/<id>.md`）按时间投影成结构化
// 视图。读路径已收敛为**单代**（req:sessions-memory#read-side-single-generation）：旧 journal 不再参与运行期读取，
// 其解析只留在一次性转换器 legacyjournal.go 内。
//
// 写侧在 session.go（`session record`），读侧独立成文件：那里已 1150 行且职责是「写」，
// 把解析混进去会让两侧互相牵扯。这层只做一件事——把记录还原成结构化视图，供
// 上下文注入（sessionctx.go）与 `specrune session log` 共用。

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"specrune/internal/jscompat"
)

const (
	// TimelineDefaultLimit 是「最近多少条会话」的缺省值，注入与 `session log`
	// 共用同一个出处。定 3 是权衡结果：够回答「上次做到哪」，又不至于让每轮
	// 上下文多出一屏。超出预算时减条数而非加字段——字段有信息量，条数边际
	// 收益递减。
	//
	// 导出而非留在本包，是因为消费方在 internal/cli：把「3」各写一遍，
	// 改一处忘一处就会让注入与 CLI 的缺省行为分叉。
	TimelineDefaultLimit = 3

	// digestTitleRunes / digestTaskRunes 是标题与任务名的 rune 上限。
	//
	// 按 rune 不按字节：字节切片会把中文切成乱码。一个 UTF-8 汉字 3 字节，
	// 按 60 字节截断会在第 20 个字中间断开。
	digestTitleRunes = 28
	digestTaskRunes  = 24
	digestNextRunes  = 40
)

// TimelineEntry 是一条会话日志条目的结构化视图。
type TimelineEntry struct {
	Num      int      `json:"num"`
	Title    string   `json:"title"`
	Date     string   `json:"date,omitempty"`
	Task     string   `json:"task,omitempty"`
	Branch   string   `json:"branch,omitempty"`
	Status   string   `json:"status,omitempty"`
	Commits  []string `json:"commits,omitempty"`
	NextStep string   `json:"nextStep,omitempty"`
}

// 字段抽取用的行首锚。**刻意不复用** `sessionHeadingRe`：`(?m)` 下的 `$` 在 Go 里
// 只匹配 `\n` 前，CRLF 文件的 `\r` 会留在末尾，把 commit oid 粘上回车。
//
// 仅 `timelineCommitRe` / `timelineStatusRe` / `timelineBulletRe` 留在读侧：
// 记录（sessionrecord.go）与 legacy journal 条目正文的段落名同构，`timelineSections`
// 两代共用。头部字段锚（Date/Task/Branch/Package）与条目切分只服务一次性转换器
// （见 legacyjournal.go）。
var (
	timelineCommitRe    = regexp.MustCompile("^\\|[ \t]*`([0-9a-fA-F]{7,40})`[ \t]*\\|")
	timelineStatusRe    = regexp.MustCompile(`^\[[A-Z!?]+\][ \t]*\*{0,2}([^*]+?)\*{0,2}[ \t]*$`)
	timelineBulletRe    = regexp.MustCompile(`^-[ \t]+(.*)$`)
	timelineSectionEnds = map[string]bool{
		"Summary": true, "Git Commits": true, "Status": true,
		"Main Changes": true, "Testing": true, "Next Steps": true,
	}
)

// RecentTimeline 返回最近 limit 条会话，按投影序号**降序**（新的在前）。
//
// 投影 `#N` 是全局位置，不读全量就算不出新条目的序号。这是换存储层的既定代价
// （req:sessions-memory#read-side-single-generation），换来的是并行会话/worktree 合并无冲突。limit <= 0 时返回全部（降序）。
func RecentTimeline(repoRoot string, limit int) []TimelineEntry {
	items := collectTimeline(repoRoot)
	out := make([]TimelineEntry, 0, len(items))
	for i := len(items) - 1; i >= 0; i-- {
		out = append(out, items[i].entry)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// AllTimelineEntries 返回全部会话条目，按投影序号**升序**（`--grep` 用）。
func AllTimelineEntries(repoRoot string) []TimelineEntry {
	items := collectTimeline(repoRoot)
	out := make([]TimelineEntry, 0, len(items))
	for _, it := range items {
		out = append(out, it.entry)
	}
	return out
}

// TimelineEntryBody 返回投影序号为 num 的条目正文。
//
// 记录返回文件全文（frontmatter + 正文）。找不到时返回 ok=false——「查无此条」
// 是查询结果，不是错误，由调用方决定退出码。
func TimelineEntryBody(repoRoot string, num int) (string, bool) {
	for _, it := range collectTimeline(repoRoot) {
		if it.entry.Num == num {
			return it.body, true
		}
	}
	return "", false
}

// timelineItem 是排序前的中间条目：一条逐会话记录。
type timelineItem struct {
	entry TimelineEntry
	body  string

	// 排序键。when/hasWhen 来自记录 `created`；缺失时视为最旧排在前。
	when    time.Time
	hasWhen bool
	// tie 是记录 ID，用于同刻打破并「按记录定位投影序号」。
	tie string
}

// collectTimeline 聚合逐会话记录，按时间稳定排序，投影 `#N`（旧→新，从 1 起）。
//
// 读侧已收敛为**单代**（req:sessions-memory#read-side-single-generation）：旧 journal 不再参与运行期读取，其解析
// 只留在一次性转换器 legacyjournal.go 内。迁移后 journal 语料已逐条变为记录。
func collectTimeline(repoRoot string) []timelineItem {
	var items []timelineItem

	// 记录目录全局（与开发者身份无关）。
	for _, path := range sessionRecordFiles(repoRoot) {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		rec, ok := parseSessionRecord(string(raw))
		if !ok {
			continue
		}
		it := timelineItem{
			entry: TimelineEntry{
				Title:    rec.Title,
				Date:     sessionRecordDate(rec.Created),
				Task:     rec.Task,
				Branch:   rec.Branch,
				Status:   rec.Status,
				Commits:  commitOIDs(rec.Commits),
				NextStep: rec.NextStep,
			},
			body: string(raw),
			tie:  rec.ID,
		}
		if t, ok := parseSessionRecordTime(rec.Created); ok {
			it.when, it.hasWhen = t, true
		}
		items = append(items, it)
	}

	sort.SliceStable(items, func(i, j int) bool { return timelineItemLess(items[i], items[j]) })
	for i := range items {
		items[i].entry.Num = i + 1
	}
	return items
}

// timelineItemLess 是单代排序的比较器。
//
// 都有时间键才比时间；只有一边有（畸形记录）时，无 created 者视为更旧排在前。
// 时间相同用记录 ID 兜底——ID 全局唯一，保证确定性。
func timelineItemLess(a, b timelineItem) bool {
	switch {
	case a.hasWhen && b.hasWhen:
		if !a.when.Equal(b.when) {
			return a.when.Before(b.when)
		}
	case a.hasWhen != b.hasWhen:
		return !a.hasWhen
	}
	return a.tie < b.tie
}

// sessionRecordNum 返回某条记录在合并投影里的显示序号；不存在时返回 0。
func sessionRecordNum(repoRoot, recordID string) int {
	if recordID == "" {
		return 0
	}
	for _, it := range collectTimeline(repoRoot) {
		if it.tie == recordID {
			return it.entry.Num
		}
	}
	return 0
}

// timelineSections 抽取正文章节的字段（Git Commits / Status / Next Steps）。
//
// 记录（sessionrecord.go）与 legacy journal 条目共用：两代正文的段落名同构，
// 各写一份解析必然分叉。
func timelineSections(lines []string) (commits []string, status, nextStep string) {
	section := ""
	for _, line := range lines {
		if h, ok := strings.CutPrefix(line, "### "); ok {
			name := strings.TrimSpace(h)
			if timelineSectionEnds[name] {
				section = name
			} else {
				section = ""
			}
			continue
		}
		switch section {
		case "Git Commits":
			if m := timelineCommitRe.FindStringSubmatch(line); m != nil {
				commits = append(commits, m[1])
			}
		case "Status":
			if status == "" {
				if m := timelineStatusRe.FindStringSubmatch(line); m != nil {
					status = strings.TrimSpace(m[1])
				}
			}
		case "Next Steps":
			if nextStep == "" {
				if m := timelineBulletRe.FindStringSubmatch(line); m != nil {
					nextStep = strings.TrimSpace(m[1])
				}
			}
		}
	}
	return commits, status, nextStep
}

// RenderTimelineLines 把条目渲染成摘要行——注入与 `session log` 的**同一份**实现。
//
// 两处各写一套是同规则的两份副本，必然分叉：注入里改了措辞而 CLI 没改，同一个仓库
// 的两处「最近会话」会长得不一样。
//
// 约定：入参按编号降序（RecentTimeline 的顺序），**只有最新一条带 `next:`**。
// 更早的 Next Steps 是历史事实而不是待办，显示它只会诱导模型执行一个已过期的
// 动作；dogfood 实测这一项在 3 条摘要里占掉约 90 字节。
func RenderTimelineLines(entries []TimelineEntry) []string {
	out := make([]string, 0, len(entries))
	for i, e := range entries {
		out = append(out, renderTimelineLine(e, i == 0))
	}
	return out
}

func renderTimelineLine(e TimelineEntry, withNext bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "#%d", e.Num)
	if e.Date != "" {
		b.WriteString(" " + e.Date)
	}
	title := truncateRunes(e.Title, digestTitleRunes)
	if title != "" {
		b.WriteString(" · " + title)
	}
	// 当前写入侧把 `**Task**` 写成标题的副本（session.go:1092 的
	// `"**Task**: " + title`），所以多数条目里这两个字段同文，打两遍是纯浪费——
	// dogfood 实测这一项占掉整个摘要段的 1/3，而本仓标题全是中文，一个字 3 字节。
	//
	// 但**历史条目未必同文**：实测 Session 34 的标题是「删除 console API（fork 改
	// Rust 直…」，而它的 Task 是「删除 console API（52mzd fork 改 Rust 直读磁盘…」。
	// 所以判据是「不相等才输出」而不是直接删掉这一栏——它对那类条目仍带信息。
	//
	// 判据取**原文**相等，不取截断后相等：标题与任务的 rune 上限不同，截断后的两个
	// 串长度必然不同，拿它们比较会让去重永远失效（实测过一次，字节数从 775 降不下来）。
	if e.Task != "" && e.Task != e.Title {
		b.WriteString(" · task=" + truncateRunes(e.Task, digestTaskRunes))
	}
	if e.Status != "" {
		b.WriteString(" · " + e.Status)
	}
	// 取**最后一行** commit 当作「最近的那个」。这是实测约定，不是排序保证：
	// 写侧 buildCommitEvidence 原样保留 `--commit` 的传参顺序，不按时间排；
	// 本仓 36 条历史条目实测都是**由旧到新**排的（拿 journal-1.md:904-909 与
	// `git log` 对拍确认：表里 7f7aa16→6510812 正是 git 最新优先的逆序），
	// 所以末行 = 最新。
	//
	// 之所以写明而不是默认它成立：`finish-work.md` 让 agent 照 `git log --oneline`
	// 取 hash，而那个命令输出是**最新优先**。哪天有人照着抄成最新优先，
	// 这里会安静地变成「取最旧的那个」——没有任何报错，摘要里只是少了一条更新的
	// 指针。读侧要真正按时间取，得查 git，那是另一件事（读侧刻意不碰 git）。
	if n := len(e.Commits); n > 0 {
		b.WriteString(" · " + shortCommit(e.Commits[n-1]))
	}
	if withNext {
		if n := truncateRunes(e.NextStep, digestNextRunes); n != "" {
			b.WriteString(" · next: " + n)
		}
	}
	return b.String()
}

// RenderTimelineCompactLines 把条目渲染成**紧凑时间线行**——`session log --timeline`
// 的升序（旧→新）视图，供 grep/tail 消费。
//
// 与 renderTimelineLine 分开写是有意的，不是重复：那一份是给人读的摘要（带
// task= / commit / next: 等可选栏），这一份是给管道消费的机器视图（一记录一行）。
// 合并两者会让「摘要改一句措辞」连带改掉管道契约——而管道契约的稳定性正是这一
// 视图存在的理由（req:sessions-memory#timeline-view-contract）。
//
// 行格式 `<日期> <#编号> <状态> <标题>`，空字段省略。**不截断**标题：时间线的消费方
// 是 grep，截断会切掉要找的词；「紧凑」来自去掉可选栏，不是来自截断。
func RenderTimelineCompactLines(entries []TimelineEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, renderTimelineCompactLine(e))
	}
	return out
}

func renderTimelineCompactLine(e TimelineEntry) string {
	parts := make([]string, 0, 4)
	if e.Date != "" {
		parts = append(parts, e.Date)
	}
	parts = append(parts, fmt.Sprintf("#%d", e.Num))
	if e.Status != "" {
		parts = append(parts, e.Status)
	}
	if e.Title != "" {
		parts = append(parts, e.Title)
	}
	return strings.Join(parts, " ")
}

// FilterTimeline 返回命中关键词的条目，供时间线视图过滤。
//
// 关键词为空时**原样返回**（时间线无 --grep 就是全部）；这与 RenderTimelineSearch
// 的「空关键词零结果」不同，因为这里的语义是「无过滤」而非「检索」。
//
// 判定复用 timelineEntryHits（与 RenderTimelineSearch 同一处）：同一关键词在
// `--grep` 与 `--timeline --grep` 下必须命中同一批会话。时间线只是换一种渲染，
// 不是换一套检索规则——否则用户得先知道内部实现才能预测加不加 --timeline 的差别。
func FilterTimeline(entries []TimelineEntry, keyword string) []TimelineEntry {
	kw := jscompat.LowerCase(strings.TrimSpace(keyword))
	if kw == "" {
		return entries
	}
	var out []TimelineEntry
	for _, e := range entries {
		if timelineEntryHits(e, kw) {
			out = append(out, e)
		}
	}
	return out
}

// shortCommit 取 7 位短 hash（非 hex 原文原样返回）。
func shortCommit(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

// truncateRunes 按 rune 截断，超长补省略号。
//
// 按 rune 不按字节：字节切片会把 UTF-8 汉字切成乱码，而 journal 里的标题与任务名
// 全是中文——这是本仓最典型的「按字节处理文本」事故面。
func truncateRunes(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return strings.TrimRight(string(r[:limit]), " ") + "…"
}

// RenderTimelineSearch 在条目里找关键词，命中的条目输出带上下文的行。
//
// 命中判定是「条目的**渲染行**含关键词」而非「整份文件含关键词」：journal 里的
// Summary 正文动辄一整面墙，按整份文件匹配会把几乎所有条目都判成命中。
func RenderTimelineSearch(entries []TimelineEntry, keyword string) []string {
	// 大小写折叠走 jscompat.LowerCase 而非 strings.ToLower：本仓的 `mem` 检索已经
	// 用完整映射（mem/casefold.go 的 Lower），两条检索路径对同一个关键词必须给
	// 同一个答案。用简单映射会让 U+0130（İ）这类字符在 `session log --grep` 命中、
	// 在 `mem search` 不命中——正是 quality-guidelines「jscompat 铁律」说的那种
	// 「一边匹配、一边不匹配」。
	kw := jscompat.LowerCase(strings.TrimSpace(keyword))
	if kw == "" {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !timelineEntryHits(e, kw) {
			continue
		}
		// 检索命中通常只有一两条，且是用户点名找的条目——此时 next: 是他要的
		// 上下文的一部分，不适用「只有最新一条才带」的取向规则。
		out = append(out, renderTimelineLine(e, true))
		if e.NextStep != "" {
			out = append(out, "    next: "+truncateRunes(e.NextStep, digestNextRunes))
		}
		if len(e.Commits) > 0 {
			out = append(out, "    commits: "+strings.Join(e.Commits, ", "))
		}
	}
	return out
}

// timelineEntryHits 判断条目是否命中**已折叠**的关键词。判据是「条目的富摘要行
// 含关键词」，而非「整份记录文件含关键词」——记录正文动辄一整面墙，按文件匹配会把
// 几乎所有条目判成命中。
//
// 单列成函数是给 FilterTimeline 复用：`--grep` 与 `--timeline --grep` 必须命中同一批
// 会话，判定分叉则同一关键词在两个视图下答案不同。
func timelineEntryHits(e TimelineEntry, foldedKeyword string) bool {
	return strings.Contains(jscompat.LowerCase(renderTimelineLine(e, true)), foldedKeyword)
}
