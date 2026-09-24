// Package mem 实现跨会话记忆召回：只读索引各 AI 编码平台自己的会话日志。
//
// 这里没有「记忆库」。所谓跨会话记忆，全部来自平台已经写在磁盘上的东西——
// Claude Code 的 `~/.claude/projects/**/*.jsonl`、Codex 的 rollout 文件、
// Pi 的会话记录、以及几个平台的 SQLite。本包只做三件事：找到它们、把各家的
// 格式归一成同一种「对话轮次」、在归一后的文本上做检索与窗口提取。
//
// 这样设计的原因很实际：任何「再存一份」的方案都会与平台自身的会话记录
// 分叉——用户在一处删了会话、在另一处还在；或者两个存储对同一轮对话给出
// 不同的时间戳。只读是唯一不需要同步策略的选择。
//
// v1 不读 channel 的事件日志：那是另一套数据（协作运行时的事件流），
// 有自己的 schema 与投影规则，混进来会让这里的「会话」概念变得含糊。
package mem

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"specrune/internal/jscompat"
)

// =============================================================================
// 平台
// =============================================================================

// SourceKind 是支持的会话来源平台。
type SourceKind string

const (
	SourceClaude   SourceKind = "claude"
	SourceCodex    SourceKind = "codex"
	SourceDevin    SourceKind = "devin"
	SourceGrok     SourceKind = "grok"
	SourceOpencode SourceKind = "opencode"
	SourcePi       SourceKind = "pi"
	SourceZcode    SourceKind = "zcode"
)

// SourceKinds 是平台全集，顺序固定。
//
// 顺序会影响 `listAll` 的扇出顺序，进而影响排序相同时的稳定性。固定它，
// 两次运行才会给出同样的列表。
var SourceKinds = []SourceKind{
	SourceClaude, SourceCodex, SourceDevin, SourceGrok,
	SourceOpencode, SourcePi, SourceZcode,
}

// IsSourceKind 判断是否是可识别的平台名。
func IsSourceKind(v string) bool {
	for _, k := range SourceKinds {
		if string(k) == v {
			return true
		}
	}
	return false
}

// Phase 是会话语义切片。
type Phase string

const (
	PhaseBrainstorm Phase = "brainstorm"
	PhaseImplement  Phase = "implement"
	PhaseAll        Phase = "all"
)

// Role 是对话轮次的角色。
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// =============================================================================
// 数据模型
// =============================================================================

// Turn 是一轮清洗后的对话。
type Turn struct {
	Role Role
	Text string
	// Marker 标记这是一个「压缩边界」而不是真实发言。它留在池子里，让
	// extract / context 能显示模型自己的上下文在哪里被切断，但不参与检索
	// 计分——平台给出的摘要复述的正是池子里已经有的那些轮次，两边都算
	// 等于同一件事被计两次。
	Marker bool
}

// turnWire 是 Turn 的线上形状，字段名与上游 DialogueTurn 一致。
//
// 单独定义而不是给 Turn 加 json tag：上游的 `kind` 是 `"marker" | undefined`
// 的联合类型，非标记轮次里**整个字段都不出现**。用 `bool` 直接序列化会多出
// 一个 `"Marker": false`，而这个 JSON 是给外部消费的（`--json` 与 IPC），多
// 一个字段就多一份要维护的兼容承诺。
type turnWire struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
	Kind string `json:"kind,omitempty"`
}

// MarshalJSON 让 Turn 序列化成上游的形状。
func (t Turn) MarshalJSON() ([]byte, error) {
	w := turnWire{Role: t.Role, Text: t.Text}
	if t.Marker {
		w.Kind = "marker"
	}
	return json.Marshal(w)
}

// UnmarshalJSON 接受上游形状，让写出去的东西能读回来。
func (t *Turn) UnmarshalJSON(data []byte) error {
	var w turnWire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	t.Role = w.Role
	t.Text = w.Text
	t.Marker = w.Kind == "marker"
	return nil
}

