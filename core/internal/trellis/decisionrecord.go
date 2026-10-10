package trellis

// 归档时把任务的决策回写进规范树的 `decisions/` 分区（上游 #597「任务归档后
// 知识丢失」，req:task-workflow#decision-writeback）。
//
// `task archive` 把任务连同 design.md 一起搬进 `archive/<YYYY-MM>/`，决策的
// 「为什么」与「否决了什么」从此不在任何被检索的规范树里——`specrune specs`
// 看不见它，子代理的 check 上下文也不会带上它。归档这个动作本身在销毁知识。
//
// 核心不变式：**decisions/ 是从既有工件提取的投影，不是第二个真相源。**它不新增
// 任何判断——任务目录存判断，规范树存投影，两者单向。archive 是无 LLM 的 CLI
// 命令，所以这里只做提取，不生成决策内容。
//
// 章节识别复用 ops.go 的 AlternativesHeadings 与 scanMarkdownSections，
// **不重定义**：两份实现都没有明显错误时，人会去改错的那份。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// specDecisionsDir 是规范树里的决策分区名（`.specrune/spec/decisions/`，与 `guides/` 同级的跨层分区）。
//
// 它是普通子目录：ListSpecs 的 WalkDir 递归不限层数，遇到目录继续下潜，
// 所以不需要任何注册或白名单。speccheck 的 path-ref 豁免也按这个名字判断。
const specDecisionsDir = "decisions"

// decisionHeadings 是 design.md 里「决策」章节的合法标题。
//
// 缺决策段**不阻断**回写：只要备选段在，那一段仍有价值——「否决了什么」往往
// 比「做了什么」更该被留下。两者皆无才返回 ok=false。
var decisionHeadings = []string{"决策", "Decision"}

// specEntriesPrefix 是清单里规范引用的前缀（`.specrune/spec/`）。
const specEntriesPrefix = DirWorkflow + "/" + DirSpec + "/"

// extractDecision 从任务的 design.md 抽取决策段与备选段。
//
// 找不到备选段时 ok=false——调用方据此跳过回写并记 Warnings，不阻断归档
// （归档是更重要的动作，摘要写不进去不该把任务卡在活跃态）。
//
// 只抽这两个段，不抽整篇：`## 1. 背景` / `## 2. 实现` 这类章节对「决策留痕」
// 无用，搬进规范树只会污染它。
func extractDecision(taskDir string) (decision, alternatives string, ok bool) {
	raw, err := os.ReadFile(filepath.Join(taskDir, FileDesign))
	if err != nil {
		return "", "", false
	}
	for _, sec := range scanMarkdownSections(string(raw)) {
		body := strings.TrimSpace(sec.Body)
		if body == "" {
			continue
		}
		if alternatives == "" && headingIsAlternatives(sec.Heading) {
			alternatives = body
			continue
		}
		if decision == "" && headingMatchesAny(sec.Heading, decisionHeadings) {
			decision = body
		}
	}
	return decision, alternatives, alternatives != ""
}

