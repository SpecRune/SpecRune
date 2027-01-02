package specrune

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/task"
)

// 本文件解析 `.specrune/workflow.md` 并把实时任务状态映射成逐轮面包屑。
// workflow.md 是唯一真值来源，代码里不内置任何状态文案的兜底字典。

var (
	// 平台标记：`[A, B, C]` / `[/A, B, C]`
	platformMarkerRe = regexp.MustCompile(`^\[(/?)([A-Za-z][^\[\]]*)\]\s*$`)
	// 步骤标题：`#### 1.0 Title`
	stepHeadingRe = regexp.MustCompile(`^####\s+(\d+\.\d+)\b(.*)$`)
	// 带 `[required]` 标记的步骤标题。标记只在标题里（native 把它包在反引号里、
	// tdd 裸写），所以判据是 `[required` 这个前缀而不是整个标记字面量。
	requiredStepRe = regexp.MustCompile(`(?m)^####\s+(\d+)\.(\d+)\b[^\n]*\[required\b`)
	// 面包屑块正文里对步骤的引用。捕获组 1 取 `step`/`steps` 之后的整串编号（由 citesStep 解析）。
	//
	// 三种写法都必须认，否则这条检查会自己制造假缺陷：单点 `Step 2.1`、
	// 并列 `steps 2.1 and 2.2`（native 的 inline 块这么写）、区间 `Steps 2.1-2.3`（tdd）。
	// 后接分隔符集合必须与 stepChainSplitRe 的并列分隔符一致，否则切分时无从谈起。
	// 连字符一并接受 `–` / `—`。
	stepRefRe = regexp.MustCompile(`(?i)\bsteps?\s+(\d+\.\d+(?:\s*(?:[-–—]|,|&|\band\b|\bthen\b|\bto\b|\bthrough\b)\s*\d+\.\d+)*)`)
	// 引用串里的并列分隔符。区间分隔符不在此列——`2.1-2.3` 必须整体进 stepRangeRe。
	stepChainSplitRe = regexp.MustCompile(`(?i)\s*(?:,|&|\band\b|\bthen\b)\s*`)
	// 引用串里的一个区间项：连字符族 + to/through。只是形状匹配，同阶段才插值是 rangeCites 的判据。
	stepRangeRe = regexp.MustCompile(`^(\d+)\.(\d+)\s*(?:[-–—]|\bto\b|\bthrough\b)\s*(\d+)\.(\d+)$`)
	// 面包屑标签块：`[workflow-state:STATUS]` ... `[/workflow-state:STATUS]`
	//
	// RE2 不支持反向引用，故把闭合标签名也捕获下来，在 findStateBlocks 里比较两者是否相等。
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
// 开闭标签名不一致的块被跳过而不是当成一个名字取开标签的块：放宽会让手滑写错的
// 闭合标签静默生效，而 workflow.md 的错配正是最该被指出的一类错误。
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
	path := filepath.Join(disk.WorkflowDir(repoRoot), disk.FileWorkflowMD)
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

// WorkflowDefinition 只描述文档中的步骤，不包含任务进度。
type WorkflowDefinition struct {
	Schema   int            `json:"schema"`
	Revision string         `json:"revision"`
	Steps    []WorkflowStep `json:"steps"`
}

type WorkflowStep struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Guide string `json:"guide"`
}

// 只在解析步骤时跳过文件开头的 BOM，修订仍按原文字节计算。
func (w *Workflow) stepLines() []string {
	return strings.Split(strings.TrimPrefix(w.Text, "\ufeff"), "\n")
}

