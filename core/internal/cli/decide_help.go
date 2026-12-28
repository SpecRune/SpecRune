package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"specrune/internal/decisions"
)

// decideLabelDoc 是一道单选题在帮助里的标签表：标签顺序沿用问题包的声明顺序，
// 含义直接取问题包的 criteria，帮助与线协议不会各说各话。
type decideLabelDoc struct {
	question string
	labels   []string
	criteria map[string]string
}

// decideEntryDoc 是一个入口在帮助里的专属契约。输入约束、判定通则、宿主处理、
// 边界与配置五个入口共用，住在组帮助的前半部分。
type decideEntryDoc struct {
	name      string
	purpose   string
	state     []string
	questions []decideLabelDoc
	threshold string
	rules     []string
	bounds    []string
}

const decideInsufficientLabel = "insufficient_evidence"

var decideEntryUsage = map[string]string{
	"request-route":            decideRequestRouteUsage,
	"review-risk":              decideReviewRiskUsage,
	"review-finding":           decideReviewFindingUsage,
	"spec-conflict":            decideSpecConflictUsage,
	"acceptance-verifiability": decideAcceptanceVerifiabilityUsage,
}

var (
	decideTextFileHelp = []string{
		"--text-file <路径|->：相对路径按当前目录解析，- 读 stdin。",
		"原文须是有效 UTF-8、≤16384 字节、非空且不全是空白；不满足时 fallback/invalid_input（退出 0），读不到文件退出 1。",
	}
	decideSpecFilesHelp = []string{
		"--left-file <路径|-> 与 --right-file <路径|->：相对路径按当前目录解析，stdin（-）最多给一侧。",
		"每侧须是有效 UTF-8、≤8192 字节、非空且不全是空白，两侧合计 ≤16384 字节；不满足时 fallback/invalid_input（退出 0），读不到文件退出 1。",
	}
	decideInputSourceHelp = "只发显式提交的内容：不读仓库、任务或历史来补充上下文。"
	decideTwoQuestionRule = "两题都 accepted 才整体 accepted 并给出 suggestions（问题 id → 标签）；" +
		"任一题证据不足即 escalated/insufficient_evidence，否则任一题低于阈值即 escalated/below_threshold。"
	decideInsufficientRule = "选 " + decideInsufficientLabel + " 一律 escalated/insufficient_evidence，不产生建议。"

	// decideRuleHelp 是五个入口共用的判定通则；每个入口自己的阈值键与专属规则在它那一节。
	decideRuleHelp = []string{
		"只看所选标签的 probabilities：不低于该入口的阈值才 accepted，否则 escalated/below_threshold；阈值键与缺省值见各入口的判定规则。",
		"概率缺标签、越出 [0,1]、总和偏离 1 超过 0.01、所选不是最高概率、confidence 越界、",
		"返回模型与请求不一致或响应不是合法 JSON：fallback/invalid_response。",
		"confidence 只记录，不参与判定。",
	}
	// --repo 的读点在 cli.go:requireRepo，AST 对账挖不到；TestDecideHelpFlagParity 按
	// decideSharedFlagReads 把这一行与那个读点对上，删掉任何一边都会变红。
	decideOutputHelp = []string{
		"--json 输出稳定 JSON 字段，文本输出同义字段。",
		"--repo <路径>：指定仓库根，审计写到它的 .specrune/.state/decisions/；默认从当前目录向上寻找。",
		"用法错误退出 2；不在 SpecRune 仓库内或读不到文件退出 1；其余退出 0。",
		"结果先原子写入 .specrune/.state/decisions/ 的审计记录，写不进去就返回 fallback/audit_error。",
		"审计只记输入长度与 SHA-256、模型、阈值与判断结果；不记原文与凭据，响应里只有",
		"通过白名单的 usage 计数（平铺的非负数字）可以入审计。",
	}
	decideOutcomeHelp = []string{
		"accepted   顶层 outcome 为 accepted 时才读 suggestion / suggestions，当提示用；不据此降低",
		"           门禁、关闭或降级发现、改规范、改任务状态。",
		"escalated  不采用建议，按原有流程处理：证据不足（insufficient_evidence）、低于阈值",
		"           （below_threshold）或与上下文矛盾（context_conflict）都不是结论。",
		"fallback   当作未启用或本次不可用，按原有流程继续：disabled、missing_credentials、",
		"           invalid_config、invalid_input、audit_error，以及 timeout、network_error、",
		"           http_error、response_too_large、invalid_response。",
	}
	decideBoundaryHelp = []string{
		"只提示，任何 outcome 都不改任务状态、规范、门禁或 workflow.md。",
		"answers 仅供诊断，不得绕过顶层 outcome 消费半套建议：双题入口的 suggestions 只在整体 accepted 时非空。",
	}
)

