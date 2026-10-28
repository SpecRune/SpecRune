package cli

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"specrune/internal/jscompat"
	"specrune/internal/mem"
	"specrune/internal/ui"
)

// mem.go 是 `specrune mem` 的实现。
//
// 跨会话记忆召回。这里只有 CLI 该管的事：参数解析、终端渲染、告警呈现、退出码。
// 检索与窗口提取的全部逻辑在 internal/mem。
//
// 这个命令读的是**别的应用**写在磁盘上的会话日志，没有任何属于本项目的状态要共享，
// 所以不走 IPC——绕一趟的代价是把整份对话序列化两遍。
//
// 五个子命令：
//
//	list      列出会话（不带子命令时的默认）
//	search    按关键词检索会话内容
//	context   下钻：命中密度最高的若干轮 + 上下文
//	extract   导出清洗后的完整对话
//	projects  列出有活动的项目目录（检索工作流的第一步）

// memSubcommands 是子命令全集，用于错误提示与帮助文本。
var memSubcommands = []string{"list", "search", "context", "extract", "projects"}

// memPlatformChoices 是 --platform 的全部合法取值，顺序与 mem.SourceKinds 一致。
func memPlatformChoices() []string {
	out := make([]string, 0, len(mem.SourceKinds)+1)
	for _, kind := range mem.SourceKinds {
		out = append(out, string(kind))
	}
	return append(out, "all")
}

func (a *App) cmdMem(args []string) error {
	// 与上游一致：没有子命令时按 list 处理，而不是打印帮助。`specrune mem`
	// 是最高频的用法，让它输出「用法」等于每次都要多敲一个词。
	cmd := "list"
	rest := args
	if len(args) > 0 {
		cmd = args[0]
		rest = args[1:]
	}

	switch cmd {
	case "help", "-h", "--help":
		a.memPrintHelp()
		return nil
	}

	// 显式声明布尔选项：否则 `--include-children` 会把后面第一个位置参数
	// 当成自己的取值，`search kw --include-children` 看起来能用、
	// `search --include-children kw` 就会把 kw 吃掉。
	flags := parseArgs(rest, "json", "global", "include-children", "full", "help", "h")
	if flags.boolFlag("help", "h") {
		a.memPrintHelp()
		return nil
	}

	switch cmd {
	case "list":
		return a.memList(flags)
	case "search":
		return a.memSearch(flags)
	case "context":
		return a.memContext(flags)
	case "extract":
		return a.memExtract(flags)
	case "projects":
		return a.memProjects(flags)
	}
	return usagef("未知的 mem 子命令: %s（可用 %s），或 specrune mem help",
		cmd, strings.Join(memSubcommands, " / "))
}

// memBuildFilter 把 CLI 参数翻译成 Filter。校验失败一律返回 UsageError
// （退出码 2）——core 永远看不到未经校验的原始参数。
func (a *App) memBuildFilter(flags *argSet) (mem.Filter, error) {
	platform := flags.flag("platform")
	if platform == "" {
		platform = "all"
	}
	if platform != "all" && !mem.IsSourceKind(platform) {
		return mem.Filter{}, usagef("未知的 --platform: %s（可用 %s）",
			platform, strings.Join(memPlatformChoices(), "|"))
	}

	var since, until *time.Time
	if raw := flags.flag("since"); raw != "" {
		t, ok := mem.ParseDate(raw)
		if !ok {
			return mem.Filter{}, usagef("无法解析 --since: %s", raw)
		}
		since = &t
	}
	if raw := flags.flag("until"); raw != "" {
		// 与上游一致：--until 只接受日期，补上当天最后一刻再解析。这让
		// `--until 2026-04-30` 包含 4 月 30 日全天——「到 30 号为止」在日常
		// 语言里就是这个意思。
		t, ok := mem.ParseDate(raw + "T23:59:59.999Z")
		if !ok {
			return mem.Filter{}, usagef("无法解析 --until: %s", raw)
		}
		until = &t
	}

	cwd := ""
	if !flags.boolFlag("global") {
		raw := flags.flag("cwd")
		switch raw {
		case "all":
			// `--cwd all` 是跨项目保留字，等价 `--global`（与 `--platform all`
			// 对称）：cwd 留空收敛到同一状态。不这么做，filepath.Abs 会把它
			// 当相对路径拼成 `<cwd>/all`，静默限定到一个不存在的子目录。
			raw = ""
		case "":
			raw = a.Cwd
		}
		if raw != "" {
			abs, err := filepath.Abs(raw)
			if err != nil {
				abs = raw
			}
			cwd = abs
		}
	}

	limit, err := parseCountFlag(flags, "limit", 50, "--limit")
	if err != nil {
		return mem.Filter{}, err
	}

	return mem.Filter{Platform: platform, Since: since, Until: until, Cwd: cwd, Limit: &limit}, nil
}

