package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

// =============================================================================
// init 时的引导任务
// =============================================================================
//
// 铺完 `.specrune/spec/` 的骨架之后会留下一个尴尬状态：目录存在、文件里写着
// 「(To be filled by the team)」，而没有任何东西提示使用者去填。子代理读到的
// 是一份空白规范，于是写出通用代码——看起来一切正常。
//
// 引导任务就是补这个缺口：把「填规范」变成 `.specrune/tasks/` 下一个真实存在、
// 状态为 in_progress 的任务。它出现在每个会话的活跃任务列表里，直到有人把它
// 做完并归档。

// BootstrapTaskName 是首次 init 创建的引导任务目录名。
//
// `00-` 前缀让它在按名称排序的任务列表里排在最前：这是一个应当被优先处理的
// 任务，而目录名排序是唯一能表达这件事的地方（task.json 的 priority 只在
// 读取侧被解释，很多列表并不读它）。
const BootstrapTaskName = "00-bootstrap-guidelines"

// JoinerTaskPrefix 是新开发者加入已有项目时的任务前缀，后接开发者 slug。
const JoinerTaskPrefix = "00-join-"

// InitPackage 是一个参与 init 的包声明。
type InitPackage struct {
	// Name 是包名，可能带 npm scope（`@acme/desktop`）。
	Name string
	// Path 是相对仓库根的目录，分隔符统一为 `/`。
	Path string
	// Type 是该目录探测出的项目类型。
	Type SpecProjectType
}

// lowerCaser 是 full case mapping 的小写转换器。
//
// 不能用 `strings.ToLower`：它做的是 Unicode **simple** case mapping，只映射
// 单码点。`İ`（U+0130，土耳其大写 I 带点）在 simple 映射下是 `i`，而 full
// 映射（以及 JS 的 `String.prototype.toLowerCase`）给的是 `i` + U+0307。这个
// 差异会一路传到目录名上：`İstanbul` 一边得到 `istanbul`、另一边得到
// `i-stanbul`。
var lowerCaser = cases.Lower(language.Und)

// SlugifyDeveloperName 把开发者名字转成可用作目录名的 slug。
//
// 与只剥 npm scope 的 SanitizePkgName 不同，这里要处理任意输入：空格、Unicode
// 字母、标点、路径分隔符。开发者名字是用户手输的，不能假设它像包名一样规范。
//
// 先小写再 NFKD 分解：分解会把预组合字符拆成「基字母 + 组合记号」，而组合记号
// 属于 Mark 类别、不匹配 `Letter`，于是落进「非字母数字」那一类被换成 `-`。
// 结果是 `José` → `jose`（记号在末尾，被去掉了），`García` → `garci-a`（记号
// 在中间，成为一个分隔符）。中间那个 `-` 看起来多余，但它是这个算法的真实
// 输出——要改就得连分隔符判定一起改，那会同时影响所有名字。
func SlugifyDeveloperName(name string) string {
	decomposed := norm.NFKD.String(lowerCaser.String(name))
	var b strings.Builder
	pendingSep := false
	for _, r := range decomposed {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			// 连续的非字母数字折叠成单个 `-`，且不在开头写。
			if pendingSep && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingSep = false
			b.WriteRune(r)
			continue
		}
		pendingSep = true
	}
	if b.Len() == 0 {
		// 名字全是标点或全是表情符号时，目录名不能是空串。
		return "user"
	}
	return b.String()
}

// removeTemplateItem 是「删掉不适用模板」的清单项，Fill 与 Add code examples
// 之间的顺序即建议的执行顺序：填的过程中发现不适用的顺手删，最后统一确认
// 删干净。清单只写「Fill」时，照做的 AI 会把不适用的模板也填满——对没有
// 数据库的项目，一份空壳 database-guidelines.md 会被子代理当成项目事实。
const removeTemplateItem = "Remove templates that don't apply to this project"

// bootstrapChecklistItems 返回引导任务的清单项。
//
// 这些项会渲染成 prd.md 里的 `- [ ]`，是使用者在任务里唯一需要动手的部分。
// monorepo 逐包生成，而不是给一条笼统的「填规范」——一个包一条，归档时才能
// 看出哪个包被漏了。各分支都含 removeTemplateItem（req:injection-runtime#bootstrap-instruction-contract）。
func bootstrapChecklistItems(t SpecProjectType, packages []InitPackage) []string {
	if len(packages) > 0 {
		items := make([]string, 0, len(packages)+2)
		for _, pkg := range packages {
			items = append(items, "Fill guidelines for "+pkg.Name)
		}
		return append(items, removeTemplateItem, "Add code examples")
	}
	switch NormalizedSpecType(t) {
	case SpecTypeFrontend:
		return []string{"Fill frontend guidelines", removeTemplateItem, "Add code examples"}
	case SpecTypeBackend:
		return []string{"Fill backend guidelines", removeTemplateItem, "Add code examples"}
	default:
		return []string{
			"Fill backend guidelines",
			"Fill frontend guidelines",
			removeTemplateItem,
			"Add code examples",
		}
	}
}