// Definition 按文档顺序列出全部步骤。摘要保留原始换行，不能用模板的 ComputeHash。
func (w *Workflow) Definition() (WorkflowDefinition, error) {
	if !utf8.ValidString(w.Text) {
		return WorkflowDefinition{}, fmt.Errorf("workflow.md 不是有效的 UTF-8 文本，请检查文件编码")
	}
	lines := w.stepLines()
	steps := []WorkflowStep{}
	seen := make(map[string]bool)
	for i, line := range lines {
		m := stepHeadingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id := m[1]
		if seen[id] {
			return WorkflowDefinition{}, fmt.Errorf("workflow.md 第 %d 行的步骤编号 %s 重复，请使用唯一编号", i+1, id)
		}
		seen[id] = true
		steps = append(steps, WorkflowStep{ID: id, Title: strings.TrimSpace(m[2]), Guide: stepGuide(lines[i:])})
	}
	return WorkflowDefinition{
		Schema:   1,
		Revision: fmt.Sprintf("%x", sha256.Sum256([]byte(w.Text))),
		Steps:    steps,
	}, nil
}

// Step 返回首个 `#### X.X` 标题及其正文。
func (w *Workflow) Step(stepID string) string {
	lines := w.stepLines()
	for i, line := range lines {
		if m := stepHeadingRe.FindStringSubmatch(line); m != nil && m[1] == stepID {
			return stepGuide(lines[i:])
		}
	}
	return ""
}