// parseCountFlag 解析一个「数字可选参数」。
//
// 单独写一个而不是直接用 strconv：需要和 JS 的 `Number()` 对齐三件事——
// 空串算 0（`Number("") === 0`）、非有限值拒绝、小数向零取整（JS 的
// `slice` 与 `Math.min` 都会做 ToIntegerOrInfinity）。
func parseCountFlag(flags *argSet, name string, fallback int, display string) (int, error) {
	raw, present := flags.flags[name]
	if !present {
		if flags.bools[name] {
			// `--limit` 后面跟了另一个选项（或到了末尾）。留下这个选项名、
			// 却不给取值，是调用方的错，不该静默换成默认值。
			return 0, usagef("%s 需要一个数字", display)
		}
		return fallback, nil
	}
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, usagef("无法解析 %s: %s", display, raw)
	}
	return int(v), nil
}

// memShortDate 等价于 `iso.slice(0, 16).replace("T", " ")`。
//
// 缺时间戳时返回 9 个空格，让列对齐而不是让那一行塌下来。
func memShortDate(iso string) string {
	if iso == "" {
		return "         "
	}
	s := iso
	if len(s) > 16 {
		s = s[:16]
	}
	return strings.Replace(s, "T", " ", 1)
}

// memShortPath 把主目录缩写成 `~`。
func memShortPath(p string) string {
	if p == "" {
		return "(no cwd)"
	}
	return strings.Replace(p, mem.HomeDir(), "~", 1)
}

// memWarnSink 收集核心层报出来的降级提示，稍后统一打到 stderr。
//
// 不直接边收边打：命令前半段（枚举各平台）产生的告警会插在结果标题之前，
// 把 `scope: ...` 那行挤下去，读起来像是另一条命令的输出。
type memWarnSink struct{ items []mem.Warning }

func (s *memWarnSink) collect(w mem.Warning) { s.items = append(s.items, w) }

// printWarnings 把提示写到 stderr（与结果流分开，便于 `--json` 管道干净）。
func (s *memWarnSink) print(a *App) {
	for _, w := range s.items {
		fmt.Fprintln(a.Stderr, "warning: "+w.Message)
	}
}

// memScopeLine 拼出结果标题的公共部分。
func memScopeLine(f mem.Filter) string {
	scope := "global"
	if f.Cwd != "" {
		scope = "project=" + memShortPath(f.Cwd)
	}
	out := "scope: " + scope + "  platform=" + f.Platform
	if f.Since != nil {
		out += "  since=" + mem.ISODatePrefix(*f.Since)
	}
	if f.Until != nil {
		out += "  until=" + mem.ISODatePrefix(*f.Until)
	}
	return out
}

// memSessionID 把会话 id 对齐到 12 列（超长则截断）。
func memSessionID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id + strings.Repeat(" ", 12-len(id))
}

// memPadLeft 左侧补空格（`String.padStart`）。
func memPadLeft(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return strings.Repeat(" ", n-len(s)) + s
}

// memSessionLine 渲染一行会话。
func memSessionLine(s mem.Session, extra string) string {
	line := fmt.Sprintf("[%s] %s  %s  %s",
		ui.PadRight(string(s.Platform), 8), memShortDate(mem.Recency(s)), memSessionID(s.ID), memShortPath(s.Cwd))
	if s.Title != "" {
		line += "  — " + s.Title
	}
	line += extra
	return line
}

