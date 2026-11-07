package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

// cmdHookClaude 是 Claude Code 宿主的注入桥。
//
// 与 hook-serve 的分工：hook-serve 讲 LSP 帧（Pi / OpenCode 的常驻扩展主动
// 发帧复用），hook-claude 讲宿主原生的事件模型——Claude Code 在 SessionStart
// 与 UserPromptSubmit 时 spawn 一个一次性子进程，把事件 JSON 塞进 stdin、
// 读 stdout 作注入块。per-call 哲学与 hook-serve 相同（req:architecture#injection-bridge-process-shape）：每次调用
// 一个新进程，没有状态需要保持新鲜。
//
// 两条铁律（任务 design §3）：
//  1. 恒 exit 0：UserPromptSubmit 的 exit 2 会**拒绝用户的 prompt**，
//     任何失败（坏 JSON、空 session_id、非 SpecRune 目录、内部错误）都
//     只能静默降级——诊断写 stderr（进 Claude Code 的 debug log），
//     stdout 不留一个字。
//  2. 身份持久化：经 CLAUDE_ENV_FILE 同时写入原生 session id 与
//     SPECRUNE_CONTEXT_ID，使后续 Bash CLI 使用事件身份覆盖继承的外层身份。
func (a *App) cmdHookClaude(args []string) error {
	flags := parseArgs(args, "quiet")

	var event struct {
		SessionID     string `json:"session_id"`
		Cwd           string `json:"cwd"`
		HookEventName string `json:"hook_event_name"`
		Prompt        string `json:"prompt"`
	}
	raw, _ := io.ReadAll(a.Stdin)
	if jerr := json.Unmarshal(raw, &event); jerr != nil {
		return a.hookClaudeBail(flags, "stdin 不是合法事件 JSON: %v", jerr)
	}
	sessionID := strings.TrimSpace(event.SessionID)
	if sessionID == "" {
		return a.hookClaudeBail(flags, "事件里没有 session_id")
	}
	if event.HookEventName != "SessionStart" && event.HookEventName != "UserPromptSubmit" {
		// 未装配的其他事件（含 settings 未配的 resume 路径）：静默成功。
		// 前向兼容——新事件名不认识也不该让宿主报错。
		return nil
	}

	root := strings.TrimSpace(event.Cwd)
	if root == "" {
		if dir, derr := os.Getwd(); derr == nil {
			root = dir
		}
	}
	// 从事件 cwd 向上找 .specrune：hook 进程的工作目录不保证是项目根，
	// 子目录里提交的 prompt 也该拿到注入。FindRepoRoot 找不到时返回起点
	// 而不是空串，所以要再验一次项目状态。
	//
	// 非项目与显式禁用（.specrune-disabled）都静默返回：这不是降级，而是
	// 「这个项目不用 SpecRune」的正常选择；往 stderr 写告警会让每个非项目
	// 目录都刷一条噪音。宿主仍按恒 exit 0 语义运行。
	root = specrune.FindRepoRoot(root)
	if specrune.ProjectDisabled(root) {
		return nil
	}

	// 事件身份是权威来源；与原生 CLI 身份使用相同的规范化和哈希规则。
	contextKey := specrune.ResolveContextKeyFull(specrune.ResolveOptions{
		Platform: "claude", PlatformInput: map[string]any{"session_id": sessionID},
		AllowEnvironmentContext: false,
	})

	a.persistClaudeSessionID(sessionID, contextKey)

	var out strings.Builder
	if event.HookEventName == "SessionStart" {
		// 一次性稳定块：会话开始的上下文底座。
		var res ipc.SessionContextResult
		if err := localSessionContext(root, "stable", "", contextKey, false, &res); err == nil && res.Text != "" {
			out.WriteString(res.Text)
		}
	} else {
		// 逐轮：易变上下文 + 工作流面包屑，两者非空才拼。
		var sres ipc.SessionContextResult
		if err := localSessionContext(root, "volatile", "", contextKey, false, &sres); err == nil && sres.Text != "" {
			out.WriteString(sres.Text)
			out.WriteString("\n\n")
		}
		var wres ipc.WorkflowStateResult
		if err := localWorkflowState(root, contextKey, "claude", event.Prompt, "", &wres); err == nil && !wres.Skipped && wres.Block != "" {
			out.WriteString(wres.Block)
		}
	}

	block := strings.TrimRight(out.String(), "\n")
	if block == "" {
		// 没有可注入的内容（无活跃任务、无易变块）是正常态，不是错误。
		return nil
	}
	_, werr := fmt.Fprintln(a.Stdout, block)
	return werr
}

