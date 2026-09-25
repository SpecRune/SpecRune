// Package trellis —— 活跃任务解析。
//
// 本文件是上游 `.trellis/scripts/common/active_task.py` 的等价实现。
// 「活跃任务」是这个系统的中枢：逐轮面包屑、子代理上下文、看板高亮都从
// 它派生。因此这里的每一条分支都对应上游一个真实修过的缺陷，而不是
// 「顺手加一层容错」。
//
// 一条贯穿全文件的设计约束：**没有会话身份就没有活跃任务**。
// 上游曾经在拿不到身份时退化为「会话目录里只有一个文件，那它就是活跃
// 任务的」，这条推断路径产生了 #549 / #608 / #511 / #415——两个窗口
// 并行时，一个窗口会认领另一个窗口的任务。0.6.17 的上游把这条退化
// 路径改成了必须显式开启（`allow_single_session_fallback`），本实现
// 连那个开关也不提供，只保留显式绑定。
package trellis

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// =============================================================================
// 常量表
// =============================================================================

const (
	// SourceSession 表示指针来自当前会话的身份。
	SourceSession = "session"
	// SourceNone 表示没有会话身份，因而没有活跃任务。
	SourceNone = "none"

	// ShellTicketTTLSeconds 是 shell 票据的有效期（秒）。
	//
	// 30 秒不是随手取的：票据的作用是把「钩子刚刚看到的会话身份」递给
	// 「紧接着由 Agent 发起的 shell 命令」。这个间隔是人机交互级别的一次
	// 工具调用，30 秒足够；而它短到即使某张票据没被消费掉，也不会在
	// 下一个命令上意外生效。
	ShellTicketTTLSeconds = 30

	// KeySanitizeMaxLen 是会话标识片段的最大长度（对齐上游 `[:160]`）。
	KeySanitizeMaxLen = 160

	// ShellTicketDirName 是 shell 票据目录名。
	ShellTicketDirName = "shell-tickets"
	// ShellTicketLegacyDirName 是 0.6.13 之前 Cursor 专用的旧目录名。
	//
	// 只读不写：升级过程中跨版本执行的那一条命令不该悄悄退化。
	ShellTicketLegacyDirName = "cursor-shell"
)

// 会话文件 / 票据 JSON 里的字段名。
const (
	keyCurrentTask = "current_task"
	keyCurrentRun  = "current_run"
	keyPlatform    = "platform"
	keyLastSeenAt  = "last_seen_at"
	keyContextKey  = "context_key"
	keySubcommands = "subcommands"
	keyCreatedAt   = "created_at_epoch"
	keyExpiresAt   = "expires_at_epoch"
	keyCwd         = "cwd"
)

// TaskSessionCommands 是会被 shell 票据桥接的 task 子命令。
//
// 只有这三个命令需要会话身份：另外那些（create / list / archive…）
// 要么不碰会话指针，要么本来就接受显式参数。
var TaskSessionCommands = map[string]bool{"start": true, "current": true, "finish": true}

// sessionKeys / conversationKeys / transcriptKeys 是平台钩子载荷里
// 会话标识的候选字段名（同一概念的大小写变体）。
var (
	sessionKeys      = []string{"session_id", "sessionId", "sessionID"}
	conversationKeys = []string{"conversation_id", "conversationId", "conversationID"}
	transcriptKeys   = []string{"transcript_path", "transcriptPath", "transcript"}
	// nestedKeys 是载荷里可能再套一层的容器键。
	nestedKeys = []string{"input", "properties", "event", "hook_input", "hookInput"}
)

// knownPlatforms 是会被认作「上下文键前缀」的平台名。
//
// 用途单一但重要：钩子没报平台时，从上下文键的 `<platform>_` 前缀反推，
// 这样会话文件里的 platform 字段不会退化成 "session"。
var knownPlatforms = map[string]bool{
	"claude": true, "codex": true, "cursor": true, "opencode": true,
	"gemini": true, "droid": true, "qoder": true, "codebuddy": true,
	"kiro": true, "copilot": true, "pi": true, "trae": true,
	"grok": true, "kimi": true, "zcode": true, "snow": true, "dsh": true,
}

// envKeyTable 是「平台 → 该平台导出的环境变量名」的有序表。
//
// 上游对 21 个平台做过一次审计，结论是**绝大多数猜测出来的
// `<PLATFORM>_SESSION_ID` 从来不存在**，而它们的整齐划一恰恰是唯一
// 「证据」。所以这里只保留被实际验证过的名字；没有验证过名字的平台
// 在这张表里没有条目，它只能经由 TRELLIS_CONTEXT_ID 或 shell 票据解析。
//
// 顺序有语义：表按序扫描，所以「可能被别的宿主继承」的条目不能排在前面。
type envKeyTable []struct {
	Platform string
	Keys     []string
}