func (a *App) memList(flags *argSet) error {
	f, err := a.memBuildFilter(flags)
	if err != nil {
		return err
	}
	var sink memWarnSink
	rows := mem.ListMemSessions(f, sink.collect)
	sink.print(a)

	if flags.boolFlag("json") {
		return a.printJSON(rows)
	}

	fmt.Fprintln(a.Stdout, memScopeLine(f))
	if len(rows) == 0 {
		fmt.Fprintln(a.Stdout, "(no sessions)")
	}
	for _, s := range rows {
		fmt.Fprintln(a.Stdout, memSessionLine(s, memChildTag(s, "  ↳ child of ")))
	}
	fmt.Fprintf(a.Stdout, "\n%d session(s)\n", len(rows))
	return nil
}

// memChildTag 渲染子会话标记。
func memChildTag(s mem.Session, prefix string) string {
	if s.ParentID == "" {
		return ""
	}
	parent := s.ParentID
	if len(parent) > 12 {
		parent = parent[:12]
	}
	return prefix + parent
}

// memSearchMatchWire 是检索结果的 JSON 形状。
//
// 展开成扁平字段而不是直接输出 Match：`total_turns` 这类名字与 `hit` 的
// 嵌套结构是上游对外承诺的协议，AI 消费方按这些键取值。
type memSearchMatchWire struct {
	Session           mem.Session   `json:"session"`
	Score             float64       `json:"score"`
	HitCount          int           `json:"hit_count"`
	UserCount         int           `json:"user_count"`
	AsstCount         int           `json:"asst_count"`
	TotalTurns        int           `json:"total_turns"`
	DescendantsMerged int           `json:"descendants_merged"`
	Excerpts          []mem.Excerpt `json:"excerpts"`
}

func (a *App) memSearch(flags *argSet) error {
	kw := flags.arg(0)
	if kw == "" {
		return usagef("用法: search <关键词>")
	}
	f, err := a.memBuildFilter(flags)
	if err != nil {
		return err
	}
	includeChildren := flags.boolFlag("include-children")

	result := mem.SearchMemSessions(kw, f, includeChildren)
	for _, w := range result.Warnings {
		fmt.Fprintln(a.Stderr, "warning: "+w.Message)
	}

	if flags.boolFlag("json") {
		wire := make([]memSearchMatchWire, 0, len(result.Matches))
		for _, m := range result.Matches {
			merged := 0
			if includeChildren {
				merged = m.DescendantsMerged
			}
			excerpts := m.Hit.Excerpts
			if excerpts == nil {
				excerpts = []mem.Excerpt{}
			}
			wire = append(wire, memSearchMatchWire{
				Session: m.Session, Score: roundTo(m.Score, 4),
				HitCount: m.Hit.Count, UserCount: m.Hit.UserCount, AsstCount: m.Hit.AsstCount,
				TotalTurns: m.Hit.TotalTurns, DescendantsMerged: merged, Excerpts: excerpts,
			})
		}
		return a.printJSON(wire)
	}

	full := flags.boolFlag("full")
	root := a.repoRoot(flags)
	summary := fmt.Sprintf("搜索 %q：命中 %d 个会话（brief 模式，--full 看全部）", kw, len(result.Matches))
	return a.boundedTextOutput(root, "mem search", summary, full, func() error {
		line := memScopeLine(f) + fmt.Sprintf("  keyword=%q", kw)
		if includeChildren {
			line += "  include-children=on"
		}
		if !full {
			line += "  brief"
		}
		fmt.Fprintln(a.Stdout, line)
		if len(result.Matches) == 0 {
			fmt.Fprintln(a.Stdout, "(no matches)")
			return nil
		}
		if !full {
			for _, m := range briefMatches(result.Matches, memBriefMatchLimit) {
				renderMemMatch(a, m, includeChildren, true)
			}
			footer := fmt.Sprintf("\n%d session(s)", min(len(result.Matches), memBriefMatchLimit))
			if result.TotalMatches > len(result.Matches) {
				footer += fmt.Sprintf(" (of %d)", result.TotalMatches)
			}
			if len(result.Matches) > memBriefMatchLimit {
				footer += fmt.Sprintf("；只显示前 %d 条，--full 看全部", memBriefMatchLimit)
			}
			fmt.Fprintln(a.Stdout, footer)
			return nil
		}
		for _, m := range result.Matches {
			renderMemMatch(a, m, includeChildren, false)
		}
		footer := fmt.Sprintf("\n%d session(s)", len(result.Matches))
		if result.TotalMatches > len(result.Matches) {
			footer += fmt.Sprintf(" (of %d)", result.TotalMatches)
		}
		fmt.Fprintln(a.Stdout, footer)
		return nil
	})
}