// TurnKey 返回轮次的去重键：角色 + 清洗后的原文。
//
// 分隔符是 **NUL（U+0000）而不是空格**。这一点必须照抄：上游 dialogue.ts 的
// `turnKey` 里就夹着一个真实的 NUL 字节（已在 git 历史中确认是上游原样内容，
// 不是本地复制走样）。虽然清理后的对话文本几乎不可能含 NUL，换成分隔符在
// 几乎全部情形下不可观测，但「几乎」不是「全部」—— 这里不给自己留一个
// 需要靠推理才能排除的差异。
func TurnKey(t Turn) string { return string(t.Role) + "\x00" + t.Text }

// Session 是跨平台统一的会话元数据。
type Session struct {
	Platform SourceKind `json:"platform"`
	ID       string     `json:"id"`
	Title    string     `json:"title,omitempty"`
	Cwd      string     `json:"cwd,omitempty"`
	Created  string     `json:"created,omitempty"`
	Updated  string     `json:"updated,omitempty"`
	FilePath string     `json:"filePath"`
	// ParentID 仅 OpenCode 有：子代理链的父会话 id。
	ParentID string `json:"parent_id,omitempty"`
}

// Filter 是会话选择条件。字段全为可选：platform 默认 all、limit 默认 50。
type Filter struct {
	Platform string
	Since    *time.Time
	Until    *time.Time
	Cwd      string
	// Limit 用指针而不是 int，为了把「没写」和「写了 0」分开。
	//
	// 上游是 `filter?.limit ?? 50`，所以 `--limit 0` 是**合法且有意义**的
	// 输入：它要求返回 0 条。若用 int 并把 0 当作「未设置」，`--limit 0`
	// 会静默变成 50——用户明确要求的空结果被换成一个满的结果，这是最不该
	// 静默处理的一类差异。
	Limit *int
}

// DefaultLimit 是未指定 limit 时的默认值。
const DefaultLimit = 50

// Resolve 填上默认值，让内部辅助函数总能拿到完整条件。
func (f Filter) Resolve() Filter {
	out := f
	if out.Platform == "" {
		out.Platform = "all"
	}
	if out.Limit == nil {
		n := DefaultLimit
		out.Limit = &n
	}
	return out
}

// limitOr 返回 limit 的实际取值（已 Resolve 过则等价于解引用）。
func (f Filter) limitOr(fallback int) int {
	if f.Limit == nil {
		return fallback
	}
	return *f.Limit
}

// withLimit 返回一个只改了 limit 的副本。
func (f Filter) withLimit(n int) Filter {
	out := f
	out.Limit = &n
	return out
}

// inScope 判断某平台是否落在过滤条件内。
func (f Filter) inScope(kind SourceKind) bool {
	return f.Platform == "all" || f.Platform == string(kind)
}

// Warning 是来源侧的非致命问题，由调用方决定怎么呈现。
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Excerpt 是一段摘录。
type Excerpt struct {
	Role    Role   `json:"role"`
	Snippet string `json:"snippet"`
}

// Hit 是单个会话上的命中统计。
type Hit struct {
	Count      int       `json:"count"`
	UserCount  int       `json:"userCount"`
	AsstCount  int       `json:"asstCount"`
	TotalTurns int       `json:"totalTurns"`
	Excerpts   []Excerpt `json:"excerpts"`
}

// Match 是一条检索结果。
type Match struct {
	Session           Session `json:"session"`
	Score             float64 `json:"score"`
	Hit               Hit     `json:"hit"`
	DescendantsMerged int     `json:"descendantsMerged"`
}

// SearchResult 是检索结果集。
type SearchResult struct {
	Matches      []Match   `json:"matches"`
	TotalMatches int       `json:"totalMatches"`
	Warnings     []Warning `json:"warnings"`
}

// ContextTurn 是窗口里的一轮。
type ContextTurn struct {
	Idx   int    `json:"idx"`
	Role  Role   `json:"role"`
	Text  string `json:"text"`
	IsHit bool   `json:"isHit"`
}