// envSessionKeys 是会话标识环境变量表。
//
// DSH 必须排第一：一个从 Codex 里启动的 DSH 会同时带着 CODEX_THREAD_ID，
// 而无平台限定的扫描是按序进行的——任何更靠前的条目都会替 DSH 认领会话，
// 写下一个属于别人的 `codex_<thread>` 指针。DSH_SESSION_ID 是这里唯一
// 没有别家会设置的名字，所以它排第一是安全的。
var envSessionKeys = envKeyTable{
	{"dsh", []string{"DSH_SESSION_ID"}},
	// 真实存在但未进文档：在 Claude Code 的 bash 子进程环境里可见。
	// CLAUDE_SESSION_ID 已被移除——同一个环境里确认不存在。
	{"claude", []string{"CLAUDE_CODE_SESSION_ID"}},
	// 真实存在但未进文档：codex-cli 会注入到 shell 子进程。
	// CODEX_SESSION_ID 已被移除——实测不存在。
	{"codex", []string{"CODEX_THREAD_ID"}},
	// 只有钩子作用域可见：Gemini 的钩子运行器会设置它，
	// 但它的 shell 工具不会把它带进子进程。
	{"gemini", []string{"GEMINI_SESSION_ID"}},
	// 同上：Qoder IDE 插件的钩子执行期间注入。
	{"qoder", []string{"QODER_SESSION_ID"}},
	// 未经证实（文档里没有，但多个代理运行时都以它做判定），保留。
	{"kiro", []string{"KIRO_SESSION_ID"}},
	// 未经证实，保留历史名作为兜底。
	{"copilot", []string{"COPILOT_SESSION_ID", "COPILOT_SESSIONID"}},
	// ZCode 闭源，命名上向 Claude 看齐。平台限定的查找（_iter_env_keys
	// 会按平台名过滤）保证它只在已判定为 zcode 时才生效，
	// 与上面 claude 的条目不会互相抢。
	{"zcode", []string{"CLAUDE_CODE_SESSION_ID", "CLAUDE_SESSION_ID"}},
	// Snow 按设计导出（它的 sessionIdentityEnv.ts 明确为 Trellis 准备）。
	{"snow", []string{"SNOW_SESSION_ID"}},
}

// envConversationKeys 是会话「对话 id」环境变量表。
var envConversationKeys = envKeyTable{
	// cursor-agent（CLI）真实导出，未进文档。Cursor IDE 侧未证实。
	// 编造出来的 CURSOR_SESSION_ID 已从会话表移除——实测为空。
	{"cursor", []string{"CURSOR_CONVERSATION_ID", "CURSOR_CONVERSATIONID"}},
}

// envTranscriptKeys 是 transcript 路径环境变量表。
var envTranscriptKeys = envKeyTable{
	// 只有钩子作用域可见。
	{"cursor", []string{"CURSOR_TRANSCRIPT_PATH"}},
	// 以下几项只做过会话表的审计，不要把「未研究」读成「已证实为假」。
	{"gemini", []string{"GEMINI_TRANSCRIPT_PATH"}},
	{"droid", []string{"FACTORY_TRANSCRIPT_PATH", "DROID_TRANSCRIPT_PATH"}},
	{"qoder", []string{"QODER_TRANSCRIPT_PATH"}},
	{"codebuddy", []string{"CODEBUDDY_TRANSCRIPT_PATH"}},
}

// envPlatformAliases 把环境阶段的平台别名归一到规范名。
var envPlatformAliases = map[string]string{
	"claude-code":    "claude",
	"factory":        "droid",
	"factory-ai":     "droid",
	"github-copilot": "copilot",
}

// contextKeyPlatformAliases 把上下文键里的平台名归一。
//
// ZCode 刻意复用 Claude 的会话环境变量名：钩子知道宿主是 ZCode，
// 而后来的 shell 命令只看得见那个共用名，于是从 claude 条目解析出来。
// 两条路径必须落到同一个运行时文件名上，否则会写出一个谁也不会再读的
// 会话文件。
var contextKeyPlatformAliases = map[string]string{
	"zcode": "claude",
	// Factory Droid 的配置目录是 `.factory/`，按安装目录自称的平台会报
	// "factory"，它的兄弟钩子报 "droid"。归一到同一个。
	"factory": "droid",
}

// =============================================================================
// ActiveTask
// =============================================================================

// ActiveTask 是活跃任务的解析结果。
type ActiveTask struct {
	// TaskRef 是仓库内相对 POSIX 路径（如 `.trellis/tasks/09-09-x`）；
	// 无活跃任务时为 ""。
	TaskRef string
	// Source 取 SourceSession / SourceNone。
	Source string
	// ContextKey 是会话标识；无身份时为 ""。
	ContextKey string
	// Stale 表示指针指向的任务目录已不存在。
	Stale bool
	// StatusHint 是 task.json 里声明的状态；读不到时为 ""。
	//
	// 空串有明确含义：**任务记录坏了**（文件缺失 / 非法 JSON / status 为空），
	// 面包屑据此走 task_error 分支，而不是误报成「没有任务」。
	StatusHint string
}

// Describe 返回形如 `session:<key>` 的来源标签（对齐上游输出）。
func (a ActiveTask) Describe() string {
	if a.Source == SourceSession && a.ContextKey != "" {
		return "session:" + a.ContextKey
	}
	return a.Source
}

// HasTask 表示解析结果指向一个任务（可能已 stale）。
func (a ActiveTask) HasTask() bool { return a.TaskRef != "" }