// memBriefMatchLimit 是 brief 模式展示的会话条数上限（PRD R1）。
const memBriefMatchLimit = 3

// memBriefExcerptChars 是 brief 模式每会话摘录的字符上限（按 rune 计，中文不腰斩）。
const memBriefExcerptChars = 200

// briefMatches 取 brief 模式要展示的前 n 条；排序与过滤语义不变，只限制显示条数。
func briefMatches(matches []mem.Match, n int) []mem.Match {
	if len(matches) <= n {
		return matches
	}
	return matches[:n]
}

// renderMemMatch 渲染一条命中。brief 只保留一条摘录并截到 memBriefExcerptChars；
// full 逐字沿用旧形态（全部摘录、原文）。
func renderMemMatch(a *App, m mem.Match, includeChildren, brief bool) {
	tag := ""
	if includeChildren && m.DescendantsMerged > 0 {
		tag = fmt.Sprintf("  +%d child", m.DescendantsMerged)
	}
	s := m.Session
	fmt.Fprintf(a.Stdout, "\n[%s] %s  %s  %s  score=%s  hits=%d (u=%d,a=%d)  turns=%d%s",
		ui.PadRight(string(s.Platform), 8), memShortDate(mem.Recency(s)), memSessionID(s.ID), memShortPath(s.Cwd),
		strconv.FormatFloat(m.Score, 'f', 3, 64), m.Hit.Count, m.Hit.UserCount, m.Hit.AsstCount,
		m.Hit.TotalTurns, tag)
	if s.Title != "" {
		fmt.Fprint(a.Stdout, "  — "+s.Title)
	}
	fmt.Fprintln(a.Stdout)
	excerpts := m.Hit.Excerpts
	if brief && len(excerpts) > 1 {
		excerpts = excerpts[:1]
	}
	for _, ex := range excerpts {
		snippet := ex.Snippet
		if brief {
			snippet = clipRunes(snippet, memBriefExcerptChars)
		}
		fmt.Fprintf(a.Stdout, "    [%s] %s\n", ex.Role, snippet)
	}
}

// clipRunes 按 rune 截断并标记省略号（按字节截断会把多字节字符切坏）。
// 返回串的总长度不超过 n（省略号占一个 rune），与「200 字摘录」的上限一致。
func clipRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(runes[:n-1]) + "…"
}

// roundTo 复刻 `Number(x.toFixed(n))`。
func roundTo(v float64, digits int) float64 {
	scale := math.Pow(10, float64(digits))
	return math.Round(v*scale) / scale
}

func (a *App) memProjects(flags *argSet) error {
	// 项目聚合恒定全局扫描：这个子命令回答的问题就是「有哪些项目」，
	// 用当前目录限定它会让答案永远只有一个。
	f, err := a.memBuildFilter(flags)
	if err != nil {
		return err
	}
	f.Cwd = ""

	var sink memWarnSink
	rows := mem.ListMemProjects(f, sink.collect)
	sink.print(a)

	limit, err := parseCountFlag(flags, "limit", 30, "--limit")
	if err != nil {
		return err
	}
	top := rows
	if limit >= 0 && limit < len(top) {
		top = top[:limit]
	} else if limit < 0 {
		top = nil
	}

	if flags.boolFlag("json") {
		return a.printJSON(top)
	}

	header := "active projects"
	if f.Since != nil {
		header += "  since=" + mem.ISODatePrefix(*f.Since)
	}
	if f.Until != nil {
		header += "  until=" + mem.ISODatePrefix(*f.Until)
	}
	fmt.Fprintln(a.Stdout, header)
	if len(top) == 0 {
		fmt.Fprintln(a.Stdout, "(none)")
		return nil
	}
	for _, r := range top {
		// 只列计数非零的平台：把七个平台全印出来（哪怕六个是 0）会让真正
		// 有活动的那个被淹掉。
		var parts []string
		for _, kind := range mem.SourceKinds {
			if n := r.ByPlatform[kind]; n > 0 {
				parts = append(parts, fmt.Sprintf("%s:%d", kind, n))
			}
		}
		fmt.Fprintf(a.Stdout, "%s  sessions=%s (%s)  %s\n",
			memShortDate(r.LastActive), memPadLeft(strconv.Itoa(r.Sessions), 3),
			strings.Join(parts, " "), memShortPath(r.Cwd))
	}
	footer := fmt.Sprintf("\n%d project(s)", len(top))
	if len(rows) > len(top) {
		footer += fmt.Sprintf(" (of %d)", len(rows))
	}
	fmt.Fprintln(a.Stdout, footer)
	return nil
}