// ContextResult 是下钻结果。
type ContextResult struct {
	Session        Session       `json:"session"`
	Query          string        `json:"query,omitempty"`
	TotalTurns     int           `json:"totalTurns"`
	TotalHitTurns  int           `json:"totalHitTurns"`
	MergedChildren int           `json:"mergedChildren"`
	BudgetUsed     int           `json:"budgetUsed"`
	MaxChars       int           `json:"maxChars"`
	Turns          []ContextTurn `json:"turns"`
	Warnings       []Warning     `json:"warnings"`
}

// Window 是一段 brainstorm 窗口。
type Window struct {
	Label string `json:"label"`
	// StartTurn 含，EndTurn 不含。
	StartTurn int `json:"startTurn"`
	EndTurn   int `json:"endTurn"`
}

// Group 是一组带标签的轮次。
type Group struct {
	Label string `json:"label"`
	Turns []Turn `json:"turns"`
}

// groupWire 是 Group 的线上形状。
//
// 无标签的分组在上游是 `label: null`（不是空串）：`phase: all` 与「找不到
// 边界」这两种情形都产出一个无标签分组，消费方靠 `null` 判断「这不是某次
// brainstorm 的窗口」。空串在有标签时会与一个空 slug 混淆。
type groupWire struct {
	Label *string `json:"label"`
	Turns []Turn  `json:"turns"`
}

// MarshalJSON 让 Group 序列化成上游的形状。
func (g Group) MarshalJSON() ([]byte, error) {
	w := groupWire{Turns: g.Turns}
	if g.Label != "" {
		label := g.Label
		w.Label = &label
	}
	if w.Turns == nil {
		w.Turns = []Turn{}
	}
	return json.Marshal(w)
}

// UnmarshalJSON 接受上游形状。
func (g *Group) UnmarshalJSON(data []byte) error {
	var w groupWire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	if w.Label != nil {
		g.Label = *w.Label
	} else {
		g.Label = ""
	}
	g.Turns = w.Turns
	return nil
}

// ExtractResult 是对话导出结果。
type ExtractResult struct {
	Session    Session   `json:"session"`
	Phase      Phase     `json:"phase"`
	Windows    []Window  `json:"windows"`
	TotalTurns int       `json:"totalTurns"`
	Groups     []Group   `json:"groups"`
	Turns      []Turn    `json:"turns"`
	Warnings   []Warning `json:"warnings"`
}

// ProjectSummary 是按项目目录聚合的结果。
type ProjectSummary struct {
	Cwd        string             `json:"cwd"`
	LastActive string             `json:"last_active"`
	Sessions   int                `json:"sessions"`
	ByPlatform map[SourceKind]int `json:"by_platform"`
}

// NotFoundError 表示请求的会话 id 无法解析。
type NotFoundError struct {
	SessionID string
	Warnings  []Warning
}

func (e *NotFoundError) Error() string {
	return "mem session not found: " + e.SessionID
}

// =============================================================================
// 时间与路径工具
// =============================================================================

// isoMillisFormat 是 JS `Date.prototype.toISOString()` 的输出格式。
const isoMillisFormat = jscompat.ISOMillisFormat

// maxTimeMillis 是 JS Date 能表示的最大毫秒数（±8.64e15）。
const maxTimeMillis = jscompat.MaxTimeMillis

// jsToISOString 等价于 JS 的 `Date.prototype.toISOString()`。
//
// ok=false 表示毫秒数超出 JS Date 的可表示范围，此时 JS 会抛 RangeError。
// 扩展年份（`+275760-…`）那一段的处理写在 jscompat。
func jsToISOString(ms float64) (string, bool) { return jscompat.ToISOString(ms) }