// BreadcrumbID 返回面包屑首行展示的任务标识。
//
// 取 task.json 的 `id`，缺失时退化为目录名——与上游 `data.get("id") or
// task_dir.name` 一致。目录名是唯一一个「即使记录坏了也还存在」的标识，
// 所以它必须能兜住：一个 task_error 面包屑如果连任务都指不出来，
// 用户就不知道该去修哪个目录。
func (a ActiveTask) BreadcrumbID(repoRoot string) string {
	if a.TaskRef == "" {
		return ""
	}
	base := a.TaskRef
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	if a.Stale {
		return base
	}
	abs, err := ResolveTaskRef(a.TaskRef, repoRoot)
	if err != nil {
		return base
	}
	if t, lerr := LoadTask(abs); lerr == nil && t != nil {
		if id := strings.TrimSpace(stringValue(t.Raw["id"])); id != "" {
			return id
		}
	}
	return base
}

// =============================================================================
// 键与哈希
// =============================================================================

var keySanitizer = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// SanitizeKey 把任意字符串压成可安全用作文件名的键。
func SanitizeKey(raw string) string {
	out := keySanitizer.ReplaceAllString(strings.TrimSpace(raw), "_")
	out = strings.Trim(out, "._-")
	if len(out) > KeySanitizeMaxLen {
		out = out[:KeySanitizeMaxLen]
	}
	return out
}

// HashValue 返回 sha256 前 24 个十六进制字符（对齐上游 `_hash_value`）。
//
// 用途：某个标识 sanitize 之后留不下可用字符时（全中文、全符号），
// 也要有个稳定且不冲突的文件名。
func HashValue(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])[:24]
}

