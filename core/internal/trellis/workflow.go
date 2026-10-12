package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 本文件解析 `.specrune/workflow.md`，并把「实时任务状态」映射成
// 逐轮面包屑。上游的设计是：workflow.md 是**唯一**真值来源，
// 脚本只做解析，不在代码里内置任何状态文案的兜底字典。
// 本实现沿用这一点。

var (
	// 平台标记：`[A, B, C]` / `[/A, B, C]`
	platformMarkerRe = regexp.MustCompile(`^\[(/?)([A-Za-z][^\[\]]*)\]\s*$`)
	// 步骤标题：`#### 1.0 Title`
	stepHeadingRe = regexp.MustCompile(`^####\s+(\d+\.\d+)\b.*$`)
	// 带 `[required]` 标记的步骤标题。标记只在标题里（native 把它包在反引号里、
	// tdd 裸写），所以判据是 `[required` 这个前缀而不是整个标记字面量。
	requiredStepRe = regexp.MustCompile(`(?m)^####\s+(\d+)\.(\d+)\b[^\n]*\[required\b`)
	// 面包屑块正文里对步骤的引用。捕获组 1 取的是 `step`/`steps` 之后的**整串**
	// 编号（由 `citesStep` 解析），不是只取第一个——
	//
	// 三种写法都必须认，否则这条检查会自己制造假缺陷（把已被引用的必做步判成
	// 「无人引用」）：
	//
	//   - `Step 2.1`             单点
	//   - `steps 2.1 and 2.2`    并列。**native 的 `in_progress-inline` 块就是这么
	//     写的**（`workflow.md:182`），且它是小写 `steps`
	//   - `Steps 2.1-2.3`        区间。tdd 的 `in_progress` 块用这个
	//
	// 「只匹配第一个编号」的写法会让并列的第二项漏掉，而 native 的 base
	// `in_progress` 块恰好单独提了 `Step 2.2` 兜住了它——**偶然耦合**：两份模板
	// 都绿，但只要有人删掉 base 块那句，inline 块立刻变成假缺陷。
	//
	// 后接的分隔符集合必须与 `stepChainSplitRe` 的**并列**分隔符一致：捕获组
	// 装不下的写法，切分时也无从谈起（只加一边会让 `Steps 2.1 then 2.2` 这类
	// 悄悄只认第一项）。
	// 连字符一并接受 `–` / `—`：真打不出 ASCII 连字符时人不该为此绕开。
	stepRefRe = regexp.MustCompile(`(?i)\bsteps?\s+(\d+\.\d+(?:\s*(?:[-–—]|,|&|\band\b|\bthen\b|\bto\b|\bthrough\b)\s*\d+\.\d+)*)`)
	// 引用串里的**并列**分隔符。区间分隔符不在此列——`2.1-2.3` 是一个区间，
	// 必须整体进 `stepRangeRe`，被切成两半就丢了「端点之间全覆盖」的语义。
	stepChainSplitRe = regexp.MustCompile(`(?i)\s*(?:,|&|\band\b|\bthen\b)\s*`)
	// 引用串里的一个区间项：连字符族 + to/through。**不**在这里判断两端阶段号
	// 是否一致——它只是形状匹配，「同阶段才插值」是 `rangeCites` 的判据。
	stepRangeRe = regexp.MustCompile(`^(\d+)\.(\d+)\s*(?:[-–—]|\bto\b|\bthrough\b)\s*(\d+)\.(\d+)$`)
	// 面包屑标签块：`[workflow-state:STATUS]` ... `[/workflow-state:STATUS]`
	//
	// 上游用的是 Python 的 `\1` 反向引用，而 Go 的 regexp 是 RE2——
	// **不支持反向引用**。这里改成把闭合标签名也捕获下来，再在代码里
	// 比较两者是否相等。语义完全一致（仍然只认正确配对的块），
	// 只是把「配对校验」从正则引擎挪到了调用方。
	stateBlockRe = regexp.MustCompile(`(?s)\[workflow-state:([A-Za-z0-9_-]+)\]\s*\n(.*?)\n\s*\[/workflow-state:([A-Za-z0-9_-]+)\]`)
)

// stateBlock 是一个配对正确的面包屑块。
type stateBlock struct {
	Name string
	Body string
	// Start/End 是块在**被搜索的那段文本**里的字节区间，供剥离使用。
	Start int
	End   int
}