// memContextWire 是下钻结果的 JSON 形状。
type memContextWire struct {
	Session        mem.Session          `json:"session"`
	Query          string               `json:"query,omitempty"`
	TotalTurns     int                  `json:"total_turns"`
	TotalHitTurns  int                  `json:"total_hit_turns"`
	MergedChildren int                  `json:"merged_children"`
	Turns          []memContextWireTurn `json:"turns"`
}

type memContextWireTurn struct {
	Idx   int      `json:"idx"`
	Role  mem.Role `json:"role"`
	Text  string   `json:"text"`
	IsHit bool     `json:"is_hit"`
}

func (a *App) memContext(flags *argSet) error {
	id := flags.arg(0)
	if id == "" {
		return usagef("用法: context <会话 id> [--grep KW] [--turns N] [--around M]")
	}
	f, err := a.memBuildFilter(flags)
	if err != nil {
		return err
	}

	var grep string
	if raw, present := flags.raw("grep"); present {
		grep = raw
		// `--grep "   "` 与 `--grep ""`：切不出任何 token 的 grep 会让窗口
		// 变成空的，那看起来像「这个会话没有命中」而不是「你的参数有问题」。
		// 「没写 --grep」是合法的，所以判断的是「出现过且切不出 token」。
		if len(splitWords(grep)) == 0 {
			return usagef("--grep 需要非空取值")
		}
	}
	nTurns, err := parseCountFlag(flags, "turns", 3, "--turns")
	if err != nil {
		return err
	}
	around, err := parseCountFlag(flags, "around", 1, "--around")
	if err != nil {
		return err
	}
	maxChars, err := parseCountFlag(flags, "max-chars", 6000, "--max-chars")
	if err != nil {
		return err
	}

	result, err := mem.ReadMemContext(mem.ContextOptions{
		SessionID:       id,
		Filter:          f,
		Grep:            grep,
		Turns:           &nTurns,
		Around:          &around,
		MaxChars:        &maxChars,
		IncludeChildren: flags.boolFlag("include-children"),
	})
	if err != nil {
		if nf, ok := err.(*mem.NotFoundError); ok {
			for _, w := range nf.Warnings {
				fmt.Fprintln(a.Stderr, "warning: "+w.Message)
			}
			return usagef("会话不存在: %s", id)
		}
		return err
	}
	for _, w := range result.Warnings {
		fmt.Fprintln(a.Stderr, "warning: "+w.Message)
	}

	if flags.boolFlag("json") {
		wire := memContextWire{
			Session:        result.Session,
			Query:          result.Query,
			TotalTurns:     result.TotalTurns,
			TotalHitTurns:  result.TotalHitTurns,
			MergedChildren: result.MergedChildren,
			Turns:          make([]memContextWireTurn, 0, len(result.Turns)),
		}
		for _, t := range result.Turns {
			wire.Turns = append(wire.Turns, memContextWireTurn{Idx: t.Idx, Role: t.Role, Text: t.Text, IsHit: t.IsHit})
		}
		return a.printJSON(wire)
	}

	s := result.Session
	fmt.Fprintf(a.Stdout, "# context: [%s] %s\n", s.Platform, s.ID)
	if s.Title != "" {
		fmt.Fprintf(a.Stdout, "# title: %s\n", s.Title)
	}
	if s.Cwd != "" {
		fmt.Fprintf(a.Stdout, "# cwd:   %s\n", memShortPath(s.Cwd))
	}
	// shown 是标题里报的「打算显示几轮」，与下面实际输出多少轮无关——预算
	// 会在中途截断。把它算成实际条数会让标题在结果确定之前就没法打印。
	shown := nTurns
	if grep != "" {
		if result.TotalHitTurns < shown {
			shown = result.TotalHitTurns
		}
		fmt.Fprintf(a.Stdout, "# query: %q  hit_turns=%d  showing top %d\n", grep, result.TotalHitTurns, shown)
	} else {
		if result.TotalTurns < shown {
			shown = result.TotalTurns
		}
		fmt.Fprintf(a.Stdout, "# no grep — showing first %d turns of %d\n", shown, result.TotalTurns)
	}
	if result.MergedChildren > 0 {
		fmt.Fprintf(a.Stdout, "# merged_children: %d\n", result.MergedChildren)
	}
	fmt.Fprintf(a.Stdout, "# turns shown: %d  budget_used: %d/%d chars\n", len(result.Turns), result.BudgetUsed, result.MaxChars)
	fmt.Fprintln(a.Stdout)

	for _, t := range result.Turns {
		marker := ""
		if t.IsHit {
			marker = "  ← hit"
		}
		fmt.Fprintf(a.Stdout, "## turn %d (%s)%s\n\n", t.Idx, t.Role, marker)
		fmt.Fprintln(a.Stdout, t.Text)
		// 等价于 `console.log("\n---\n")`：空行、分隔线、空行。用 Fprint
		// 而不是 Fprintln，是为了让「输出里到底有几个换行」一眼可数。
		fmt.Fprint(a.Stdout, "\n---\n\n")
	}
	return nil
}