// asDict 只在值是对象时返回它。
func asDict(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

// stringValue 只在值是非空字符串时返回它。
func stringValue(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// lookupString 在载荷里按候选键名找字符串，会递归进嵌套容器。
//
// 「先查本层所有键，再递归进嵌套」的顺序与上游一致：宿主把同一个字段
// 放在本层或放在 `input` 下面都可能，本层优先。
func lookupString(data map[string]any, keys []string) string {
	if data == nil {
		return ""
	}
	for _, k := range keys {
		if v := stringValue(data[k]); v != "" {
			return v
		}
	}
	for _, nested := range nestedKeys {
		sub := asDict(data[nested])
		if sub == nil {
			continue
		}
		if v := lookupString(sub, keys); v != "" {
			return v
		}
	}
	return ""
}

// detectPlatform 判定载荷来自哪个平台。
//
// 平台名影响上下文键的前缀，进而决定会话文件名。判错平台不会报错，
// 只会让指针写进一个没人再读的文件——所以这里按证据强弱排序，
// 拿不准就返回 "session"。
func detectPlatform(data map[string]any, platform string) string {
	if strings.TrimSpace(platform) != "" {
		if k := SanitizeKey(platform); k != "" {
			return k
		}
		return "session"
	}
	if data != nil {
		for _, k := range []string{"_trellis_platform", "trellis_platform", "platform", "source"} {
			if v := stringValue(data[k]); v != "" {
				if k2 := SanitizeKey(v); k2 != "" {
					return k2
				}
				return "session"
			}
		}
		if stringValue(data["cursor_version"]) != "" {
			return "cursor"
		}
	}
	return "session"
}

// contextKeyFor 组装上下文键。
//
// transcript 走哈希而不是原值：transcript 是一个长文件路径，
// sanitize 之后会变成一个又长又不可读的文件名；而会话 id 是短标识，
// 保留原值让 `ls .trellis/.runtime/sessions/` 直接可读。
func contextKeyFor(platformName, kind, value string) string {
	if alias, ok := contextKeyPlatformAliases[platformName]; ok {
		platformName = alias
	}
	if kind == "transcript" {
		return platformName + "_transcript_" + HashValue(value)
	}
	if safe := SanitizeKey(value); safe != "" {
		return platformName + "_" + safe
	}
	return platformName + "_" + HashValue(value)
}

// =============================================================================
// 上下文键解析
// =============================================================================

// ResolveOptions 是一次身份解析的全部输入。
type ResolveOptions struct {
	// ContextKeyOverride 直接指定会话标识，跳过全部推断。
	//
	// 它是「调用方已经知道身份」的那条路径（扩展侧传入、看板按会话查）。
	// 有它时不做任何环境或票据查找——不是优化，而是正确性：
	// 一个已经明确的身份不该被环境里碰巧存在的变量覆盖。
	ContextKeyOverride string
	// PlatformInput 是平台的钩子载荷（可为 nil）。
	PlatformInput map[string]any
	// Platform 是显式平台名（优先级最高）。
	Platform string
	// Env 允许注入环境（测试用）；nil 时读进程环境。
	Env func(string) string
	// Cwd 是当前工作目录；空则取 os.Getwd。仅 shell 票据路径需要。
	Cwd string
	// AllowEnvironmentContext 为 false 时禁用环境变量与票据两条通道，
	// 只认显式传入。子代理上下文注入会用这个模式。
	AllowEnvironmentContext bool
	// AllowSingleSessionFallback 开启「只有一个会话文件就认领它」的退化路径。
	//
	// 默认必须为 false。开启它意味着在多窗口并行时可能认领别人的任务，
	// 上游用 #549 / #608 / #511 / #415 四个缺陷证明了这一点。
	AllowSingleSessionFallback bool
	// TicketCommand 是当前正在执行的 task 子命令（start / current / finish）。
	// 为空时不做票据查找。
	TicketCommand string
	// TicketTaskRef 是 `task start <ref>` 里的 ref，用于票据参数匹配。
	TicketTaskRef string
}

func (o ResolveOptions) env() func(string) string {
	if o.Env != nil {
		return o.Env
	}
	return os.Getenv
}

// ResolveContextKeyFull 解析当前会话标识，失败时返回空串。
//
// 顺序（对齐上游）：
//
//  1. TRELLIS_CONTEXT_ID                —— 显式覆盖，最可靠
//  2. 载荷里的 session_id                —— 宿主直接给出
//  3. 载荷里的 conversation_id
//  4. 载荷里的 transcript_path
//  5. 平台原生环境变量                    —— 尽力而为的适配层
//  6. shell 票据                        —— 钩子留给紧随其后的命令
//
// 票据排在最后是有意的：一个真的把身份导出到 shell 的平台，应当压过
// 一张可能已经过期的票据。
func ResolveContextKeyFull(o ResolveOptions) string {
	if k := SanitizeKey(o.ContextKeyOverride); k != "" {
		return k
	}
	env := o.env()

	if o.AllowEnvironmentContext {
		if v := strings.TrimSpace(env(EnvContextID)); v != "" {
			if k := SanitizeKey(v); k != "" {
				return k
			}
			return HashValue(v)
		}
	}

	data := o.PlatformInput
	var platformName string
	if data != nil || strings.TrimSpace(o.Platform) != "" {
		platformName = detectPlatform(data, o.Platform)
	} else {
		platformName = "session"
	}

	if data != nil {
		base := platformName
		if base == "" {
			base = "session"
		}
		if v := lookupString(data, sessionKeys); v != "" {
			return contextKeyFor(base, "session", v)
		}
		if v := lookupString(data, conversationKeys); v != "" {
			return contextKeyFor(base, "conversation", v)
		}
		if v := lookupString(data, transcriptKeys); v != "" {
			return contextKeyFor(base, "transcript", v)
		}
	}

	if o.AllowEnvironmentContext {
		if k := lookupEnvContextKey(env, platformName); k != "" {
			return k
		}
		if k := lookupShellTicketContextKey(o); k != "" {
			return k
		}
	}
	return ""
}

// iterEnvKeys 把一张环境变量表收窄到某个平台，或原样返回。
//
// 只有环境阶段的平台名可能带别名（"claude-code" → "claude"）；表里的
// 名字是规范名。平台在表里没有条目时返回空——**这是正常情况不是错误**：
// 没有可靠变量名的平台本就该缺席。
func iterEnvKeys(table envKeyTable, platformName string) envKeyTable {
	if platformName == "" {
		return table
	}
	var out envKeyTable
	for _, e := range table {
		if e.Platform == platformName {
			out = append(out, e)
		}
	}
	return out
}

// envPlatformName 把 env 阶段的平台名归一；"session" 与空都表示「无平台限定」。
func envPlatformName(platformName string) string {
	if platformName == "" || platformName == "session" {
		return ""
	}
	if alias, ok := envPlatformAliases[platformName]; ok {
		return alias
	}
	return platformName
}

// lookupEnvContextKey 依次在会话 / 对话 / transcript 三张表里找环境变量。
//
// 注意上下文键用的是**表里的平台名**（`e.Platform`），不是传入的平台名：
// ZCode 的场景下平台名是 zcode，而变量名是 Claude 的，若用传入名会得到
// `zcode_<id>`，与钩子写下的 `claude_<id>` 对不上。
func lookupEnvContextKey(env func(string) string, platformName string) string {
	scoped := envPlatformName(platformName)

	for _, e := range iterEnvKeys(envSessionKeys, scoped) {
		for _, k := range e.Keys {
			if v := strings.TrimSpace(env(k)); v != "" {
				return contextKeyFor(e.Platform, "session", v)
			}
		}
	}
	for _, e := range iterEnvKeys(envConversationKeys, scoped) {
		for _, k := range e.Keys {
			if v := strings.TrimSpace(env(k)); v != "" {
				return contextKeyFor(e.Platform, "conversation", v)
			}
		}
	}
	for _, e := range iterEnvKeys(envTranscriptKeys, scoped) {
		for _, k := range e.Keys {
			if v := strings.TrimSpace(env(k)); v != "" {
				return contextKeyFor(e.Platform, "transcript", v)
			}
		}
	}
	return ""
}

// =============================================================================
// Shell 票据
// =============================================================================

// ShellTicketDirs 返回票据目录（现行 + 旧版）。
func ShellTicketDirs(repoRoot string) []string {
	runtimeDir := filepath.Join(repoRoot, DirWorkflow, DirRuntime)
	return []string{
		filepath.Join(runtimeDir, ShellTicketDirName),
		filepath.Join(runtimeDir, ShellTicketLegacyDirName),
	}
}

// shellTicket 是票据的磁盘结构。
type shellTicket struct {
	contextKey string
	cwd        string
	fresh      bool
	subs       []ticketSubcommand
}

type ticketSubcommand struct {
	name    string
	taskRef string
}

// lookupShellTicketContextKey 从一张短命票据里解析会话身份。
//
// 这个机制存在的理由是实测结论：**没有任何被调研的平台会把会话 id
// 导出到 shell 子进程**，但每一个支持钩子的平台都会把它交给钩子。于是
// 紧邻 shell 命令之前触发的那次钩子写一张票据，命令侧再读回来。
//
// 一张票据只有在「新鲜 + 属于本仓库 + 匹配当前正在执行的 task 子命令」
// 三条同时成立时才算数；而且必须**恰好只有一个**匹配的上下文键。
// 两个并行窗口因此会一起退化，而不是其中一个继承另一个的指针。
func lookupShellTicketContextKey(o ResolveOptions) string {
	if o.TicketCommand == "" || !TaskSessionCommands[o.TicketCommand] {
		return ""
	}
	cwd := o.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	root := FindRepoRoot(cwd)
	if root == "" {
		return ""
	}
	// 找得到 repo 但目录里没有 .trellis/ 时 FindRepoRoot 会返回起点，
	// 那种情况下票据目录不会存在，下面的 ReadDir 自然返回空。
	now := float64(time.Now().UnixNano()) / 1e9

	candidates := map[string]struct{}{}
	for _, dir := range ShellTicketDirs(root) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			if key := matchingTicketContextKey(filepath.Join(dir, e.Name()), root, now, o); key != "" {
				candidates[key] = struct{}{}
			}
		}
	}
	if len(candidates) != 1 {
		return ""
	}
	for k := range candidates {
		return k
	}
	return ""
}

