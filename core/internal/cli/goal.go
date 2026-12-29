package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"specrune/internal/goalguard"
)

var goalSubcommands = []string{"pin", "status", "release", "finish", "archive", "recover", "hook"}

func (a *App) goalHelp() error {
	_, err := fmt.Fprintln(a.Stdout, `specrune goal — Codex 原生 Goal 守卫

  specrune goal pin --ref <任务>       绑定当前线程、工作树和任务
  specrune goal status [--ref <任务>]  核对现有回执
  specrune goal release --ref <任务>   解除守卫，保留任务
  specrune goal finish --ref <任务>    核对评审后完成任务
  specrune goal archive --ref <任务>   归档并核对提交
  specrune goal recover --ref <任务>   对账，不重复执行中断的写入
  specrune goal hook                   从 stdin 读取 Codex Bash PreToolUse 事件

仅支持 macOS 和 Linux。在 Git 工作树根目录运行，--ref 使用完整的 .specrune/tasks/<目录名>。
执行前须取得相应授权。help、-h、--help 显示本帮助。`)
	return err
}

func (a *App) cmdGoal(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		return a.goalHelp()
	}
	action := args[0]
	if !slices.Contains(goalSubcommands, action) && action != "_install-lock" && action != "_stage" {
		return usagef("未知 goal 子命令 %q（可选 %s）", action, strings.Join(goalSubcommands, "、"))
	}
	flags := parseArgs(args[1:], "help", "h")
	if flags.boolFlag("help", "h") || !flags.sawDashDash && len(flags.positional) == 1 && flags.arg(0) == "help" {
		return a.goalHelp()
	}
	if (action == "_install-lock" || action == "_stage" || action == "hook") && len(args) != 1 {
		return usagef("用法: specrune goal %s", action)
	}
	switch action {
	case "_stage":
		return goalguard.RunStage(a.Stdout)
	case "hook":
		// Keep the strict, whole-event decoder. A stalled or malformed event
		// must neither delay the tool nor write a late denial.
		input := a.Stdin
		decision, err := waitCodexHook("PreToolUse", codexHookInputBudget, func() (string, error) {
			raw, err := decodeCodexHookObject(input, true)
			if err != nil {
				return "", err
			}
			var out strings.Builder
			goalguard.RunHook(raw, &out)
			return out.String(), nil
		})
		if err != nil || decision == "" {
			return nil
		}
		setStdioWriteDeadline(a.Stdout, time.Now().Add(time.Second))
		_, err = io.WriteString(a.Stdout, decision)
		return err
	case "_install-lock":
		if err := goalguard.InstallLock(); err != nil {
			return fmt.Errorf("无法取得 Goal 安装锁，请检查工作树及并发操作: %w", err)
		}
		_, err := fmt.Fprintln(a.Stdout, "locked")
		return err
	}
	ref := flags.flag("ref")
	if action != "status" || len(args) != 1 {
		if len(flags.positional) != 0 || len(flags.bools) != 0 || len(flags.flags) != 1 ||
			len(flags.multi("ref")) != 1 || flags.sawDashDash || !goalguard.ValidRef(ref) {
			return usagef("用法: specrune goal %s --ref .specrune/tasks/<目录名>", action)
		}
	}
	result := goalguard.Request(action, ref)
	if err := json.NewEncoder(a.Stdout).Encode(result); err != nil {
		return err
	}
	if result["ok"] != true {
		return &silentExit{code: 1}
	}
	return nil
}