// bootstrapRelatedFiles 返回任务关联的规范目录，写进 task.json 的 relatedFiles。
//
// 用途是让「这个任务要改哪里」在没有正文的情况下也能被读出来：任务列表、
// 上下文注入、归档摘要都只看这个字段。
func bootstrapRelatedFiles(t SpecProjectType, packages []InitPackage) []string {
	if len(packages) > 0 {
		out := make([]string, 0, len(packages))
		for _, pkg := range packages {
			out = append(out, DirWorkflow+"/"+DirSpec+"/"+SanitizePkgName(pkg.Name)+"/")
		}
		return out
	}
	switch NormalizedSpecType(t) {
	case SpecTypeFrontend:
		return []string{DirWorkflow + "/" + DirSpec + "/frontend/"}
	case SpecTypeBackend:
		return []string{DirWorkflow + "/" + DirSpec + "/backend/"}
	default:
		return []string{
			DirWorkflow + "/" + DirSpec + "/backend/",
			DirWorkflow + "/" + DirSpec + "/frontend/",
		}
	}
}

// bootstrapTaskJSON 构造引导任务的 task.json。
//
// 走 emptyTaskRecord 的规范形状（24 字段全在），而不是只写有值的几个键。
// 少写字段会让下游的字段存在性判断出现分歧：`task.json 里没有 branch`
// 和 `branch 是 null` 在读取侧是两回事。
func bootstrapTaskJSON(developer string, t SpecProjectType, packages []InitPackage) map[string]any {
	data := emptyTaskJSON()
	data["id"] = BootstrapTaskName
	data["name"] = BootstrapTaskName
	data["title"] = "Bootstrap Guidelines"
	data["description"] = "Fill in project development guidelines for AI agents"
	data["status"] = StatusInProgress
	data["dev_type"] = "docs"
	data["priority"] = "P1"
	data["creator"] = developer
	data["assignee"] = developer
	data["relatedFiles"] = toAnyList(bootstrapRelatedFiles(t, packages))
	data["notes"] = fmt.Sprintf(
		"First-time setup task created by specrune init (%s project)", NormalizedSpecType(t))
	// 引导任务天然不可再拆：它是 init 派生的单一收口动作，没有可独立验收的切片。
	// 不写这条理由，`task start` 的拆分闸门会把它拦下——而它每次 init 都会被
	// 用户/agent 立刻 start，误拦率是 100%。
	data["decompose_reason"] = bootstrapDecomposeReason
	return data
}

// joinerTaskJSON 构造「加入已有项目」的引导任务。
//
// 与引导任务同形，但任务名带开发者 slug：同一个 checkout 里可能有多个新同事
// 各自跑一次 init，用固定名会互相覆盖。
func joinerTaskJSON(developer, taskName string) map[string]any {
	data := emptyTaskJSON()
	data["id"] = taskName
	data["name"] = taskName
	data["title"] = fmt.Sprintf("Joining: Onboard to this project (%s)", developer)
	data["description"] = "Onboard a new developer to an existing project: learn the workflow, " +
		"conventions, and find assigned work"
	data["status"] = StatusInProgress
	data["dev_type"] = "docs"
	data["priority"] = "P1"
	data["creator"] = developer
	data["assignee"] = developer
	data["notes"] = "Generated by specrune init for a new developer joining an existing project"
	// 同 bootstrapTaskJSON：加入任务是 init 派生的单一收口动作，不可再拆。
	data["decompose_reason"] = bootstrapDecomposeReason
	return data
}

// bootstrapDecomposeReason 是 init 派生任务的不拆理由。
//
// 它不是测试夹具，而是这类任务的真实判定：init 只产出一份引导清单，
// 没有可独立验收的切片，拆开只会得到几个互相等待的空任务。
const bootstrapDecomposeReason = "init 派生的单一引导任务：填完一份清单即收口，没有可独立验收的切片"