// matchingTicketContextKey 判定一张票据是否可用，可用时返回它的上下文键。
//
// 票据上的 `platform` 字段只是调试信息，**不参与判定**：上游在这里
// 栽过——按平台过滤让这个桥接对除 Cursor 之外的所有平台都不可见。
func matchingTicketContextKey(path, repoRoot string, now float64, o ResolveOptions) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil {
		return ""
	}

	// 过期即删。过期判定有两个来源：显式的 expires_at_epoch，
	// 以及 created_at_epoch + TTL。前者更明确，优先。
	expired := false
	if exp, ok := numValue(data[keyExpiresAt]); ok && exp < now {
		expired = true
	} else if created, ok2 := numValue(data[keyCreatedAt]); ok2 {
		if now-created > ShellTicketTTLSeconds {
			expired = true
		}
	}
	if expired {
		_ = os.Remove(path)
		return ""
	}

	// cwd 落在仓库外 → 拒绝。cwd 缺失视为通过（老票据没有这个字段）。
	if cwd := stringValue(data[keyCwd]); cwd != "" {
		if !pathWithin(cwd, repoRoot) {
			return ""
		}
	}

	if !ticketMatchesArgs(data, repoRoot, o) {
		return ""
	}
	return stringValue(data[keyContextKey])
}

func numValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func pathWithin(path, root string) bool {
	p, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if r, err2 := filepath.EvalSymlinks(p); err2 == nil {
		p = r
	}
	r, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	if rr, err2 := filepath.EvalSymlinks(r); err2 == nil {
		r = rr
	}
	return within(p, r)
}

// ticketMatchesArgs 判定票据是否为「当前正在执行的这条命令」而写。
//
// 上游读 `sys.argv` 做这件事；本实现把命令名与任务引用放进解析选项，
// 语义相同但可测：`task start <ref>` 还要求 ref 指向同一个目录，
// 因为「票据是为 start A 写的」不能用来满足 `start B`。
func ticketMatchesArgs(data map[string]any, repoRoot string, o ResolveOptions) bool {
	subs := data[keySubcommands]
	list, ok := subs.([]any)
	if !ok {
		return false
	}
	want := o.TicketCommand
	for _, item := range list {
		m := asDict(item)
		if m == nil {
			continue
		}
		if stringValue(m["name"]) != want {
			continue
		}
		if want != "start" {
			return true
		}
		return taskRefsMatch(stringValue(m["task_ref"]), o.TicketTaskRef, repoRoot)
	}
	return false
}

// taskRefsMatch 比较两个任务引用是否指向同一个目录。
//
// 先尝试路径比较（能吸收 `./` 与符号链接差异），失败再退化为字符串比较
// ——rename 场景下会有一侧不存在，路径解析不出来。
func taskRefsMatch(left, right, repoRoot string) bool {
	if left == "" || right == "" {
		return false
	}
	lp, lerr := ResolveTaskRef(left, repoRoot)
	rp, rerr := ResolveTaskRef(right, repoRoot)
	if lerr == nil && rerr == nil {
		return sameFileish(lp, rp)
	}
	return NormalizeTaskRef(left) == NormalizeTaskRef(right)
}

func sameFileish(a, b string) bool {
	if a == b {
		return true
	}
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	if ea == nil && eb == nil {
		return ra == rb
	}
	return false
}

