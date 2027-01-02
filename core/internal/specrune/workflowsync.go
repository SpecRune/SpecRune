package specrune

// 本文件实现 `specrune workflow sync` 的核心：把项目 workflow.md 所属内置
// 模板里缺失的 `[workflow-state:*]` 块追加到文件末尾。
//
// 迁移只做加法：已有块（含用户改过的正文）一个字不动，缺失块按模板顺序
// 追加。第二次运行读到块已齐，计划为空——幂等来自块名判定，不靠注释标记。

import (
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
)

// WorkflowSyncComment 标记 sync 追加的段落。幂等判定只认块名；这行注释是
// 给用户看的，说明这些块是工具补进来的。
const WorkflowSyncComment = "<!-- Added by specrune workflow sync -->"

// WorkflowSyncPlan 描述一次 workflow.md 块补齐计划。
type WorkflowSyncPlan struct {
	Path       string
	TemplateID string   // 本次补齐依据的内置模板（native / tdd）
	Missing    []string // 缺失块名，按所选模板的块顺序
	Append     string   // 将要追加的完整文本；无缺失时为空
}

// HasMissing 报告是否存在缺失块。
func (p *WorkflowSyncPlan) HasMissing() bool { return p != nil && len(p.Missing) > 0 }

// PlanWorkflowSync 读取 `.specrune/workflow.md`，按与当前文件匹配的内置模板
// 顺序列出缺失的 `[workflow-state:*]` 块。只读；workflow.md 不存在时返回
// os.ErrNotExist。
func PlanWorkflowSync(repoRoot string) (*WorkflowSyncPlan, error) {
	path := filepath.Join(disk.WorkflowDir(repoRoot), disk.FileWorkflowMD)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return buildWorkflowSyncPlan(path, string(raw)), nil
}

func buildWorkflowSyncPlan(path, content string) *WorkflowSyncPlan {
	existing := make(map[string]bool)
	for _, blk := range findStateBlocks(content) {
		existing[blk.Name] = true
	}

	tpl := workflowSyncTemplate(content)
	template := tpl.Content
	var missing []string
	var blocks strings.Builder
	for _, blk := range findStateBlocks(template) {
		if existing[blk.Name] {
			continue
		}
		missing = append(missing, blk.Name)
		blocks.WriteString("\n")
		blocks.WriteString(template[blk.Start:blk.End])
		blocks.WriteString("\n")
	}

	plan := &WorkflowSyncPlan{Path: path, TemplateID: tpl.ID, Missing: missing}
	if len(missing) == 0 {
		return plan
	}

	var b strings.Builder
	if strings.HasSuffix(content, "\n") {
		b.WriteString("\n")
	} else {
		b.WriteString("\n\n")
	}
	b.WriteString(WorkflowSyncComment)
	b.WriteString("\n")
	b.WriteString(blocks.String())
	appendText := b.String()
	// 保持原文件行尾：CRLF 文件追加 LF 段会得到混合行尾，编辑器和 diff 都难读。
	if strings.Contains(content, "\r\n") {
		appendText = strings.ReplaceAll(appendText, "\n", "\r\n")
	}
	plan.Append = appendText
	return plan
}

// workflowSyncTemplate 选出与现有 workflow.md 对应的内置模板。
//
// 迁移的目标是 native：旧 native 文件只缺新增块。其它内置变体（tdd）有自己的
// 块集合与步骤编号，把 native 的 inline 块追进去会让 tdd 项目在 dispatch inline
// 时执行 native 的 Phase 2 步骤。判定按块正文逐字命中数投票：改过个别正文的
// native 仍会因其余块命中而选中 native；正文全改的 tdd 由标题兜底；标题也
// 改过才回到 native——它是 sync 的默认目标。
func workflowSyncTemplate(content string) WorkflowTemplate {
	blocks := findStateBlocks(content)
	firstLine := workflowFirstLine(content)
	templates := WorkflowTemplates()
	best := templates[0]
	bestScore := -1
	for _, tpl := range templates {
		tplBlocks := findStateBlocks(tpl.Content)
		score := 0
		for _, blk := range blocks {
			for _, tb := range tplBlocks {
				if blk.Name == tb.Name && strings.TrimSpace(blk.Body) == strings.TrimSpace(tb.Body) {
					score++
					break
				}
			}
		}
		// 标题是最后一道区分：用户把 tdd 的正文全改掉时，块正文投票会平票，
		// 但标题通常仍在。标题也改过就回到 native——它是 sync 的默认目标。
		if firstLine != "" && firstLine == workflowFirstLine(tpl.Content) {
			score++
		}
		if score > bestScore {
			best, bestScore = tpl, score
		}
	}
	return best
}

// workflowFirstLine 返回文本的第一个非空行（去掉首尾空白）。
func workflowFirstLine(content string) string {
	for line := range strings.SplitSeq(content, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// ApplyWorkflowSync 重新读取文件并把缺失块追加到末尾，返回实际执行后的计划。
//
// 重新读取而不是复用调用方先前算好的计划：update 可能刚用模板覆盖过
// workflow.md，那时旧计划里的「缺失」已经不存在，盲目追加会造成重复块。
func ApplyWorkflowSync(repoRoot string) (*WorkflowSyncPlan, error) {
	plan, err := PlanWorkflowSync(repoRoot)
	if err != nil {
		return nil, err
	}
	if !plan.HasMissing() {
		return plan, nil
	}
	raw, err := os.ReadFile(plan.Path)
	if err != nil {
		return nil, err
	}
	if err := disk.WriteFileAtomic(plan.Path, []byte(string(raw)+plan.Append), 0o644); err != nil {
		return nil, err
	}
	return plan, nil
}