// isoFromMillis 把 Unix 毫秒转成 ISO 字符串。
//
// 带一道 `<= 0` 的裁剪，是因为调用它的路径（平台的 epoch 时间戳）把 0 和负数
// 当作「没有时间戳」——这是适配器层 `toIso` 的语义，不是 toISOString 的语义。
// 需要纯粹的 toISOString 行为时用 jsToISOString。
func isoFromMillis(ms float64) string {
	if ms <= 0 || ms > maxTimeMillis {
		return ""
	}
	s, ok := jsToISOString(ms)
	if !ok {
		return ""
	}
	return s
}

// toISOFromEpoch 对应各 SQLite 适配器里的 `toIso`。
//
// 顺序要紧：先做类型判断（JS 的 `typeof epochMs !== "number"`），再做值域裁剪。
// 一个损坏或敌意的时间戳必须退化成「没有时间戳」，而不能把 RangeError 抛出
// 行循环、让整条命令失败。
func toISOFromEpoch(v any) string {
	ms, ok := v.(float64)
	if !ok {
		return ""
	}
	if math.IsNaN(ms) || math.IsInf(ms, 0) {
		return ""
	}
	if ms <= 0 || ms > maxTimeMillis {
		return ""
	}
	s, _ := jsToISOString(ms)
	return s
}

// isoFromTime 按 JS 的格式输出时间。
func isoFromTime(t time.Time) string { return t.UTC().Format(isoMillisFormat) }

// nowISO 返回当前时间的 ISO 字符串。
func nowISO() string { return isoFromTime(time.Now()) }

// parseISOMillis 把时间戳字符串解析成 Unix 毫秒；不可解析返回 ok=false。
//
// 语义对齐 JS 的 `Date.parse`：不可解析时上游会拿到 NaN，而
// `Number.isNaN(+t)` 为真时过滤器直接放行——所以「解析失败」在这里不是一个
// 错误，而是一个**放行**信号，返回 ok=false 即可。
//
// 「仅日期按 UTC、不带时区的日期时间按本地」这条分叉写在 jscompat。
func parseISOMillis(s string) (float64, bool) { return jscompat.ParseISOMillis(s) }

// fileModTimeISO 返回文件 mtime 的 ISO 字符串；失败返回空串。
func fileModTimeISO(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return isoFromTime(info.ModTime())
}

// ParseDate 解析 JS 的 `new Date(s)` 能接受的时间串。
//
// ok=false 表示会得到 NaN。调用方据此区分「用户给的时间串写错了」（应当报错
// 退出）与「会话文件里的时间戳坏了」（应当放行）——同一套解析、两种处置，
// 所以这里不做任何兜底。
func ParseDate(s string) (time.Time, bool) {
	ms, ok := parseISOMillis(s)
	if !ok {
		return time.Time{}, false
	}
	return time.UnixMilli(int64(ms)).UTC(), true
}

// ISOString 把时间格式化成 JS `toISOString()` 的形状。
//
// 输出格式必须与内部产出的时间戳串完全一致（毫秒固定三位、恒为 `Z`）：这些
// 字符串既是显示值也是**排序键**，两处格式不同会让同一个时刻比出两种顺序。
func ISOString(t time.Time) string { return isoFromTime(t) }

// ISODatePrefix 返回 ISO 串的日期部分，等价于 `toISOString().slice(0, 10)`。
func ISODatePrefix(t time.Time) string {
	s := isoFromTime(t)
	if len(s) < 10 {
		return s
	}
	return s[:10]
}

// HomeDir 返回用户主目录。
//
// 对外暴露是为了让调用方（CLI 的路径缩写）用**同一个**主目录取值。各自去
// 调 os.UserHomeDir 会让「~」展开到某个目录、而路径缩写用的是另一个，两处
// 输出互相矛盾。
func HomeDir() string { return homeDir() }

// homeDir 返回用户主目录。测试通过改环境变量覆盖。
func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	return os.Getenv("HOME")
}