// =============================================================================
// 任务引用规范化
// =============================================================================

// CanonicalTaskRef 把任务引用规范成仓库内相对 POSIX 路径。
//
// 与 RelativeTaskRef 的区别是**要求目录真实存在**：它要经过文件系统解析，
// 因此一个已被移走的目录会返回错误。这正是我们想要的——会话指针里存的
// 必须是当前有效的引用；存储一个指向已消失目录的绝对路径，就是让那个
// 坏指针在之后的每一轮里被重放。
func CanonicalTaskRef(taskRef, repoRoot string) (string, error) {
	norm := NormalizeTaskRef(taskRef)
	if norm == "" {
		return "", fmt.Errorf("任务引用为空")
	}
	full, err := ResolveTaskRef(norm, repoRoot)
	if err != nil {
		return "", err
	}
	if info, serr := os.Stat(full); serr != nil || !info.IsDir() {
		return "", fmt.Errorf("任务目录不存在: %s", taskRef)
	}
	rel, err := relWithin(full, repoRoot)
	if err != nil {
		// ResolveTaskRef 已经拒绝了一切越界引用，理论上到不了这里。
		// 到了也不能退化成绝对路径——那条退化路径正是「越界引用写进
		// 会话指针」的成因。
		return "", err
	}
	return rel, nil
}

// RelativeTaskRef 返回仓库内相对 POSIX 引用；**不要求路径存在**。
//
// rename 需要同时命名移动的两侧，而其中一侧必然已经不存在。
func RelativeTaskRef(taskRef, repoRoot string) string {
	norm := NormalizeTaskRef(taskRef)
	if norm == "" {
		return ""
	}
	if !filepath.IsAbs(norm) {
		return norm
	}
	if rel, err := relWithin(norm, repoRoot); err == nil {
		return rel
	}
	// `.trellis` 是指向外部的符号链接时，它的真实位置是第二个合理基准；
	// 落在两个基准之外的引用一律拒绝，而不是存成绝对路径。
	workflowReal := WorkflowDir(repoRoot)
	if w, err := filepath.EvalSymlinks(workflowReal); err == nil {
		workflowReal = w
	}
	resolved := norm
	if r, err := filepath.EvalSymlinks(norm); err == nil {
		resolved = r
	}
	rel, err := filepath.Rel(workflowReal, resolved)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(filepath.Join(DirWorkflow, rel))
}

// relWithin 求 path 相对 root 的 POSIX 相对路径，越界报错。
func relWithin(path, root string) (string, error) {
	resolved := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		resolved = r
	}
	realRoot := root
	if r, err := filepath.EvalSymlinks(root); err == nil {
		realRoot = r
	}
	if !within(resolved, realRoot) {
		return "", fmt.Errorf("路径逃出了仓库范围: %s", path)
	}
	rel, err := filepath.Rel(realRoot, resolved)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// =============================================================================
// 会话文件
// =============================================================================

// SessionPath 返回会话文件路径。
func SessionPath(repoRoot, contextKey string) string {
	return filepath.Join(SessionsDir(repoRoot), contextKey+".json")
}

// readSessionRaw 容错读取会话文件；非对象一律当成空。
func readSessionRaw(path string) map[string]any {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil {
		return nil
	}
	return data
}

// writeSessionRaw 原子写入会话文件。
//
// 必须走 temp+rename：直接截断写入时，一次崩溃会留下一个「读起来像
// 没有活跃任务」的半截文件——而它实际上是「任务丢了」。
func writeSessionRaw(path string, data map[string]any) bool {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return false
	}
	// 会话文件也归宿主换行那一组：
	// 内容是 `json.dumps(..., indent=2, ensure_ascii=False)` 再补一个换行。
	return WriteTextHostNewline(path, string(raw)+"\n", 0o644) == nil
}

// sessionMetadata 生成会话文件的元信息字段。
func sessionMetadata(o ResolveOptions, contextKey string) map[string]any {
	data := o.PlatformInput
	if data == nil {
		data = map[string]any{}
	}
	platformName := detectPlatform(data, o.Platform)
	if platformName == "session" && contextKey != "" {
		prefix := contextKey
		if i := strings.Index(contextKey, "_"); i >= 0 {
			prefix = contextKey[:i]
		}
		if knownPlatforms[prefix] {
			platformName = prefix
		}
	}
	meta := map[string]any{
		keyPlatform:   platformName,
		keyLastSeenAt: utcNow(),
	}
	for _, group := range [][]string{sessionKeys, conversationKeys, transcriptKeys} {
		for _, k := range group {
			if v := lookupString(data, []string{k}); v != "" {
				meta[k] = v
			}
		}
	}
	return meta
}