// splitWords 按 JS 的 `\s+` 切分并丢弃空串，用于「grep 是不是全空白」判断。
func splitWords(s string) []string {
	return strings.FieldsFunc(s, jscompat.IsSpace)
}

// memExtractWire 是导出的 JSON 形状。
type memExtractWire struct {
	Session    mem.Session  `json:"session"`
	Phase      mem.Phase    `json:"phase"`
	Windows    []mem.Window `json:"windows"`
	TotalTurns int          `json:"total_turns"`
	Groups     []mem.Group  `json:"groups"`
	Turns      []mem.Turn   `json:"turns"`
}

func (a *App) memExtract(flags *argSet) error {
	id := flags.arg(0)
	if id == "" {
		return usagef("用法: extract <会话 id>")
	}
	f, err := a.memBuildFilter(flags)
	if err != nil {
		return err
	}

	phase, err := parsePhaseFlag(flags.flag("phase"))
	if err != nil {
		return err
	}

	result, err := mem.ExtractMemDialogue(mem.ExtractOptions{
		SessionID: id, Filter: f, Phase: phase, Grep: flags.flag("grep"),
	})
	if err != nil {
		if nf, ok := err.(*mem.NotFoundError); ok {
			for _, w := range nf.Warnings {
				fmt.Fprintln(a.Stderr, "warning: "+w.Message)
			}
			return usagef("会话不存在: %s", id)
		}
		return err
	}
	for _, w := range result.Warnings {
		fmt.Fprintln(a.Stderr, "warning: "+w.Message)
	}

	if flags.boolFlag("json") {
		return a.printJSON(memExtractWire{
			Session: result.Session, Phase: result.Phase, Windows: result.Windows,
			TotalTurns: result.TotalTurns, Groups: result.Groups, Turns: result.Turns,
		})
	}

	s := result.Session
	fmt.Fprintf(a.Stdout, "# session: [%s] %s\n", s.Platform, s.ID)
	if s.Title != "" {
		fmt.Fprintf(a.Stdout, "# title: %s\n", s.Title)
	}
	if s.Cwd != "" {
		fmt.Fprintf(a.Stdout, "# cwd:   %s\n", memShortPath(s.Cwd))
	}
	if s.Created != "" {
		fmt.Fprintf(a.Stdout, "# date:  %s\n", memShortDate(s.Created))
	}
	line := fmt.Sprintf("# phase: %s  turns: %d/%d", result.Phase, len(result.Turns), result.TotalTurns)
	if grep := flags.flag("grep"); grep != "" {
		line += fmt.Sprintf(" (filtered by /%s/)", jsLower(grep))
	}
	if len(result.Windows) > 0 {
		line += fmt.Sprintf("  windows: %d", len(result.Windows))
	}
	fmt.Fprintln(a.Stdout, line)
	fmt.Fprintln(a.Stdout)

	for _, g := range result.Groups {
		if g.Label != "" {
			fmt.Fprintf(a.Stdout, "--- task: %s ---\n\n", g.Label)
		}
		for _, t := range g.Turns {
			label := "Assistant"
			if t.Role == mem.RoleUser {
				label = "Human"
			}
			fmt.Fprintf(a.Stdout, "## %s\n\n", label)
			fmt.Fprintln(a.Stdout, t.Text)
			fmt.Fprint(a.Stdout, "\n---\n\n")
		}
	}
	return nil
}