// 每个步骤标题都结束上一步，原有的无编号标题、章节和分隔线也保留。
func stepGuide(lines []string) string {
	for i, line := range lines[1:] {
		if stepHeadingRe.MatchString(line) || strings.HasPrefix(line, "#### ") ||
			strings.HasPrefix(line, "## ") || strings.TrimSpace(line) == "---" {
			lines = lines[:i+1]
			break
		}
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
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

// FilterPlatform 过滤平台标记块，只保留包含指定平台的块，标记行本身从输出里去掉。
// 这是 22 个平台共用一份 workflow.md 的关键：同一件事对不同平台写法不同，靠标记块切分。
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

// platformMatches 做大小写与分隔符不敏感的匹配；id 与标记里的标签不一致时靠
// platformMarkerLabels 映射，否则过滤会静默返回空章节。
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
	"kimi": "Kimi Code",
	"omp":  "Oh My Pi",
	"dsh":  "DeepSeek Harness",
}

// ResolveEffectivePlatform 把平台 id 映射成 workflow.md 标记里使用的名字。
//
// 只对 inline 形态加 `-inline` 后缀：subagent 形态保持原标签，避免破坏
// 现有 `[Cursor]` 这类平台块的匹配。Codex 的两种形态各有固定标签
// （`codex-sub-agent` / `codex-inline`）——两者的工作流步骤完全不同。
//
// 形态按当前 status 对应的阶段判定：planning 看 research，in_progress 只有
// implement 与 check 都内联才算 inline。混合阶段保留基础标签，因为块正文
// 本身已经说明了哪一步内联。
func ResolveEffectivePlatform(platform, status string, cfg *config.Config) string {
	key := strings.ToLower(strings.TrimSpace(platform))
	if key == "" {
		return ""
	}
	label := platform
	if mapped, ok := platformMarkerLabels[key]; ok {
		label = mapped
	}
	if phaseInlineForStatus(status, cfg) {
		if key == "codex" {
			return "codex-inline"
		}
		return label + "-inline"
	}
	if key == "codex" {
		return "codex-sub-agent"
	}
	return label
}

// phaseInlineForStatus 报告该状态对应的阶段是否整体内联。
func phaseInlineForStatus(status string, cfg *config.Config) bool {
	switch status {
	case task.StatusPlanning:
		return cfg.DispatchPhase("research") == "inline"
	case task.StatusInProgress:
		return cfg.DispatchPhase("implement") == "inline" && cfg.DispatchPhase("check") == "inline"
	}
	return false
}

// 派发模式产生的面包屑块名。基础块由 task status 直接命名；带后缀的变体
// 只在对应阶段内联时才会被 ResolveBreadcrumbKey 选中。
const (
	StatusPlanningInline            = task.StatusPlanning + "-inline"
	StatusInProgressInline          = task.StatusInProgress + "-inline"
	StatusInProgressImplementInline = task.StatusInProgress + "-implement-inline"
	StatusInProgressCheckInline     = task.StatusInProgress + "-check-inline"
)

// DerivedStatuses 是推导出来（而非 task.json 声明）的面包屑状态。
const (
	// StatusNoTask 表示没有活跃任务。
	StatusNoTask = "no_task"
	// StatusTaskError 表示会话指针存在，但任务记录读不出来。它与 StatusNoTask 必须分开：
	// 前者要去修 task.json，后者要去建任务，混同会让 AI 去建第二个任务。
	StatusTaskError = "task_error"
	// StatusDelegated 表示「本会话是子代理，且自己名下没有任务指针」（req:injection-runtime#workflow-state-consistency）。
	// 它替代 no_task：建任务引导对子代理是毒性引导（受命实现的任务指针绑在主会话键下）；delegated 语义落地须遵守 req:injection-chain#injection-pipeline-hard-constraints「TS 侧不含业务逻辑」。
	// 推导见 DeriveWorkflowStatusForRole。
	StatusDelegated = "delegated"
)

// RoleSubagent 是 workflow.state 的可选 role 参数取值（req:injection-runtime#workflow-state-decision）。
//
// 由宿主插件传入：插件经宿主持久化的 parentID 判定本会话是子代理。Go 拿不到宿主父子关系，
// 插件只传事实，delegated 的语义在 Go 侧落地；参数缺省 = 主会话（req:injection-runtime#opencode-rpc-injection/req:task-lifecycle#task-create-slug-required 语义锁定）。
const RoleSubagent = "subagent"

// StaleStatusPrefix 是「指针指向的目录已不存在」这类状态的公共前缀，拼出 `stale_session`。
const StaleStatusPrefix = "stale_"

// DeriveWorkflowStatus 从活跃任务推导面包屑状态标识，顺序对齐上游 get_active_task：
//
//	无指针            → no_task
//	指针存在但目录不在 → stale_<source>
//	任务记录读不出来   → task_error
//	其余              → 直接采用 task.json 里的 status
//
// 最后一步不折进固定枚举：workflow.md 允许用户定义任意状态块（blocked、in-review…），
// 把未知状态映射成 in_progress 会让自定义流程静默失效。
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

// DeriveWorkflowStatusForRole 在 DeriveWorkflowStatus 之上叠加「子代理角色」修正
// （req:injection-runtime#workflow-state-decision，design D2）：
//
//	subagent × 无指针            → delegated
//	subagent × 有指针/指针坏      → 现行为
//	role 缺省                    → 现行为（主会话路径零改动，req:injection-runtime#opencode-rpc-injection/req:task-lifecycle#task-create-slug-required 锁定）
//
// 只折 no_task 一档：其余各档的动作指引（修 task.json / 修指针）对子代理同样成立，
// 替换它们反而会掩盖真实的坏状态。
func DeriveWorkflowStatusForRole(active ActiveTask, role string) string {
	status := DeriveWorkflowStatus(active)
	if role == RoleSubagent && status == StatusNoTask {
		return StatusDelegated
	}
	return status
}

// ResolveBreadcrumbKey 按阶段派发方式决定实际查哪个状态块。
//
// planning 跟随 research；in_progress 由 implement / check 两轴决定：
// 两者都 subagent → 基础块，都 inline → `<status>-inline`，只有一侧 inline →
// `<status>-implement-inline` / `<status>-check-inline`。completed / canceled
// 不涉及派发，保持原块。分叉后的块缺失时调用方会退回 `<status>`，所以旧
// workflow.md 不会拿到空面包屑。
func ResolveBreadcrumbKey(status string, cfg *config.Config) string {
	switch status {
	case task.StatusPlanning:
		if cfg.DispatchPhase("research") == "inline" {
			return StatusPlanningInline
		}
	case task.StatusInProgress:
		implementInline := cfg.DispatchPhase("implement") == "inline"
		checkInline := cfg.DispatchPhase("check") == "inline"
		switch {
		case implementInline && checkInline:
			return StatusInProgressInline
		case implementInline:
			return StatusInProgressImplementInline
		case checkInline:
			return StatusInProgressCheckInline
		}
	}
	return status
}

// genericBreadcrumbBody 是找不到对应状态块时的兜底。降级刻意可见：不猜内容也不静默跳过，
// 明确让模型去看 workflow.md，好让写坏的 workflow.md 被用户发现并修好。
const genericBreadcrumbBody = "Refer to workflow.md for current step."

// delegatedBreadcrumbBody 是 delegated 状态缺块时的内建兜底正文（req:injection-runtime#workflow-state-decision 硬约束）。
//
// 改过 workflow.md 的用户永远拿不到新的 delegated 块，只有内建兜底能覆盖他们；
// 而「Refer to workflow.md」对一个被禁止建任务的子代理零信息。
const delegatedBreadcrumbBody = "You are a subagent session: your task context arrives in the curated prompt, " +
	"not via a session pointer. Do not create, start, finish, or set the status of tasks - " +
	"report mismatches to the main session and continue your assigned work."

// DelegatedFallbackBreadcrumb 返回 delegated 的整块兜底面包屑，用于 workflow.md 整体缺失的
// 退化档（req:injection-runtime#workflow-state-decision）。格式与 BuildBreadcrumb 的输出逐字对齐。
func DelegatedFallbackBreadcrumb() string {
	return "<workflow-state>\nStatus: " + StatusDelegated + "\n" +
		delegatedBreadcrumbBody + "\n</workflow-state>"
}

// BreadcrumbInput 是构造一次面包屑所需的全部信息。
type BreadcrumbInput struct {
	TaskID   string // task.json 的 id，缺失时用目录名；无活跃任务时为空
	Status   string // task.json 的 status，或推导出的 no_task / task_error
	Source   string // 来源标签
	Platform string
}

// BuildBreadcrumb 生成逐轮注入的 `<workflow-state>` 块。
//
// 输出格式与上游逐字一致——它会被十来个平台的钩子写进 systemPrompt / additionalContext，
// 任何一处多写的标记都是对模型上下文的污染：
//
//	<workflow-state>
//	Task: <id> (<status>)
//	<body>
//	</workflow-state>
//
// 无活跃任务时首行是 `Status: no_task` 而非 `Task: ...`。
//
// 刻意不加哨兵注释：`<!-- specrune-hook-injected -->` 是子代理上下文注入的约定
// （req:subagent-dispatch#subagent-dispatch），面包屑另加一份会让两处的存在性判定互相干扰。
func BuildBreadcrumb(w *Workflow, in BreadcrumbInput, cfg *config.Config) (string, bool) {
	if w == nil {
		return "", false
	}
	key := ResolveBreadcrumbKey(in.Status, cfg)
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

	// 平台标记块（`[Cursor, DeepSeek Harness]`）在面包屑里也要切分：同一件事对不同平台写法不同。
	if effective := ResolveEffectivePlatform(in.Platform, in.Status, cfg); effective != "" {
		if filtered := strings.TrimSpace(FilterPlatform(body, effective)); filtered != "" {
			body = filtered
		}
	}

	// `{task}` 是模板槽位（req:breadcrumb-task-placeholder#breadcrumb-task-placeholder），放在
	// FilterPlatform 之后填值：平台标记按整行切分，先填值会让槽位在切分前消失。
	//
	// 空 TaskID 时保留槽位而不是填空串：填空串会产出 `Active task: `，而本仓库的降级
	// 哲学是「刻意让降级可见」——留着 `{task}` 让它显形，用户才知道去修 workflow.md。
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

// ShouldSkipBreadcrumb 判断本轮是否被跳过关键字豁免。大小写不敏感，关键字两侧必须不是词字符。
// 连字符算词字符是关键：`no-specrune` 若把连字符当分隔符，`xno-specrune`、`no-specrunex` 都会误命中。
func ShouldSkipBreadcrumb(prompt, keyword string) bool {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return false
	}
	// rune 粒度匹配：大小写折叠会改变字节长度（Ⱥ 2 字节 → ⱥ 3 字节），按折叠串的
	// 字节偏移切原串会越界 panic 或取错边界。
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

// isWordCharStr 复刻 Python 正则 `[\w-]` 的判定范围：Unicode 字母、数字、下划线加连字符。
// 用 ASCII 判定会让 `中no-specrune` 意外命中。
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

// ValidateWorkflow 做一次 workflow.md 的一致性自检，唯一消费方是 `specrune task validate`，
// 结果原样打印给人看，不驱动任何自动修复。
//
// 结构自检四项：有 Phase Index 章节、有状态块、有 `#### 1.0` 起点步骤、块非空。
//
// 必做步可达性（req:task-workflow#validate-workflow-contract R1）：每个标了 `[required]` 的步骤
// 都必须被某个阶段相符的面包屑块正文提到——面包屑是唯一的逐轮通道，里面没有的必做步
// 会被 AI 静默跳过。
//
// 建任务步按正文含 `specrune task create` 豁免而非按编号（同契约 R2）：它执行时任务还不
// 存在，通道是 no_task 块；写死 `1.0` 会给「重编编号」再开口子（req:workflow-surface-consistency#contract R2 刚重编过 Phase 3 编号）。
//
// 第 4 项硬编码 `1.0`（req:task-workflow#validate-workflow-decision 判据 4），误报时按
// req:task-workflow#validate-workflow-known-limits 处理。阶段 ↔ 状态集合按阶段数字取，
// 再与模板实际存在的块取交集（契约 R3）。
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

// requiredStepReachability 报出「标了 `[required]` 却没有任何阶段相符的面包屑块提到」的步骤
// （req:task-workflow#validate-workflow-contract R1）。
func (w *Workflow) requiredStepReachability() []string {
	var issues []string
	for _, m := range requiredStepRe.FindAllStringSubmatch(w.Text, -1) {
		stepID := m[1] + "." + m[2]
		// 建任务步的通道是 no_task 而不是它自己的阶段，按正文内容豁免。
		if strings.Contains(w.Step(stepID), "specrune task create") {
			continue
		}
		allowed := phaseStatuses(m[1])
		// 阶段不在映射表里就没有判据：硬报必然是假阳性，方向是漏报，可接受
		// （req:task-workflow#validate-workflow-known-limits）。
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
// 所以模板没有的变体（如 tdd 无 `planning-inline` / `in_progress-implement-inline`）自然不进比对——req:task-workflow#validate-workflow-contract R3 要的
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

// phaseStatuses 列出某阶段的面包屑状态。返回空切片表示这个阶段没有已知映射，调用方据此跳过。
//
// `*-inline` 是 dispatch 配置的产物（req:consistency#breadcrumb-routing）：块不存在时
// BuildBreadcrumb 会退回基础块，所以缺它不算缺陷——缺基础块才是。
func phaseStatuses(phase string) []string {
	switch phase {
	case "1":
		return []string{task.StatusPlanning, StatusPlanningInline}
	case "2":
		return []string{task.StatusInProgress, StatusInProgressInline,
			StatusInProgressImplementInline, StatusInProgressCheckInline}
	case "3":
		return []string{task.StatusCompleted}
	default:
		return nil
	}
}

// citesStep 判断一段正文是否提到了某个步骤：先按 stepChainSplitRe 把整串编号切成并列项，
// 每项再交给 stepRangeRe 判区间。
//
// 单点、并列、区间三种都必须处理：漏掉任一种会把已被引用的必做步报成「无人引用」，
// 自己制造假缺陷，而假缺陷会教用户忽略整条检查。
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

// rangeCites 判断一个区间项 `A.B-C.D` 是否覆盖 stepID。两端点按字面计入，哪怕跨阶段——
// `Steps 2.1-3.1` 确实提到了 2.1。
//
// 插值只在同阶段时做：跨阶段展开 `2.1-3.1` 会造出没人写过的 `3.0`，那是 Phase 3 的步骤
// 却由 Phase 2 的块背书，正是 stepReferencedInPhase 要防的。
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