// findStateBlocks 在任意一段文本里找出配对正确的面包屑块。
//
// 对不上的块（开闭标签名不一致）会被跳过，而不是当成一个「名字取开标签」
// 的块——上游的反向引用就是这个语义，放宽会让一个手滑写错的闭合标签
// 静默生效，而这恰恰是 workflow.md 最需要被指出来的一类错误。
func findStateBlocks(text string) []stateBlock {
	matches := stateBlockRe.FindAllStringSubmatchIndex(text, -1)
	var out []stateBlock
	for _, m := range matches {
		open := text[m[2]:m[3]]
		closing := text[m[6]:m[7]]
		if open != closing {
			continue
		}
		out = append(out, stateBlock{
			Name:  open,
			Body:  text[m[4]:m[5]],
			Start: m[0],
			End:   m[1],
		})
	}
	return out
}

// stripStateBlocks 去掉文本里全部配对正确的面包屑块。
func stripStateBlocks(text string) string {
	blocks := findStateBlocks(text)
	if len(blocks) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, blk := range blocks {
		b.WriteString(text[last:blk.Start])
		last = blk.End
	}
	b.WriteString(text[last:])
	return b.String()
}

// Workflow 是 workflow.md 的解析视图。
type Workflow struct {
	Path string
	Text string
}

// LoadWorkflow 读取 workflow.md。
func LoadWorkflow(repoRoot string) (*Workflow, error) {
	path := filepath.Join(WorkflowDir(repoRoot), FileWorkflowMD)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &Workflow{Path: path, Text: string(raw)}, nil
}