// expandHome 展开 `~` 前缀。
//
// 展开规则刻意与上游一致：`~` 单独、`~/x`、`~\x` 三种形式都展开，其余原样
// 返回——包括 `~user/x` 这种本实现不支持的写法。
func expandHome(p string) string {
	if p == "~" {
		return homeDir()
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(homeDir(), p[2:])
	}
	return p
}

// resolveDBPath 解析「可能存在的数据库路径」：`""` 表示这台机器上没有。
//
// `:memory:` 被当成「没有文件」而不是「内存库」：mem 只读磁盘上的真实记录，
// 一个内存数据库里不可能有可召回的历史。
func resolveDBPath(override, defDir, defaultName string) string {
	o := strings.TrimSpace(override)
	if o != "" {
		if o == ":memory:" {
			return ""
		}
		expanded := expandHome(o)
		if filepath.IsAbs(expanded) {
			return expanded
		}
		return filepath.Join(defDir, expanded)
	}
	return filepath.Join(defDir, defaultName)
}

// walkDir 递归枚举目录下的所有文件。
//
// 用栈而不是递归：会话目录可能很深（Codex 按日期分层），递归深度不可控。
// 缺失的根目录与不可读的子目录静默跳过——一个权限不对的目录不该让整次
// 检索失败。
func walkDir(root string) []string {
	if _, err := os.Stat(root); err != nil {
		return nil
	}
	var out []string
	stack := []string{root}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries, err := os.ReadDir(cur)
		if err != nil {
			continue
		}
		for _, e := range entries {
			p := filepath.Join(cur, e.Name())
			if e.IsDir() {
				stack = append(stack, p)
			} else if e.Type().IsRegular() {
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}

// listDirs 返回目录下所有子目录。
func listDirs(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, filepath.Join(root, e.Name()))
		}
	}
	return out
}

// dirEntry 是一个目录项的极简视图（os.DirEntry 会随 Close 失效，这里复制出来）。
type dirEntry struct {
	Name  string
	IsDir bool
	// IsFile 为真当且仅当这是一个**普通文件**。
	//
	// 符号链接为假——上游用的是 `Dirent.isFile()`，它同样把符号链接排除在外。
	// 这里刻意不加「顺着链接找过去」的宽容，否则指向别处的 `.jsonl` 会被当成
	// 会话文件读进来，而它的内容并不属于这个项目目录。
	IsFile bool
}

// readDirEntries 读取目录项。os.ReadDir 保证按名字排序，输出因此可复现。
func readDirEntries(dir string) []dirEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]dirEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, dirEntry{
			Name:   e.Name(),
			IsDir:  e.IsDir(),
			IsFile: e.Type().IsRegular(),
		})
	}
	return out
}

// =============================================================================
// 平台根目录
// =============================================================================

func claudeProjectsDir() string {
	return filepath.Join(homeDir(), ".claude", "projects")
}

func codexSessionsDir() string {
	return filepath.Join(homeDir(), ".codex", "sessions")
}

func zcodeDBPath() string {
	return filepath.Join(homeDir(), ".zcode", "cli", "db", "db.sqlite")
}

func grokSessionsDir() string {
	return filepath.Join(homeDir(), ".grok", "sessions")
}

// opencodeDataDir 返回 OpenCode 的数据根。
//
// OpenCode 在所有平台都遵循 XDG 规则（没有 Windows 的 %LOCALAPPDATA% 分支），
// 所以 Windows 上它落在 `%USERPROFILE%\.local\share\opencode`。
// 每次调用都重新读环境变量，而不是在包加载时算一次：调用方（或测试）设了
// `XDG_DATA_HOME` 就该看到自己的值。
func opencodeDataDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "opencode")
	}
	return filepath.Join(homeDir(), ".local", "share", "opencode")
}