// SetActiveTask 把任务绑定到当前会话。
//
// 绑定必须显式：拿不到会话身份就返回错误，绝不回退到「推断」。
func SetActiveTask(repoRoot, taskRef string, o ResolveOptions) error {
	canonical, err := CanonicalTaskRef(taskRef, repoRoot)
	if err != nil {
		return err
	}
	if !o.AllowEnvironmentContext && !hasExplicitIdentity(o) {
		return errNoSessionIdentity
	}
	contextKey := ResolveContextKeyFull(o)
	if contextKey == "" {
		return errNoSessionIdentity
	}

	path := SessionPath(repoRoot, contextKey)
	ctx := readSessionRaw(path)
	if ctx == nil {
		ctx = map[string]any{}
	}
	for k, v := range sessionMetadata(o, contextKey) {
		ctx[k] = v
	}
	ctx[keyCurrentTask] = canonical
	if _, ok := ctx[keyCurrentRun]; !ok {
		ctx[keyCurrentRun] = nil
	}
	if !writeSessionRaw(path, ctx) {
		return fmt.Errorf("写入会话文件失败: %s", path)
	}
	return nil
}

// hasExplicitIdentity 报告调用方是否显式给出了会话身份。
//
// 显式 contextKey 本身就是身份：CLI 侧已经按三通道解析完成（--context-key /
// TRELLIS_CONTEXT_ID / 票据，见 ResolveSessionFor），经 IPC 原样传入。守卫
// 此前只认 Platform/PlatformInput，裸终端按错误提示设了 TRELLIS_CONTEXT_ID
// 仍被拒——提示与行为自相矛盾，也与 §5「会话身份三通道」的第一、二通道
// 相悖。守卫要拦的是「什么显式输入都没有、想靠推断蒙混」的调用，不是
// 已经拿到键的调用。
func hasExplicitIdentity(o ResolveOptions) bool {
	if strings.TrimSpace(o.ContextKeyOverride) != "" {
		return true
	}
	return strings.TrimSpace(o.Platform) != "" || o.PlatformInput != nil
}

// errNoSessionIdentity 是没有会话身份时的统一错误。
var errNoSessionIdentity = fmt.Errorf("无法确定会话身份，无法绑定活跃任务。\n" +
	"  会话身份来自：扩展侧显式传入 / " + EnvContextID + " / 平台原生会话环境变量。\n" +
	"  这里不做推断：没有身份就没有活跃任务——" +
	"「会话目录里只有一个文件，那它就是活跃的」会产生跨窗口误认领。")

// ErrNoSessionIdentity 供调用方判定错误类别。
func ErrNoSessionIdentity() error { return errNoSessionIdentity }

// ClearActiveTask 通过删除会话文件清空活跃任务（不改任务状态）。
func ClearActiveTask(repoRoot string, o ResolveOptions) {
	contextKey := ResolveContextKeyFull(o)
	if contextKey == "" {
		return
	}
	path := SessionPath(repoRoot, contextKey)
	if _, err := os.Stat(path); err == nil {
		_ = os.Remove(path)
	}
}

// ClearTaskFromSessions 删除所有指向该任务的会话文件，返回删除数量。
//
// 是**删除文件**而不是清掉文件里的键：会话文件的存在本身就是「这个会话
// 还有个活跃任务」的载体，留一个空壳只会让 `current` 的输出更难解释。
func ClearTaskFromSessions(repoRoot, taskRef string) int {
	target, err := CanonicalTaskRef(taskRef, repoRoot)
	if err != nil {
		target = NormalizeTaskRef(taskRef)
	}
	if target == "" {
		return 0
	}
	dir := SessionsDir(repoRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	cleared := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		ctx := readSessionRaw(path)
		if ctx == nil {
			continue
		}
		current := stringValue(ctx[keyCurrentTask])
		if current == "" {
			continue
		}
		currentRef, cerr := CanonicalTaskRef(current, repoRoot)
		if cerr != nil {
			currentRef = NormalizeTaskRef(current)
		}
		if currentRef != target {
			continue
		}
		if err := os.Remove(path); err == nil {
			cleared++
		}
	}
	return cleared
}