// hookClaudeBail 是 hook-claude 的统一降级出口：诊断进 stderr，exit 0。
//
// quiet（默认关）把 stderr 也压掉——调试时看得到，CI 里安静。
func (a *App) hookClaudeBail(flags *argSet, format string, args ...any) error {
	if !flags.boolFlag("quiet") {
		fmt.Fprintf(a.Stderr, "[specrune] hook-claude 降级: %s\n", fmt.Sprintf(format, args...))
	}
	return nil
}

// claudeEnvSessionVar 是写进 CLAUDE_ENV_FILE 的会话身份变量名。
//
// 必须与 specrune 的 claude 会话环境表（active.go envSessionKeys）一致：
// Bash 工具 source 这个文件后，`specrune task start` 才解析得出
// `claude_<session_id>`。
const claudeEnvSessionVar = "CLAUDE_CODE_SESSION_ID"

// persistClaudeSessionID 把会话身份写进 CLAUDE_ENV_FILE（存在时）。
//
// Claude Code 后续 Bash 工具调用会 source 这个文件——这是 hook 拿到的
// session_id 传给 shell 命令的唯一官方通道。覆盖式幂等：先滤掉历史行再
// 追加本轮值，resume 换了 session_id 也不会积累旧 export（旧行会让
// source 结果取决于文件行序，滤掉是最稳的）。文件不存在/写失败一律跳过：
// 降级是「Bash 里拿不到身份」，不该让注入本身失败。
func (a *App) persistClaudeSessionID(sessionID, contextKey string) {
	envFile := strings.TrimSpace(os.Getenv("CLAUDE_ENV_FILE"))
	if envFile == "" {
		return
	}
	// 值用单引号包裹：宿主给的 session_id 未经清洗（contextKey 走了
	// SanitizeKey，这里防御不对称），含空格/元字符时裸拼会把 export 行
	// 截断甚至执行注入内容。单引号内的单引号按 POSIX 转义。
	safeID := strings.ReplaceAll(sessionID, "'", `'\''`)
	safeKey := strings.ReplaceAll(contextKey, "'", `'\''`)
	line := fmt.Sprintf("export %s='%s'\nexport %s='%s'\n", claudeEnvSessionVar, safeID, specrune.EnvContextID, safeKey)
	var kept []string
	if raw, err := os.ReadFile(envFile); err == nil {
		for l := range strings.SplitSeq(string(raw), "\n") {
			trimmed := strings.TrimSpace(l)
			if trimmed == "" || strings.HasPrefix(trimmed, "export "+claudeEnvSessionVar+"=") || strings.HasPrefix(trimmed, "export "+specrune.EnvContextID+"=") {
				continue
			}
			kept = append(kept, l)
		}
	}
	out := strings.Join(kept, "\n")
	if out != "" {
		out += "\n"
	}
	out += line
	if werr := os.WriteFile(envFile, []byte(out), 0o644); werr != nil {
		// 降级也要可观测（规范：不静默吞）：写不进只影响 Bash 里的会话
		// 身份（task start 会给出拿不到身份的报错），注入本身照常。
		fmt.Fprintf(a.Stderr, "[specrune] hook-claude: 写 %s 失败（Bash 里将拿不到会话身份）: %v\n", envFile, werr)
	}
}

// hookClaudeHelp 打印 hook-claude 的用法（req:cli-contract#cli-self-discovery-contract：帮助路径与 task 同构，
// 不能是死胡同）。文本与命令表的一致性由 help_test 锁死。
func (a *App) hookClaudeHelp() {
	fmt.Fprint(a.Stdout, `specrune hook-claude — Claude Code 宿主的注入桥（内部）

用法:
  specrune hook-claude [--quiet]
                       从 stdin 读事件 JSON（Claude Code 的 hook 协议），
                       按事件把注入块打到 stdout：
                       SessionStart → 会话稳定上下文；
                       UserPromptSubmit → 易变上下文 + 工作流面包屑。
                       任何失败静默退出 0（exit 2 会拒绝用户 prompt）。

  环境里有 CLAUDE_ENV_FILE 时，写入 CLAUDE_CODE_SESSION_ID 与 SPECRUNE_CONTEXT_ID，
  后续 Bash 工具里的 specrune 命令因此拿得到会话身份。

  该命令由 .claude/settings.json 的 hooks 自动调用，无需手动执行。
`)
}