// PhaseIndex 返回 `## Phase Index` 到 `## Phase 1: Plan` 之间的摘要。
//
// 面包屑标签块会被剥离：它们由逐轮钩子单独消费，
// 混进会话启动的上下文里只会造成重复。
func (w *Workflow) PhaseIndex() string {
	lines := strings.Split(w.Text, "\n")
	start, end := -1, -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if start < 0 && trimmed == "## Phase Index" {
			start = i
			continue
		}
		if start >= 0 && trimmed == "## Phase 1: Plan" {
			end = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	if end < 0 {
		end = len(lines)
	}
	section := strings.Join(lines[start:end], "\n")
	section = stripStateBlocks(section)
	return strings.TrimRight(section, "\n") + "\n"
}

// Step 返回 `#### X.X` 标题及其正文。
//
// 正文结束于下一个 `####` / `##` / 行首 `---`。
func (w *Workflow) Step(stepID string) string {
	lines := strings.Split(w.Text, "\n")
	start := -1
	for i, line := range lines {
		if m := stepHeadingRe.FindStringSubmatch(line); m != nil && m[1] == stepID {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for j := start + 1; j < len(lines); j++ {
		line := lines[j]
		if strings.HasPrefix(line, "#### ") || strings.HasPrefix(line, "## ") {
			end = j
			break
		}
		if strings.TrimSpace(line) == "---" {
			end = j
			break
		}
	}
	return strings.TrimRight(strings.Join(lines[start:end], "\n"), "\n") + "\n"
}

// StateBlockText 返回某个 `[workflow-state:STATUS]` 块的正文。
//
// workflow.md 里找不到对应块时返回空串，调用方降级为通用提示——
// 上游刻意让这个降级「可见」，这样用户会发现并修好 workflow.md，
// 而不是被钩子悄悄掩盖。
func (w *Workflow) StateBlockText(status string) string {
	for _, blk := range findStateBlocks(w.Text) {
		if blk.Name == status {
			return strings.TrimSpace(blk.Body)
		}
	}
	return ""
}

// AvailableStates 列出 workflow.md 里定义的全部面包屑状态。
func (w *Workflow) AvailableStates() []string {
	seen := map[string]struct{}{}
	var out []string
	for _, blk := range findStateBlocks(w.Text) {
		if _, ok := seen[blk.Name]; ok {
			continue
		}
		seen[blk.Name] = struct{}{}
		out = append(out, blk.Name)
	}
	return out
}

// FilterPlatform 过滤平台标记块，只保留包含指定平台的块。
//
// 标记行本身从输出里去掉。这一步是上游 22 平台共用一份 workflow.md
// 的关键：每份 workflow.md 里同一件事对不同平台写法不同，靠标记块切分。
func FilterPlatform(content, platform string) string {
	lines := strings.Split(content, "\n")
	var out []string
	inBlock, keep := false, false

	for _, line := range lines {
		m := platformMarkerRe.FindStringSubmatch(line)
		if m != nil {
			if m[1] == "/" {
				inBlock, keep = false, false
			} else {
				inBlock = true
				keep = platformMatches(platform, splitPlatformNames(m[2]))
			}
			continue
		}
		if inBlock {
			if keep {
				out = append(out, line)
			}
			continue
		}
		out = append(out, line)
	}

	// 折叠因丢弃标记块而产生的连续空行
	var collapsed []string
	blankRun := 0
	for _, line := range out {
		if strings.TrimSpace(line) == "" {
			blankRun++
			if blankRun <= 2 {
				collapsed = append(collapsed, line)
			}
			continue
		}
		blankRun = 0
		collapsed = append(collapsed, line)
	}
	return strings.TrimRight(strings.Join(collapsed, "\n"), "\n") + "\n"
}

func splitPlatformNames(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// platformMatches 做大小写与分隔符不敏感的匹配。
//
// 上游在这里栽过：platform 的 id 与它在标记里的标签不一致时，
// 过滤会**静默返回空章节**——四个平台就这么上线过。所以本实现
// 额外维护一张 id→标签 的映射表。
func platformMatches(platform string, names []string) bool {
	needle := normalizePlatform(platform)
	if needle == "" {
		return false
	}
	for _, name := range names {
		if needle == normalizePlatform(name) {
			return true
		}
	}
	return false
}

func normalizePlatform(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer("-", "", "_", "", " ", "")
	return replacer.Replace(s)
}

// platformMarkerLabels 处理 id 与标签不一致的平台。
var platformMarkerLabels = map[string]string{
	"claude": "Claude Code",
	"kimi":   "Kimi Code",
	"omp":    "Oh My Pi",
	"dsh":    "DeepSeek Harness",
}

// ResolveEffectivePlatform 把平台 id 映射成 workflow.md 标记里使用的名字。
//
// codex 需要按 dispatch_mode 区分子代理与内联两种形态——两者的
// 工作流步骤完全不同，混用会让 AI 在错误的模式里执行。
func ResolveEffectivePlatform(platform string, cfg *Config) string {
	key := strings.ToLower(strings.TrimSpace(platform))
	if label, ok := platformMarkerLabels[key]; ok {
		return label
	}
	if key == "codex" {
		if cfg.CodexDispatchMode() == "auto" {
			return "codex-sub-agent"
		}
		return "codex-inline"
	}
	return platform
}

// DerivedStatuses 是推导出来（而非 task.json 声明）的面包屑状态。
const (
	// StatusNoTask 表示没有活跃任务。
	StatusNoTask = "no_task"
	// StatusTaskError 表示会话指针存在，但任务记录读不出来。
	//
	// 它与 StatusNoTask 必须分开：前者要去修 task.json，后者要去建任务。
	// 上游在这一点上专门修过一个缺陷——把「任务坏了」报成「没有任务」，
	// 于是 AI 高高兴兴地去建了第二个任务，而坏掉的那个永远没人管。
	StatusTaskError = "task_error"
	// StatusDelegated 表示「本会话是子代理，且自己名下没有任务指针」（req:injection-runtime#workflow-state-consistency）。
	//
	// 它替代 no_task 出现在在岗子代理的面包屑上：no_task 的建任务引导对子代理
	// 是毒性引导——它受命实现的任务的会话指针确实存在，只是绑在主会话键下。
	// 推导见 DeriveWorkflowStatusForRole：role=subagent × 无指针 ⇒ delegated，
	// 有指针 ⇒ 现行为（子代理自己 start 了任务就如实显示），role 缺省不产生它。
	StatusDelegated = "delegated"
)

// RoleSubagent 是 workflow.state 的可选 role 参数取值（req:injection-runtime#workflow-state-decision）。
//
// 由宿主插件传入：插件经宿主持久化的 parentID 判定本会话是子代理。Go 拿不到
// 宿主的父子关系，插件是唯一知情者，所以它只传事实（与传 contextKey 同构，
// req:injection-chain#injection-pipeline-hard-constraints「TS 侧不含业务逻辑」），delegated 的语义在这里落地。
// 参数缺省 = 主会话，逐字节现行为（req:injection-runtime#opencode-rpc-injection/req:task-lifecycle#task-create-slug-required 语义锁定）。
const RoleSubagent = "subagent"

// StaleStatusPrefix 是「指针指向的目录已不存在」这类状态的公共前缀。
//
// 拼出来是 `stale_session` 这种形态，上游用它把「脏指针」与「没有任务」
// 在面包屑文本层面就区分开。
const StaleStatusPrefix = "stale_"

// DeriveWorkflowStatus 从活跃任务推导面包屑状态标识。
//
// 顺序与上游 `get_active_task` 一致，每一步都有明确的语义：
//
//	无指针            → no_task
//	指针存在但目录不在 → stale_<source>
//	任务记录读不出来   → task_error
//	其余              → 直接采用 task.json 里的 status
//
// 最后一步刻意不折进一个固定枚举：workflow.md 允许用户定义任意状态块
// （`blocked`、`in-review`…），把未知状态映射成 in_progress 会让用户
// 自定义的流程静默失效。
func DeriveWorkflowStatus(active ActiveTask) string {
	if active.TaskRef == "" {
		return StatusNoTask
	}
	if active.Stale {
		return StaleStatusPrefix + active.Source
	}
	if strings.TrimSpace(active.StatusHint) == "" {
		return StatusTaskError
	}
	return active.StatusHint
}

// DeriveWorkflowStatusForRole 在 DeriveWorkflowStatus 之上叠加「子代理角色」修正。
//
// role 来自宿主插件（见 RoleSubagent）。语义（req:injection-runtime#workflow-state-decision，design D2）：
//
//	subagent × 无指针            → delegated（替代 no_task——建任务引导到不了在岗子代理）
//	subagent × 有指针            → 现行为（子代理自己 start 了任务就如实显示，语义诚实）
//	subagent × 指针坏（stale/task_error）→ 现行为（指针存在，「去修」的指向不变）
//	role 缺省                    → 逐字节现行为（主会话路径零改动，req:injection-runtime#opencode-rpc-injection/req:task-lifecycle#task-create-slug-required 锁定）
//
// 只折 no_task 一档是有意的：其余每档的动作指引（修 task.json / 修指针 / 任务自身
// 状态）对子代理同样成立，替换它们反而会掩盖真实的坏状态。
func DeriveWorkflowStatusForRole(active ActiveTask, role string) string {
	status := DeriveWorkflowStatus(active)
	if role == RoleSubagent && status == StatusNoTask {
		return StatusDelegated
	}
	return status
}

// ResolveBreadcrumbKey 按平台与配置决定实际查哪个状态块。
//
// 只有 Codex 需要分叉：它的 `dispatch_mode: inline` 意味着主会话自己动手
// 改代码、不派子代理，因而流程步骤完全不同。分叉后落到 `<status>-inline`
// 块上；该块缺失时调用方会退回 `<status>`，所以用户没写 inline 变体
// 也不会拿到空面包屑。
func ResolveBreadcrumbKey(status, platform string, cfg *Config) string {
	if strings.EqualFold(strings.TrimSpace(platform), "codex") {
		if cfg != nil && cfg.CodexDispatchMode() == "inline" {
			return status + "-inline"
		}
	}
	return status
}

// genericBreadcrumbBody 是找不到对应状态块时的兜底。
//
// 上游刻意让这条降级「可见」：它不猜内容，也不静默跳过，而是明确告诉
// 模型去看 workflow.md——这样一个写坏的 workflow.md 会被用户发现并修好，
// 而不是被钩子悄悄掩盖。
const genericBreadcrumbBody = "Refer to workflow.md for current step."

// delegatedBreadcrumbBody 是 delegated 状态缺块时的内建兜底正文（req:injection-runtime#workflow-state-decision 硬约束）。
//
// 为什么 genericBreadcrumbBody 不够：用户 workflow.md 缺 `[workflow-state:delegated]`
// 块有三条命运（.template-hashes.json 机制，research/04 §4）——新装有、未改过
// update 后有、**改过永远没有**。第三类用户只有内建兜底能覆盖；而「Refer to
// workflow.md」对一个被禁止建任务的子代理零信息。兜底正文 = delegated 块正文
// 的浓缩版：角色宣告 + 禁生命周期操作 + 异常上报主会话。降级可见但不空洞，
// 与「上游刻意让降级可见」的哲学不冲突。
const delegatedBreadcrumbBody = "You are a subagent session: your task context arrives in the curated prompt, " +
	"not via a session pointer. Do not create, start, finish, or set the status of tasks - " +
	"report mismatches to the main session and continue your assigned work."

// DelegatedFallbackBreadcrumb 返回 delegated 的整块兜底面包屑。
//
// 用于 workflow.md 文件整体缺失的退化档：那档原本落纯状态标记
// `[workflow-state:delegated]`（context.go 的 localWorkflowState），对子代理同样
// 零信息，同样走内建兜底（req:injection-runtime#workflow-state-decision）。格式与 BuildBreadcrumb 的输出逐字对齐
// （delegated 无 TaskID，头部走 `Status:` 分支）。
func DelegatedFallbackBreadcrumb() string {
	return "<workflow-state>\nStatus: " + StatusDelegated + "\n" +
		delegatedBreadcrumbBody + "\n</workflow-state>"
}

// BreadcrumbInput 是构造一次面包屑所需的全部信息。
type BreadcrumbInput struct {
	// TaskID 是任务标识（task.json 的 id，缺失时用目录名）；
	// 无活跃任务时为空。
	TaskID string
	// Status 是原始状态（task.json 的 status，或推导出的 no_task / task_error）。
	Status string
	// Source 是来源标签；Codex 下会被省略（见下）。
	Source string
	// Platform 是平台标识。
	Platform string
}

// BuildBreadcrumb 生成逐轮注入的 `<workflow-state>` 块。
//
// 输出格式与上游逐字一致——它会被十来个平台的钩子写进 systemPrompt /
// additionalContext，任何一处多写的标记都是对模型上下文的污染：
//
//	<workflow-state>
//	Task: <id> (<status>)
//	<body>
//	</workflow-state>
//
// 无活跃任务时首行是 `Status: no_task` 而非 `Task: ...`——上游用这个差别
// 让模型一眼看出「本轮没有任务上下文」，而不是去猜一个空 id。
//
// 刻意**不加**哨兵注释：`<!-- trellis-hook-injected -->` 是子代理上下文
// 注入的约定（req:injection-chain#subagent-dispatch：扩展把哨兵置于编译产物之首），面包屑另加一份会让两处的存在性
// 判定互相干扰。观测需求由快照层满足，不改注入内容。
func BuildBreadcrumb(w *Workflow, in BreadcrumbInput, cfg *Config) (string, bool) {
	if w == nil {
		return "", false
	}
	key := ResolveBreadcrumbKey(in.Status, in.Platform, cfg)
	body := w.StateBlockText(key)
	if strings.TrimSpace(body) == "" && key != in.Status {
		// 没写 inline 变体时退回基础状态块。
		body = w.StateBlockText(in.Status)
	}
	if strings.TrimSpace(body) == "" {
		// delegated 的缺块兜底是专用正文而不是通用文案：delegated 的模板到达
		// 路径覆盖不了改过 workflow.md 的存量用户（req:injection-runtime#workflow-state-decision），这条内建兜底是
		// 他们唯一能拿到的角色宣告，不能落成对子代理零信息的「Refer to …」。
		if in.Status == StatusDelegated {
			body = delegatedBreadcrumbBody
		} else {
			body = genericBreadcrumbBody
		}
	}

	// 平台标记块（`[Claude Code, Cursor]`）在面包屑里也要切分：
	// 同一份 workflow.md 里，同一件事对不同平台的写法不同。
	if effective := ResolveEffectivePlatform(in.Platform, cfg); effective != "" {
		if filtered := strings.TrimSpace(FilterPlatform(body, effective)); filtered != "" {
			body = filtered
		}
	}

	// 块正文里的 `{task}` 是模板槽位，不是要交给模型看的字面量（req:breadcrumb-task-placeholder#breadcrumb-task-placeholder）。
	//
	// 放在 FilterPlatform 之后：平台标记块的分切按整行处理，先填值会让槽位在
	// 分切前就消失，这里统一在正文定稿后替换即可。
	//
	// 空 TaskID 时**保留槽位**而不是填空串：填空串会产出 `Active task: `
	// （尾部一个空格、读起来像渲染坏了），而本仓库的降级哲学是「刻意让降级可见、
	// 不猜内容、不静默跳过」——同 genericBreadcrumbBody 那条。留着 `{task}`
	// 让它自己显形，用户看得见「这个块的槽位没填上」并去修 workflow.md。
	// `no_task` / `delegated` 两块不含槽位，正常路径不会走到空 TaskID + 含槽位正文，
	// 但用户自定义 workflow.md 可以，故此处不假设该组合不存在。
	//
	// 模板一个字都不动（R2）：填值而非删行，`Active task: {task}` 那行必须留着
	// ——面包屑输出格式与上游逐字一致是硬约束，删行会让模板偏离上游那份
	// 22 平台共用的 workflow.md。
	if in.TaskID != "" {
		body = strings.ReplaceAll(body, "{task}", in.TaskID)
	}

	header := "Status: " + in.Status
	if in.TaskID != "" {
		header = "Task: " + in.TaskID + " (" + in.Status + ")"
	}
	_ = in.Source

	var b strings.Builder
	b.WriteString("<workflow-state>\n")
	b.WriteString(header)
	b.WriteString("\n")
	b.WriteString(strings.TrimRight(body, "\n"))
	b.WriteString("\n</workflow-state>")
	return b.String(), true
}

// ShouldSkipBreadcrumb 判断本轮是否被跳过关键字豁免。
//
// 匹配规则与上游一致：大小写不敏感，且关键字两侧必须不是「词字符」。
// 这里的词字符包含 ASCII 字母数字、下划线、**连字符**以及 Unicode 字母
// 数字——连字符被算进去是关键：跳过关键字默认就叫 `no-trellis`，
// 若把连字符视作普通分隔符，那么 `xno-trellis`、`no-trellisx` 都会误命中，
// 一个只是碰巧含有该子串的普通词就意外关掉了面包屑。
func ShouldSkipBreadcrumb(prompt, keyword string) bool {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return false
	}
	// rune 粒度匹配，不做大小写折叠后的**字节偏移**切片。
	//
	// 旧实现把 prompt 与 keyword 都 ToLower 后按字节找位置，再拿折叠串的
	// 字节偏移去切原串。折叠会改变字节长度的字符（如 Ⱥ U+023A 2 字节 →
	// ⱥ U+2C65 3 字节）会让 start 越过 len(prompt) → 切片越界 panic；变短的
	// （如 İ U+0130 3 字节 → i 1 字节）则取错边界 rune。rune 直配天然不 panic。
	//
	// 大小写判定用 `unicode.ToLower`（simple case mapping，逐 rune 一对一），
	// 与 `strings.ToLower` 的语义一致（后者也是逐 rune 走 ToLower），故
	// `[]rune(strings.ToLower(keyword))` 与逐 rune `unicode.ToLower` 比较等价。
	promptRunes := []rune(prompt)
	kwRunes := []rune(strings.ToLower(keyword))
	if len(kwRunes) == 0 || len(promptRunes) < len(kwRunes) {
		return false
	}
	for start := 0; start+len(kwRunes) <= len(promptRunes); start++ {
		matched := true
		for j := range kwRunes {
			if unicode.ToLower(promptRunes[start+j]) != kwRunes[j] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		// 命中：关键字两侧都必须不是词字符。边界 rune 直接按下标取，
		// 不经过折叠串的字节换算。
		beforeOK := start == 0 || !isWordCharStr(string(promptRunes[start-1]))
		afterIdx := start + len(kwRunes)
		afterOK := afterIdx >= len(promptRunes) || !isWordCharStr(string(promptRunes[afterIdx]))
		if beforeOK && afterOK {
			return true
		}
	}
	return false
}

// isWordCharStr 复刻 Python 正则 `[\w-]` 的判定范围。
//
// Python 的 `\w` 在 str 上是 Unicode 感知的（字母、数字、下划线），
// 而连字符被上游显式并了进去。用 ASCII 判定会让 `中no-trellis` 意外命中。
func isWordCharStr(s string) bool {
	if s == "" {
		return false
	}
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 || r == utf8.RuneError {
		return false
	}
	return r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// ValidateWorkflow 做一次 workflow.md 的一致性自检，唯一消费方是
// `specrune task validate`（taskValidate → ValidateProject → 本函数）。
// 结果原样打印给人看，不驱动任何自动修复。
//
// 检查项分两类。
//
// **结构自检**（下面的 4 项）：逐轮面包屑能不能构造出来——有章节、有块、
// 有起点步骤、块非空。
//
// **必做步可达性**（req:task-workflow#validate-workflow-contract R1）：每个标了 `[required]` 的步骤，都必须被**某个
// 状态与它所属阶段一致**的面包屑块正文提到。面包屑是唯一的逐轮通道，
// 通道里没有的必做步会被 AI 静默跳过——不报错、不留痕，只是没做。
// 判据是两个条件的合取：
//
//  1. 有 `[required]` 标记（`· once` 与 `· repeatable` 同等对待：两者都是闸门）
//  2. 被至少一个**与阶段相符**的块提到——被错误阶段的块提到不算，模型在
//     Phase 1 读到的块里看到「Step 2.1」，只会把它当背景说明
//
// 「引用」怎么认不算条件，是识别器的口径：单点 `Step 2.1`、并列
// `steps 2.1 and 2.2`（native 的 inline 块）、区间 `Steps 2.1-2.3`（tdd）
// 三种写法都认，见 `citesStep`。
//
// **建任务步豁免，判据是正文含建任务命令而不是编号**（req:task-workflow#validate-workflow-contract R2）。理由是它
// 结构上不可能出现在自己阶段的块里：它执行时任务还不存在，此刻的通道是
// `no_task` 块（`specrune task create` 就写在那里）。任何「必做步必须出现在
// 其阶段块内」的检查都会把它报成缺陷——对每份模板都是假阳性，而假阳性会让
// 用户学会忽略整条检查。写死 `1.0` 同样错：req:consistency#workflow-surface-consistency R2 刚重编过 Phase 3 编号，
// 按编号豁免等于给「重编编号」再开一个口子。
//
// 第 4 项检查（`w.Step("1.0")`）刻意保留对编号 `1.0` 的硬编码（req:task-workflow#validate-workflow-decision 判据 4）：
// 它假设的是「Phase 1 起点为 `1.0`」。两份模板当前都满足；模板重编 Phase 1
// 编号时它会误报，届时按 req:task-workflow#validate-workflow-known-limits 处理。
//
// 阶段 ↔ 状态的允许集合按阶段数字取（req:task-workflow#validate-workflow-contract R3），再与模板**实际存在**的块
// 取交集——交集由 `stepReferencedInPhase` 遍历实际块时顺手完成：tdd 没有
// `*-inline` 变体，它的块根本不会进入比对。
func ValidateWorkflow(w *Workflow) []string {
	if w == nil {
		return []string{"workflow.md 不存在"}
	}
	var issues []string
	if !strings.Contains(w.Text, "## Phase Index") {
		issues = append(issues, "缺少 `## Phase Index` 章节：逐轮面包屑没有真值来源")
	}
	states := w.AvailableStates()
	if len(states) == 0 {
		issues = append(issues, "没有任何 `[workflow-state:STATUS]` 块：逐轮面包屑会全部降级为通用提示")
	}
	if w.Step("1.0") == "" {
		issues = append(issues, "缺少 `#### 1.0` 步骤：上游的 Phase 1 起点")
	}
	for _, s := range states {
		if strings.TrimSpace(w.StateBlockText(s)) == "" {
			issues = append(issues, fmt.Sprintf("`[workflow-state:%s]` 块内容为空", s))
		}
	}
	issues = append(issues, w.requiredStepReachability()...)
	return issues
}

// requiredStepReachability 报出「标了 `[required]` 却没有任何阶段相符的
// 面包屑块提到」的步骤（req:task-workflow#validate-workflow-contract R1）。
func (w *Workflow) requiredStepReachability() []string {
	var issues []string
	for _, m := range requiredStepRe.FindAllStringSubmatch(w.Text, -1) {
		stepID := m[1] + "." + m[2]
		// 判据是**内容**：正文里写着建任务命令的那一步（当前两份模板都是
		// `#### 1.0`），逐轮通道是 `no_task` 而不是它自己的阶段。
		if strings.Contains(w.Step(stepID), "specrune task create") {
			continue
		}
		allowed := phaseStatuses(m[1])
		// 阶段不在映射表里（用户自己加了 Phase 4 之类）就**没有判据**：既不知道
		// 该由哪个状态承载这一步，硬报就是一条必然的假阳性——而假阳性会让用户
		// 学会忽略整条检查（同 req:task-workflow#validate-workflow-known-limits 豁免那条理由）。方向是漏报，可接受。
		if len(allowed) == 0 {
			continue
		}
		if w.stepReferencedInPhase(stepID, allowed) {
			continue
		}
		issues = append(issues, fmt.Sprintf(
			"步骤 %s 标了 `[required]`，但没有状态为 %s 的面包屑块提到它："+
				"逐轮通道驱动不到它，该步骤会被静默跳过",
			stepID, strings.Join(allowed, " / ")))
	}
	return issues
}

// stepReferencedInPhase 判断有没有状态在 allowed 里的块提到了它。
//
// allowed 只当**块名过滤器**用：遍历的是 workflow.md 里实际存在的块，
// 所以模板没有的变体（tdd 无 `*-inline`）自然不进比对——req:task-workflow#validate-workflow-contract R3 要的
// 「与模板实际存在的块取交集」就落在这里，不必由 phaseStatuses 过滤。
func (w *Workflow) stepReferencedInPhase(stepID string, allowed []string) bool {
	for _, blk := range findStateBlocks(w.Text) {
		if !slices.Contains(allowed, blk.Name) {
			continue
		}
		if citesStep(blk.Body, stepID) {
			return true
		}
	}
	return false
}

// phaseStatuses 列出某阶段的面包屑状态，按阶段数字取、不写死全表。
//
// 返回空切片表示**这个阶段没有已知映射**，调用方据此跳过——不是「这个阶段
// 不该被任何块提到」。
//
// `*-inline` 是 codex inline 模式的产物（req:consistency#breadcrumb-routing）：块不存在时 BuildBreadcrumb
// 会退回基础块，所以**缺这个块不算缺陷**——缺基础块才是。写死一张
// 「每阶段必有哪些块」的表会把这种可选变体变成误报源。
func phaseStatuses(phase string) []string {
	switch phase {
	case "1":
		return []string{StatusPlanning, StatusPlanning + "-inline"}
	case "2":
		return []string{StatusInProgress, StatusInProgress + "-inline"}
	case "3":
		return []string{StatusCompleted}
	default:
		return nil
	}
}

// citesStep 判断一段正文是否提到了某个步骤。
//
// `stepRefRe` 捕获的是 `step`/`steps` 之后的**整串**编号，这里按
// `stepChainSplitRe` 切成并列项，每项再交给 `stepRangeRe` 判是不是区间：
//
//   - 单点 `2.1`                     直接比字符串
//   - 并列 `2.1 and 2.2`             切成两项，各自单点比较
//   - 区间 `2.1-2.3`                 不切，按端点展开成 2.1 / 2.2 / 2.3
//
// 三种都必须处理，理由见 `stepRefRe` 的注释：漏掉任一种，这条检查就会把
// **已被引用的必做步**报成「无人引用」——自己制造假缺陷，而假缺陷会教用户
// 忽略整条检查。
func citesStep(text, stepID string) bool {
	for _, m := range stepRefRe.FindAllStringSubmatch(text, -1) {
		for _, item := range stepChainSplitRe.Split(m[1], -1) {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if item == stepID {
				return true
			}
			if r := stepRangeRe.FindStringSubmatch(item); r != nil && rangeCites(r, stepID) {
				return true
			}
		}
	}
	return false
}

// rangeCites 判断一个区间项 `A.B-C.D` 是否覆盖 stepID。
//
// 两端点是文本里**明写**的编号，按字面计入，哪怕区间跨阶段——`Steps 2.1-3.1`
// 确实提到了 2.1，把它一并丢掉等于让一条写着的引用不算引用。
//
// **插值**只在同阶段时做，因为插值的前提是「作者写 `2.1-2.3` 就是想让 2.1 到
// 2.3 之间每一项都算数」。跨阶段时这个前提不成立：展开 `2.1-3.1` 会造出没人
// 写过的 `3.0`——一个 Phase 3 的步骤，却由 Phase 2 的块背书，正是
// `stepReferencedInPhase` 要防的「引用只在错误阶段的块」。
func rangeCites(r []string, stepID string) bool {
	if r[1]+"."+r[2] == stepID || r[3]+"."+r[4] == stepID {
		return true
	}
	if r[1] != r[3] {
		return false
	}
	lo, err1 := strconv.Atoi(r[2])
	hi, err2 := strconv.Atoi(r[4])
	if err1 != nil || err2 != nil || hi < lo {
		return false
	}
	for n := lo + 1; n < hi; n++ {
		if r[1]+"."+strconv.Itoa(n) == stepID {
			return true
		}
	}
	return false
}