// decideEntryDocs 按根帮助与分发的顺序列出五个入口；TestDecideHelpCoversProductionEntries
// 钉住它与 decideSubcommands、decideEntryUsage 一致。
var decideEntryDocs = []decideEntryDoc{
	{
		name:    "request-route",
		purpose: "判断一条新请求该直接回答、继续已绑定的任务，还是另起任务或先做规划。",
		state:   []string{"user_message：--text-file 的原文", "has_active_task：--has-active-task（缺省 false）"},
		questions: []decideLabelDoc{{
			question: decisions.RequestRouteQuestionID,
			labels:   decisions.RequestRouteLabels(),
			criteria: decisions.RequestRouteQuestion().Criteria,
		}},
		threshold: "request_route",
		rules: []string{
			"选 continue_task 且 --has-active-task 为 false：escalated/context_conflict（没有可继续的任务）。",
		},
		bounds: []string{"只给分流建议：回答、继续或另起任务由宿主按原有流程决定，这里不绑定、不切换、不新建任务。"},
	},
	{
		name:    "review-risk",
		purpose: "预判一段变更摘录的风险等级，以及审查时最该先看的检查面。",
		state:   []string{"change_excerpt：--text-file 的原文"},
		questions: []decideLabelDoc{
			{
				question: decisions.ReviewRiskQuestionID,
				labels:   decisions.ReviewRiskLabels(),
				criteria: decisions.ReviewRiskQuestions()[decisions.ReviewRiskQuestionID].Criteria,
			},
			{
				question: decisions.ReviewFocusQuestionID,
				labels:   decisions.ReviewFocusLabels(),
				criteria: decisions.ReviewRiskQuestions()[decisions.ReviewFocusQuestionID].Criteria,
			},
		},
		threshold: "review_risk",
		rules:     []string{decideTwoQuestionRule},
		bounds:    []string{"风险预判不替代审查。"},
	},
	{
		name:    "review-finding",
		purpose: "判断一条审查发现的严重度，以及修复它是机械改动还是需要设计决策。",
		state:   []string{"finding_excerpt：--text-file 的原文"},
		questions: []decideLabelDoc{
			{
				question: decisions.ReviewFindingSeverityQuestionID,
				labels:   decisions.ReviewFindingSeverityLabels(),
				criteria: decisions.ReviewFindingQuestions()[decisions.ReviewFindingSeverityQuestionID].Criteria,
			},
			{
				question: decisions.ReviewFindingFixKindQuestionID,
				labels:   decisions.ReviewFindingFixKindLabels(),
				criteria: decisions.ReviewFindingQuestions()[decisions.ReviewFindingFixKindQuestionID].Criteria,
			},
		},
		threshold: "review_finding",
		rules:     []string{decideTwoQuestionRule},
		bounds:    []string{"只提示严重度与修复归因，不降级、关闭或删除发现。"},
	},
	{
		name:    "spec-conflict",
		purpose: "筛查左右两段规范摘录是否矛盾、一侧过时或术语漂移。",
		state:   []string{"left_excerpt：--left-file 的原文", "right_excerpt：--right-file 的原文"},
		questions: []decideLabelDoc{{
			question: decisions.SpecConflictQuestionID,
			labels:   decisions.SpecConflictLabels(),
			criteria: decisions.SpecConflictQuestion().Criteria,
		}},
		threshold: "spec_conflict",
		bounds:    []string{"no_issue 只说明这两段摘录里没发现候选问题，不是规范正确的证明。"},
	},
	{
		name:    "acceptance-verifiability",
		purpose: "判断一条验收条目的文字是否可验证，缺的是度量目标、验证方式还是两者都缺。",
		state:   []string{"criterion_excerpt：--text-file 的原文"},
		questions: []decideLabelDoc{{
			question: decisions.AcceptanceVerifiabilityQuestionID,
			labels:   decisions.AcceptanceVerifiabilityLabels(),
			criteria: decisions.AcceptanceVerifiabilityQuestion().Criteria,
		}},
		threshold: "acceptance_verifiability",
		bounds:    []string{"只评估文字可验证性，不代表验收项已满足，也不改验收标准。"},
	},
}