// RepointTaskInSessions 把指向旧路径的会话指针改指到新路径。
//
// rename 是唯一一个任务「换个名字继续活着」的生命周期步骤，所以这里
// 不能像 archive 那样清指针——用户会静默失去活跃任务，还得重新 start
// 一次才能恢复上下文注入。改指保持了会话在重命名前后都有效。
func RepointTaskInSessions(repoRoot, oldRef, newRef string) int {
	// 这里**不能**用 CanonicalTaskRef：调用方是在目录已经移走之后才来
	// 改指针的，而 canonical 化要求目录存在——它会恰好在我们最需要的那
	// 个引用上返回错误。
	target := RelativeTaskRef(oldRef, repoRoot)
	replacement := RelativeTaskRef(newRef, repoRoot)
	if target == "" || replacement == "" {
		return 0
	}
	dir := SessionsDir(repoRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	moved := 0
	for _, name := range names {
		path := filepath.Join(dir, name)
		ctx := readSessionRaw(path)
		if ctx == nil {
			continue
		}
		current := stringValue(ctx[keyCurrentTask])
		if current == "" {
			continue
		}
		currentRef, cerr := CanonicalTaskRef(current, repoRoot)
		if cerr != nil {
			currentRef = RelativeTaskRef(current, repoRoot)
		}
		if currentRef != target {
			continue
		}
		ctx[keyCurrentTask] = replacement
		if writeSessionRaw(path, ctx) {
			moved++
		}
	}
	return moved
}

// =============================================================================
// 活跃任务解析
// =============================================================================

// ErrNoTaskRecord 表示会话指针存在但任务记录读不出来（task_error）。
var ErrNoTaskRecord = fmt.Errorf("活跃任务记录不可读")

// ResolveActiveTaskFull 解析活跃任务——**只从会话运行时状态解析**。
//
// 若上下文键解析失败，返回 SourceNone，而不是从会话文件数量去推断
// 归属（那正是 #549 / #608 / #511 / #415 的成因）。
//
// stale 的会话任务会**照原样返回并标记 stale**，不会退化成「没有任务」：
// 这两种状态对用户意味着完全不同的动作——前者要修指针，后者要建任务。
func ResolveActiveTaskFull(repoRoot string, o ResolveOptions) ActiveTask {
	contextKey := ResolveContextKeyFull(o)
	if contextKey != "" {
		ctx := readSessionRaw(SessionPath(repoRoot, contextKey))
		if ctx != nil {
			if a := activeFromRef(stringValue(ctx[keyCurrentTask]), repoRoot, SourceSession, contextKey); a != nil {
				a.StatusHint = taskStatusHint(*a, repoRoot)
				return *a
			}
		}
	}
	return ActiveTask{Source: SourceNone, ContextKey: contextKey}
}

// activeFromRef 由引用构造 ActiveTask；引用为空时返回 nil。
func activeFromRef(taskRef, repoRoot, sourceType, contextKey string) *ActiveTask {
	if taskRef == "" {
		return nil
	}
	resolved, err := ResolveTaskRef(taskRef, repoRoot)
	stale := err != nil
	if !stale {
		if info, serr := os.Stat(resolved); serr != nil || !info.IsDir() {
			stale = true
		}
	}
	return &ActiveTask{
		TaskRef:    NormalizeTaskRef(taskRef),
		Source:     sourceType,
		ContextKey: contextKey,
		Stale:      stale,
	}
}

// taskStatusHint 读出任务自身声明的状态。
//
// 返回空串有三种含义，且都指向同一个动作「去修 task.json」：
// 文件不存在、JSON 非法、status 缺失或为空。调用方据此走 task_error
// 面包屑，而不是把它误报成「没有任务」。
func taskStatusHint(a ActiveTask, repoRoot string) string {
	if a.Stale || a.TaskRef == "" {
		return ""
	}
	abs, err := ResolveTaskRef(a.TaskRef, repoRoot)
	if err != nil {
		return ""
	}
	t, err := LoadTask(abs)
	if err != nil || t == nil {
		return ""
	}
	return strings.TrimSpace(t.Status)
}

// ResolveActiveTask 按一个已知的会话标识解析活跃任务。
//
// 「已知标识」是调用方最常见的形态：钩子已经把身份解析过一次，看板按
// 会话名精确查询，测试直接指定。所以这里走 ContextKeyOverride，
// 不再做二次推断——一个已经明确的身份不该被环境里碰巧存在的变量覆盖。
func ResolveActiveTask(repoRoot, contextKey string) ActiveTask {
	return ResolveActiveTaskFull(repoRoot, ResolveOptions{
		ContextKeyOverride:      contextKey,
		AllowEnvironmentContext: false,
	})
}

// ContextKeyParams 是解析会话标识的输入（简版入口）。
type ContextKeyParams struct {
	// Explicit 由扩展侧直接给出（最可靠，优先使用）
	Explicit string
	// Platform 是平台标识，如 "pi" / "claude" / "codex"
	Platform string
	// Env 允许注入自定义环境（测试用）；为 nil 时读进程环境
	Env func(string) string
}

// ResolveContextKey 是 ResolveContextKeyFull 的便捷包装。
func ResolveContextKey(p ContextKeyParams) string {
	return ResolveContextKeyFull(ResolveOptions{
		ContextKeyOverride: p.Explicit,
		Platform:           p.Platform,
		Env:                p.Env,
		// 便捷包装保持「不查票据」：票据需要命令名与任务引用才成立，
		// 没有这两样时查找只会白白读一遍目录。
		AllowEnvironmentContext: true,
	})
}

// ListSessions 列出所有会话文件，供看板展示。
func ListSessions(repoRoot string) []map[string]any {
	entries, err := os.ReadDir(SessionsDir(repoRoot))
	if err != nil {
		return nil
	}
	var out []map[string]any
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		key := strings.TrimSuffix(e.Name(), ".json")
		ctx := readSessionRaw(filepath.Join(SessionsDir(repoRoot), e.Name()))
		out = append(out, map[string]any{
			"contextKey": key,
			"platform":   stringValue(ctx[keyPlatform]),
			"taskRef":    NormalizeTaskRef(stringValue(ctx[keyCurrentTask])),
			"lastSeenAt": stringValue(ctx[keyLastSeenAt]),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return fmt.Sprint(out[i]["lastSeenAt"]) > fmt.Sprint(out[j]["lastSeenAt"])
	})
	return out
}

// utcNow 返回秒精度 UTC 时间戳，格式与上游一致。
func utcNow() string {
	return time.Now().UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
}