// jsLower 复刻 JS 的 `String.prototype.toLowerCase`。
//
// 用 strings.ToLower 会让 `İ` 少一个小点，标题显示的过滤词与真正生效的过滤词
// 就不一样了——「只是显示」的代码最容易让人误判。
func jsLower(s string) string { return mem.Lower(s) }

func parsePhaseFlag(raw string) (mem.Phase, error) {
	switch raw {
	case "":
		return mem.PhaseAll, nil
	case string(mem.PhaseBrainstorm):
		return mem.PhaseBrainstorm, nil
	case string(mem.PhaseImplement):
		return mem.PhaseImplement, nil
	case string(mem.PhaseAll):
		return mem.PhaseAll, nil
	}
	return "", usagef("未知的 --phase: %s（可用 brainstorm|implement|all）", raw)
}

func (a *App) memPrintHelp() {
	fmt.Fprintf(a.Stdout, `specrune mem — 检索 Claude/Codex/Devin/DSH/Grok/OpenCode/Pi/ZCode 的历史会话

子命令:
  list                     列出会话（不带子命令时默认执行）
  search <关键词>           检索会话内容
                            默认 brief：每个会话一行统计 + 至多 1 条 200 字摘录，
                            只显示前 3 个会话；--full 恢复全部会话与完整摘录
  context <会话 id>         下钻：命中密度最高的若干轮 + 上下文
                            （与 search 配对使用，用 --grep KW 指定锚点）
  extract <会话 id>         导出清洗后的完整对话（--grep KW 过滤轮次）
  projects                 列出有活动的项目目录及各平台会话数 —
                            用它先看清有哪些 --cwd 可以传给 search

选项:
  --platform %s   默认 all
  --since YYYY-MM-DD       含端点的下界
  --until YYYY-MM-DD       含端点的上界（含当天全天）
  --global                 不按项目限定（默认按当前目录）
  --cwd <路径>              显式指定项目目录（--cwd all 等价 --global）
  --limit N                限制输出条数（list/search 默认 50，projects 默认 30）
  --grep KW                extract / context：按关键词过滤轮次（多 token 之间是 AND）
  --phase brainstorm|implement|all
                           extract：按 brainstorm 窗口切片（默认 all）
                           除 OpenCode 外的平台都支持；OpenCode 会告警并返回全量
  --turns N                context：返回几轮命中轮次（默认 3）
  --around N               context：每轮命中向两侧各扩几轮（默认 1）
  --max-chars N            context：总字符预算（默认 6000，约 1500 token）
  --include-children       search / context：把 OpenCode 的子智能体会话合并进父会话
  --json                   以 JSON 输出
  --help, -h               显示本帮助

示例:
  specrune mem
  specrune mem list --global --platform claude --since 2026-04-01
  specrune mem search "session insight" --global
  specrune mem extract 5842592d --grep memory
  specrune mem extract 5842592d --phase brainstorm
`, strings.Join(memPlatformChoices(), "|"))
}