// emptyTaskJSON 返回规范形状的空任务记录（24 字段）。
func emptyTaskJSON() map[string]any {
	return map[string]any{
		"id":               "",
		"name":             "",
		"title":            "",
		"description":      "",
		"status":           StatusPlanning,
		"dev_type":         nil,
		"scope":            nil,
		"package":          nil,
		"priority":         "P2",
		"creator":          "",
		"assignee":         "",
		"createdAt":        Today(),
		"completedAt":      nil,
		"branch":           nil,
		"base_branch":      nil,
		"worktree_path":    nil,
		"commit":           nil,
		"pr_url":           nil,
		"subtasks":         []any{},
		"children":         []any{},
		"parent":           nil,
		"depends_on":       []any{},
		"decompose_reason": "",
		"relatedFiles":     []any{},
		"notes":            "",
		"meta":             map[string]any{},
	}
}

func toAnyList(items []string) []any {
	out := make([]any, 0, len(items))
	for _, s := range items {
		out = append(out, s)
	}
	return out
}

// =============================================================================
// 落盘
// =============================================================================

// WriteInitTaskSkeleton 写一个任务骨架（task.json + prd.md）。
//
// 幂等：任务目录已存在就什么都不做。这个函数同时服务首次初始化和「加入已有
// 项目」两条路径，而两条路径都可能被重复触发，所以幂等不是优化而是必要条件。
//
// 返回 done=false 表示目录已存在、被跳过。
func WriteInitTaskSkeleton(repoRoot, taskName string, taskJSON map[string]any, prdContent string) (bool, error) {
	taskDir := filepath.Join(repoRoot, DirWorkflow, DirTasks, taskName)
	if _, err := os.Stat(taskDir); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}

	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		return false, err
	}

	// task.json 与 prd.md 都按 TS 侧语义写：字面字节、LF。
	//
	// 这与 `specrune task create` 的产物不同——那条路径对应上游的 Python
	// task_store，Windows 上是 CRLF。两条路径的写入者不同，换行语义也就不同；
	// 把它们统一成一种，会让其中一条与上游产生整篇 diff。
	enc, err := MarshalTaskJSON(taskJSON)
	if err != nil {
		_ = os.RemoveAll(taskDir)
		return false, err
	}
	if err := WriteFileAtomic(filepath.Join(taskDir, FileTaskJSON), enc, 0o644); err != nil {
		_ = os.RemoveAll(taskDir)
		return false, err
	}
	if err := WriteFileAtomic(filepath.Join(taskDir, FilePRD), []byte(prdContent), 0o644); err != nil {
		_ = os.RemoveAll(taskDir)
		return false, err
	}
	return true, nil
}

// EnsureInitTasks 按 init 的两分支规则创建引导/加入任务。
//
// 分支依据的是 **init 开始前** 的磁盘状态，不是本次 init 刚产出的状态：
//
//	首次 init（`.specrune/` 不存在）        → 引导任务
//	已有项目 + 本机没有 `.developer`        → 加入任务（新同事 clone）
//	已有项目 + `.developer` 已存在          → 什么都不做（同一个人重复 init）
//
// 引导任务的触发条件收窄为仅首次 init（req:scope#what-is-in-scope）。曾有「`.specrune/` 存在但
// `tasks/` 为空则补建」的兜底，原意是恢复中断在创建引导任务之前的 init，但
// 它无法区分「中断」与「用户已把引导任务做完归档」——后者每次重跑 init
// （补平台/重设身份）都会冒出一个重复的 00-bootstrap-guidelines，故移除。
// 取舍：中断恢复只补脚手架不补引导任务，需要时手动 `specrune task create`，
// 或删除 `.specrune` 重新 init。
//
// 返回实际创建的任务目录名（未创建时为空串）。
func EnsureInitTasks(repoRoot, developer string, t SpecProjectType, packages []InitPackage, isFirstInit, hadDeveloperFile bool) (string, error) {
	switch {
	case isFirstInit:
		taskJSON := bootstrapTaskJSON(developer, t, packages)
		prd := bootstrapPRDContent(t, packages)
		created, err := WriteInitTaskSkeleton(repoRoot, BootstrapTaskName, taskJSON, prd)
		if err != nil {
			return "", err
		}
		if created {
			return BootstrapTaskName, nil
		}
		return "", nil

	case !hadDeveloperFile:
		taskName := JoinerTaskPrefix + SlugifyDeveloperName(developer)
		created, err := WriteInitTaskSkeleton(repoRoot, taskName, joinerTaskJSON(developer, taskName), joinerPRDContent(developer))
		if err != nil {
			return "", err
		}
		if created {
			return taskName, nil
		}
		return "", nil

	default:
		return "", nil
	}
}