// inferLayer 从 implement.jsonl + check.jsonl 推断该任务改的是哪一层规范。
//
// 只筛 `.specrune/spec/` 前缀的条目：`file` 字段还混有非规范取值——任务内
// `research/*.md`、任务自身 `prd.md`、以及历史期在规范树外的 `docs/需求规格.md`。
// 不筛会把它们算成 spec 引用。
//
// 行为权威层（`requirements/`）与实现约定层（`backend/`）一视同仁参与计数：权威层
// 自 2026-10-10 起就在规范树内。旧布局下「权威文档不该决定任务属于哪一层」只是靠
// `/` 前缀过滤顺带成立的特例，随迁移消解。
//
// 条目值裁空白：`ReadContextFile` 只对整行 TrimSpace，不裁 `file` 字段内部的空白。
// `ContainsContextEntry`（ops.go）的归一化是**不对称**的（入参裁、清单侧不裁），
// 照抄那个形态会漏配带尾随空白的条目。这里做的是按层计数而非精确成员判定，
// 裁剪严格更对且零成本。
//
// 取计数最多的层，并列时取字典序首——保证两次运行产出一致，diff 干净。
// 零命中返回 ok=false，**不猜层**：不静默猜出来的层比没有层更糟。
//
// 不用 task.json 的 `package` 键：实测 46 个 task.json 无一有该键。
func inferLayer(taskDir string) (layer string, ok bool) {
	counts := map[string]int{}
	for _, name := range []string{FileImplementJL, FileCheckJL} {
		rows, err := ReadContextFile(filepath.Join(taskDir, name))
		if err != nil {
			continue
		}
		for _, r := range RealEntries(rows) {
			file := filepath.ToSlash(strings.TrimSpace(r.File))
			if !strings.HasPrefix(file, specEntriesPrefix) {
				continue
			}
			// 首个 `/` 之前的段是层（单仓布局 `.specrune/spec/<layer>/<file>.md`）。
			// 必须还有后续段：`.specrune/spec/<layer>` 指的是目录而不是规范文件。
			rest := strings.TrimPrefix(file, specEntriesPrefix)
			seg, _, found := strings.Cut(rest, "/")
			if !found || seg == "" {
				continue
			}
			counts[seg]++
		}
	}
	if len(counts) == 0 {
		return "", false
	}
	best, bestN := "", 0
	for _, seg := range sortedKeys(counts) {
		if counts[seg] > bestN {
			best, bestN = seg, counts[seg]
		}
	}
	return best, true
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// decisionsDirFor 返回决策分区的落点目录 `.specrune/spec/decisions/`。
//
// 决策是**跨层的「来龙去脉」分区**，与 `guides/` 同级，**不归属任何层**：它是投影，
// 不是某层的权威规范，落点便不该随层漂移——同一份 design.md 无论改了哪几层，投影都
// 应落同一个地方。层信息只写进记录正文的「归属层」元数据，描述来源而不决定落点。
//
// 落点用常量 `specDecisionsDir` 拼接而非内联字面量：分区名是四系统共用的单一来源。
func decisionsDirFor(repoRoot string) string {
	return filepath.Join(SpecDir(repoRoot, ""), specDecisionsDir)
}

// decisionRecord 是待回写的决策记录：组装好的正文 + 归属层。纯数据，尚未落盘。
type decisionRecord struct {
	body  string
	layer string
}

// prepareDecisionRecord 抽取决策段、推断层、组装正文。
//
// **纯读，无副作用。** 它必须在 ArchiveTask 的任何写动作之前跑完，好处有二：
// 一是「校验通过才干活」得到保证；二是抽取与落盘成为两种可分开处置的失败——
// 抽不出备选段（不该回写）与写不进去（该写但失败了）不是一回事。
//
// ok=false 表示 design.md 没有备选段，不该回写；notes 是要记进 Warnings 的说明
// （无备选段 / 层未归属），与是否落盘无关。
func prepareDecisionRecord(repoRoot, taskDir, taskName string) (rec decisionRecord, notes []string, ok bool) {
	decision, alternatives, hasAlt := extractDecision(taskDir)
	if !hasAlt {
		return decisionRecord{}, []string{fmt.Sprintf(
			"%s 的 design.md 没有「## %s」章节，决策未回写进规范树。",
			taskName, AlternativesHeadings[0])}, false
	}

	layer, layered := inferLayer(taskDir)
	if !layered {
		notes = append(notes, fmt.Sprintf(
			"%s 的 implement.jsonl / check.jsonl 里没有 .specrune/spec/ 条目，决策未归属到任何层。",
			taskName))
	}

	return decisionRecord{
		body:  decisionRecordBody(taskName, taskDir, repoRoot, layer, decision, alternatives),
		layer: layer,
	}, notes, true
}

// writeDecisionRecord 把组装好的记录落盘，返回写入的仓库相对路径（斜杠分隔），
// 供自动提交带上。
//
// 调用点排在 moveDir 成功之后：任务已经躺在 archive/ 里，所以这里失败也不会留下
// 指向未归档任务的孤儿记录（插入点与理由见 store.go ArchiveTask 内）。
//
// **绝不创建 decisions/index.md**：IsIndex 判据是 `Base == "index.md"`，一旦创建
// 就会被解析成 Guidelines Index 表，凭空多出一堆 index-ref。
//
// 文件名是 `<任务>-<归档日期>.md`，所以同一天对同一任务重跑归档会**覆盖**上一次
// 的文件。这是有意的：重跑归档是失败重试的常见动作，覆盖比在规范树里堆一份近乎
// 重复的记录更诚实（内容逐字来自同一份 design.md，第二次运行不会产出新信息）。
// 代价是跨天重跑会留下两份——那种情况需要人工判断哪份为准。
func writeDecisionRecord(repoRoot, taskName string, rec decisionRecord) (relPath string, err error) {
	dir := decisionsDirFor(repoRoot)
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.md", taskName, Today()))
	if wErr := WriteFileAtomic(path, []byte(rec.body), 0o644); wErr != nil {
		return "", fmt.Errorf("决策回写失败（%s）：%w", path, wErr)
	}

	rel, relErr := filepath.Rel(repoRoot, path)
	if relErr != nil {
		return "", fmt.Errorf("决策已写入 %s，但算不出仓库相对路径：%w", path, relErr)
	}
	return filepath.ToSlash(rel), nil
}

// decisionRecordBody 拼出 decisions 文件的正文。
//
// 无 frontmatter 是刻意的：本仓规范树里既有文件一律「纯 markdown，无 frontmatter」，
// 而 frontmatter 的 scope/globs 会把文件接入 glob 自动注入。一份机器从历史
// design.md 提取出来的投影不该以「权威规范」的身份被自动注入给每个会话。
//
// 层信息在降级时显式写明「未归属」——生成的文件自己必须诚实。
func decisionRecordBody(taskName, taskDir, repoRoot, layer, decision, alternatives string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# 决策记录：%s\n\n", taskName)
	fmt.Fprintf(&b, "- 来源任务：`%s`\n", repoRel(filepath.Join(ArchiveDestinationFor(taskDir)), repoRoot))
	fmt.Fprintf(&b, "- 归档日期：%s\n", Today())
	fmt.Fprintf(&b, "- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。\n")
	if layer == "" {
		b.WriteString("- 归属层：未归属（清单里没有 `.specrune/spec/` 条目）。\n")
	} else {
		fmt.Fprintf(&b, "- 归属层：`%s`（按 implement.jsonl / check.jsonl 里的 `.specrune/spec/` 条目计数推断）。\n", layer)
	}
	b.WriteString("\n本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。\n")

	if strings.TrimSpace(decision) != "" {
		fmt.Fprintf(&b, "\n## 决策\n\n%s\n", strings.TrimSpace(decision))
	}
	fmt.Fprintf(&b, "\n## 备选方案\n\n%s\n", strings.TrimSpace(alternatives))
	return b.String()
}