// opencodeDBPath 解析 OpenCode 的会话数据库。
//
// 解析顺序与 OpenCode 自己一致：环境变量覆盖 → `opencode.db` → 按 mtime
// 取最新的 `opencode-<channel>.db`。channel 是编译进用户二进制里的，从这里
// 看不出来，所以只能按「最近写过」来猜。
func opencodeDBPath() string {
	dir := opencodeDataDir()
	if o := strings.TrimSpace(os.Getenv("OPENCODE_DB")); o != "" {
		return resolveDBPath(o, dir, "")
	}
	primary := filepath.Join(dir, "opencode.db")
	if fileExists(primary) {
		return primary
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var newest string
	var newestMod time.Time
	for _, e := range entries {
		if e.IsDir() || !opencodeChannelDBRe.MatchString(e.Name()) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().After(newestMod) {
			newest, newestMod = full, info.ModTime()
		}
	}
	return newest
}

var opencodeChannelDBRe = regexp.MustCompile(`^opencode-.+\.db$`)

// devinCliDataDir 返回 Devin CLI 的数据根。
//
// Windows 与 Unix 不同：官方日志路径在 `%APPDATA%\devin\cli`，而不是 XDG 下。
func devinCliDataDir() string {
	if isWindows() {
		appData := strings.TrimSpace(os.Getenv("APPDATA"))
		if appData == "" {
			appData = filepath.Join(homeDir(), "AppData", "Roaming")
		}
		return filepath.Join(appData, "devin", "cli")
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "devin", "cli")
	}
	return filepath.Join(homeDir(), ".local", "share", "devin", "cli")
}

// devinDBPath 解析 Devin CLI 的会话数据库。
func devinDBPath() string {
	return resolveDBPath(os.Getenv("DEVIN_DB_PATH"), devinCliDataDir(), "sessions.db")
}

// piAgentDir 返回 Pi 的 agent 目录。
func piAgentDir() string {
	if dir := strings.TrimSpace(os.Getenv("PI_CODING_AGENT_DIR")); dir != "" {
		return expandHome(dir)
	}
	return filepath.Join(homeDir(), ".pi", "agent")
}

// piSessionsDir 返回 Pi 的会话目录。
func piSessionsDir() string {
	if dir := strings.TrimSpace(os.Getenv("PI_CODING_AGENT_SESSION_DIR")); dir != "" {
		return expandHome(dir)
	}
	return filepath.Join(piAgentDir(), "sessions")
}

