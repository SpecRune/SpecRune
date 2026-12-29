package cli

import (
	"crypto/sha256"
	"fmt"
	"io"
	"slices"

	"specrune/internal/specrune"
)

func goalInputHelp() string {
	return "goal-input <criteria|scope|workflow|review> --stdin [--json]"
}

// 解析调用方已经核实来源的原文，不再次定位工作树、读取任务或触发会话操作。
func (a *App) taskGoalInput(args []string) error {
	flags := parseArgs(args, "stdin", "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	kind := flags.arg(0)
	if len(flags.positional) != 1 || !slices.Contains([]string{"criteria", "scope", "workflow", "review"}, kind) ||
		!flags.boolFlag("stdin") || len(flags.flags) != 0 {
		return usagef("用法: specrune task %s", goalInputHelp())
	}
	for name := range flags.bools {
		if name != "stdin" && name != "json" {
			return usagef("task goal-input 只接受 --stdin 和 --json")
		}
	}
	if a.Stdin == nil {
		return fmt.Errorf("缺少文档输入")
	}
	raw, err := io.ReadAll(io.LimitReader(a.Stdin, specrune.GoalInputLimit+1))
	if err != nil {
		return fmt.Errorf("读取文档失败: %w", err)
	}
	if err := specrune.ValidateGoalInput(raw); err != nil {
		return err
	}
	text := string(raw)
	out := map[string]any{"version": 1, "kind": kind, "digest": fmt.Sprintf("%x", sha256.Sum256(raw))}
	var summary string
	switch kind {
	case "criteria":
		items, err := specrune.GoalCriteria(text)
		if err != nil {
			return err
		}
		out["criteria"] = items
		summary = fmt.Sprintf("验收项 %d 条", len(items))
	case "scope":
		scope := fmt.Sprintf("%x", sha256.Sum256([]byte(specrune.GoalPRDScope(text))))
		out["scope"] = scope
		summary = "任务范围摘要 " + scope
	case "workflow":
		if err := specrune.ValidateGoalWorkflow(text); err != nil {
			return err
		}
		out["valid"] = true
		summary = "工作流引用有效"
	case "review":
		approved := specrune.GoalReviewApproved(text)
		out["approved"] = approved
		summary = "未确认最终评审通过"
		if approved {
			summary = "最终评审通过"
		}
	}
	if flags.boolFlag("json") {
		return a.printJSON(out)
	}
	_, err = fmt.Fprintln(a.Stdout, summary)
	return err
}