// decideHelpText 是 decide 唯一的一份帮助：decide --help、decide help、decide -h 与
// decide <入口> 后的同样三个令牌逐字节打印它（req:cli-contract#cli-discovery-non-goals），
// 所以五个入口的完整契约都住在这一份里。只由代码内常量与问题包常量拼成，
// 不碰仓库、配置与网络。
func decideHelpText() string {
	var b strings.Builder
	b.WriteString("specrune decide 给出可选的语义判断建议：默认关闭，只提示，不改任务状态、规范或门禁。\n\n")

	b.WriteString("用法:\n")
	for _, doc := range decideEntryDocs {
		b.WriteString("  " + decideCommandLine(doc.name) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(decideConfigHelp())

	b.WriteString("共用规则:\n")
	writeDecideHelpLines(&b, "  ", "输入", slices.Concat(decideTextFileHelp, decideSpecFilesHelp, []string{decideInputSourceHelp}))
	writeDecideHelpLines(&b, "  ", "判定", decideRuleHelp)
	writeDecideHelpLines(&b, "  ", "输出与审计", decideOutputHelp)
	writeDecideHelpLines(&b, "  ", "宿主处理", decideOutcomeHelp)
	writeDecideHelpLines(&b, "  ", "边界", decideBoundaryHelp)

	for _, doc := range decideEntryDocs {
		writeDecideEntryHelp(&b, doc)
	}
	// 每个条目块都以一个空行收尾，文档末尾那一个不需要。
	return strings.TrimSuffix(b.String(), "\n")
}

// decideConfigHelp 是共用的启用说明：配置示例（thresholds 列出五个入口的阈值键）、
// 默认模型指向哪家服务，以及「宿主不要读配置文件判断是否启用」。
func decideConfigHelp() string {
	var b strings.Builder
	b.WriteString("启用（用户配置目录下的 specrune/config.yaml：Linux 为 ~/.config/specrune/config.yaml，Windows 为 %AppData%\\specrune\\config.yaml；enabled 缺省 false，只有显式 true 才可能联网）:\n\n")
	b.WriteString("  decisions:\n")
	b.WriteString("    enabled: true\n")
	b.WriteString("    api_key: \"<密钥>\"\n")
	b.WriteString("    model: jev-1.16.0                      # 固定版本，或 provider/jev-x.y.z、provider/jev-latest（如 typesafe/jev-latest）\n")
	b.WriteString("    base_url: https://api.typesafe.ai      # 可指向同一接口形状的兼容网关\n")
	b.WriteString("    api_key_required: true                 # false 时允许无鉴权网关\n")
	b.WriteString("    timeout_ms: 3000                       # 100–30000\n")
	b.WriteString("    thresholds:\n")
	for _, doc := range decideEntryDocs {
		fmt.Fprintf(&b, "      %s: 0.80\n", doc.threshold)
	}
	b.WriteString("\n")
	b.WriteString("默认模型 jev-1.16.0 是 TypeSafe Jev，走 System One 接口（…/v1/systemone）。\n")
	b.WriteString("配置对当前用户的所有仓库生效；项目 .specrune/config.yaml 的 decisions 块不参与。\n")
	b.WriteString("宿主不要读这个文件判断是否启用（文件里有 api_key）：直接调用命令，outcome 为\n")
	b.WriteString("fallback（含 disabled）就当作未启用，按原有流程继续。配置非法时 stderr 有一行诊断，\n")
	b.WriteString("结果仍是 fallback/invalid_config，退出码 0。\n\n")
	return b.String()
}

// decideCommandLine 是一个入口不带「用法: 」前缀的命令行。
func decideCommandLine(entry string) string {
	return strings.TrimPrefix(decideEntryUsage[entry], "用法: ")
}

// decideHelp 打印 decide 的组帮助。五个入口共用这一份，所以 decide <入口> --help
// 同样不碰仓库、配置与网络，在任何目录、不带必填参数都能问。
func (a *App) decideHelp() {
	_, _ = io.WriteString(a.Stdout, decideHelpText())
}

// writeDecideEntryHelp 写一个入口的专属契约：用途、命令、state、标签、判定与边界。
func writeDecideEntryHelp(b *strings.Builder, doc decideEntryDoc) {
	fmt.Fprintf(b, "入口 %s:\n", doc.name)
	fmt.Fprintf(b, "  用途：%s\n", doc.purpose)
	fmt.Fprintf(b, "  命令：%s\n", decideCommandLine(doc.name))
	writeDecideHelpLines(b, "  ", "发出的 state 字段（只有这些）", doc.state)
	b.WriteString("  标签与含义：\n")
	for _, q := range doc.questions {
		fmt.Fprintf(b, "    问题 %s\n", q.question)
		for _, label := range q.labels {
			fmt.Fprintf(b, "      %s：%s\n", label, q.criteria[label])
		}
	}
	b.WriteString("\n")
	rules := []string{"阈值 thresholds." + doc.threshold + "（缺省 0.80）。"}
	if decideHasInsufficientLabel(doc) {
		rules = append(rules, decideInsufficientRule)
	}
	writeDecideHelpLines(b, "  ", "判定规则", append(rules, doc.rules...))
	writeDecideHelpLines(b, "  ", "边界", doc.bounds)
}

// decideHasInsufficientLabel：只有问题包里真有 insufficient_evidence 标签的入口才讲证据不足。
func decideHasInsufficientLabel(doc decideEntryDoc) bool {
	return slices.ContainsFunc(doc.questions, func(q decideLabelDoc) bool {
		return slices.Contains(q.labels, decideInsufficientLabel)
	})
}

// writeDecideHelpLines 在 indent 之下写一个条目块：标题行、每条再缩进一级，块尾留一个空行。
func writeDecideHelpLines(b *strings.Builder, indent, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	b.WriteString(indent + title + "：\n")
	for _, line := range lines {
		b.WriteString(indent + "  " + line + "\n")
	}
	b.WriteString("\n")
}