// piSessionRoots 返回 Pi 可能使用的所有会话根目录（去重后）。
//
// 之所以是「多个根」：Pi 允许在全局 settings.json 与项目 `.pi/settings.json`
// 里覆盖 sessionDir，而用户完全可能同时用到两者。
func piSessionRoots(cwd string) []string {
	roots := []string{filepath.Join(piAgentDir(), "sessions"), piSessionsDir()}
	if dir := readPiSettingsSessionDir(filepath.Join(piAgentDir(), "settings.json")); dir != "" {
		roots = append(roots, dir)
	}
	if cwd != "" {
		if dir := readPiSettingsSessionDir(filepath.Join(cwd, ".pi", "settings.json")); dir != "" {
			roots = append(roots, dir)
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, r := range roots {
		abs := absClean(r)
		if seen[abs] {
			continue
		}
		seen[abs] = true
		out = append(out, r)
	}
	return out
}

// readPiSettingsSessionDir 读 Pi settings.json 里的 sessionDir。
func readPiSettingsSessionDir(settingsFile string) string {
	raw, err := os.ReadFile(settingsFile)
	if err != nil {
		return ""
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ""
	}
	v, ok := parsed["sessionDir"].(string)
	if !ok || strings.TrimSpace(v) == "" {
		return ""
	}
	expanded := expandHome(v)
	if filepath.IsAbs(expanded) {
		return expanded
	}
	return filepath.Join(filepath.Dir(settingsFile), expanded)
}

// claudeProjectDirFromCwd 复刻 Claude 把 cwd 转成项目目录名的规则。
//
// 实测（`~/.claude/projects/`）：路径分隔符、盘符冒号、`_`、`.` 都变成 `-`。
// 于是 `/Users/x/.codex/...` 得到 `-Users-x--codex-...`，`snap_note` 得到
// `snap-note`。看着奇怪，但这是 Claude 自己写的名字——猜错就找不到目录。
func claudeProjectDirFromCwd(cwd string) string {
	return filepath.Join(claudeProjectsDir(), claudeCwdEscapeRe.ReplaceAllString(cwd, "-"))
}

var claudeCwdEscapeRe = regexp.MustCompile(`[/\\:_.]`)

// grokProjectDirFromCwd 复刻 Grok 用 URL 编码 cwd 命名项目目录的规则。
func grokProjectDirFromCwd(cwd string) string {
	abs := absClean(cwd)
	return filepath.Join(grokSessionsDir(), encodePathComponent(abs))
}

// grokCwdFromProjectDir 是 grokProjectDirFromCwd 的逆。
//
// 目录名不是合法百分号编码时返回空串，而不是抛错：一个手工创建的目录不该
// 让整次枚举失败。
func grokCwdFromProjectDir(dirName string) string {
	decoded, err := decodePathComponent(dirName)
	if err != nil {
		return ""
	}
	return decoded
}

// piProjectDirFromCwd 复刻 Pi 用 `--<cwd 去首分隔符并把分隔符换成 ->--` 命名
// 项目目录的规则。
func piProjectDirFromCwd(cwd string) string {
	abs := absClean(cwd)
	safe := strings.TrimPrefix(abs, "/")
	safe = strings.TrimPrefix(safe, `\`)
	safe = piCwdEscapeRe.ReplaceAllString(safe, "-")
	return filepath.Join(piSessionsDir(), "--"+safe+"--")
}

var piCwdEscapeRe = regexp.MustCompile(`[/\\:]`)

// =============================================================================
// 小工具
// =============================================================================

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func absClean(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return filepath.Clean(abs)
}

// jsonObject 解析一个 JSON 对象；非对象返回 nil。
func jsonObject(raw []byte) map[string]any {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return obj
}

// parseJSONValue 解析 JSON 字符串里的对象（SQLite 的 data 列用它）。
func parseJSONValue(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return jsonObject([]byte(raw))
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func strNonEmpty(v any) string {
	s, _ := v.(string)
	if s == "" {
		return ""
	}
	return s
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	if !ok {
		return 0, false
	}
	return f, true
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func arr(v any) []any {
	a, _ := v.([]any)
	return a
}

// isTrue 对应 JS 里的 `x === true`：只有真正的布尔真才算，字符串 "true"
// 或数字 1 都不算。
func isTrue(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

// isFiniteNumber 对应 JS 的 `Number.isFinite`：NaN 与 ±Inf 都不算，
// 且非数字类型一律为假（不像全局的 isFinite 会先做类型转换）。
func isFiniteNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// Warnings 收集单次命令内出现的所有降级提示。
//
// 上游用「可变数组 + 按 code 线性去重」来表达「同一种情况每次命令只报一条」。
// Go 的切片是值类型，把 `[]Warning` 一路传下去再 append 很容易丢写，所以包一层，
// 让调用点只传指针。
type Warnings struct {
	items []Warning
}

// Add 追加一条提示，不去重。
func (w *Warnings) Add(code, message string) {
	if w == nil {
		return
	}
	w.items = append(w.items, Warning{Code: code, Message: message})
}

// Has 报告该 code 是否已经记过。
func (w *Warnings) Has(code string) bool {
	if w == nil {
		return false
	}
	for _, item := range w.items {
		if item.Code == code {
			return true
		}
	}
	return false
}

// AddOnce 追加一条提示，但同一个 code 只记一次。
func (w *Warnings) AddOnce(code, message string) {
	if w == nil || w.Has(code) {
		return
	}
	w.Add(code, message)
}

// List 返回已收集的提示。接收者为 nil 时返回 nil。
func (w *Warnings) List() []Warning {
	if w == nil {
		return nil
	}
	return w.items
}

func fmtCode(code, message string) Warning {
	return Warning{Code: code, Message: message}
}

func errf(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}
