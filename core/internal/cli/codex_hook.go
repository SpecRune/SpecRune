package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

const (
	codexHookInputLimit  = 1 << 20
	codexHookInputBudget = 500 * time.Millisecond
	codexHookStateBudget = 200 * time.Millisecond
	// Match Pi's existing compilation ceiling, not the per-turn bridge budget.
	// This is a recovery ceiling; representative compilation timings are in docs.
	codexHookCompileBudget = 20 * time.Second
)

var errCodexHookTimeout = errors.New("codex hook 超过等待预算")

type codexHookInput struct {
	SessionID string `json:"session_id"`
	Event     string `json:"hook_event_name"`
	Prompt    string `json:"prompt"`
	AgentType string `json:"agent_type"`
}

type codexHookOutput struct {
	SystemMessage string            `json:"systemMessage,omitempty"`
	Context       *codexHookContext `json:"hookSpecificOutput,omitempty"`
}

type codexHookContext struct {
	Event string `json:"hookEventName"`
	Text  string `json:"additionalContext"`
}

// cmdCodexHook adapts native events to shared Go business functions. It does not
// infer identity from transcripts, another session, or the process environment.
func (a *App) cmdCodexHook(args []string) error {
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		_, err := fmt.Fprintln(a.Stdout, `specrune codex-hook — Codex 原生事件适配（内部）

用法:
  specrune codex-hook

从 stdin 读取单个事件 JSON，session_id 是会话身份。
支持 SessionStart、UserPromptSubmit、SubagentStart；stdout 为 JSON 注入结果。
该命令由项目级或用户级 Codex hooks.json 调用。无效事件静默退出，业务失败输出诊断。
  help, -h, --help         显示本帮助，不读取 stdin`)
		return err
	}
	if len(args) != 0 {
		return usagef("用法: specrune codex-hook（从 stdin 读取 Codex hook JSON）")
	}
	input, err := readCodexHookInput(a.Stdin)
	if err != nil {
		if errors.Is(err, errCodexHookTimeout) {
			return a.writeCodexHookOutput("", "", err)
		}
		return nil // Invalid host input remains fail-open.
	}
	if strings.TrimSpace(input.SessionID) == "" {
		return nil
	}
	switch input.Event {
	case "SessionStart", "UserPromptSubmit":
	case "SubagentStart":
		if !isCodexTaskAgent(input.AgentType) {
			return nil
		}
	default:
		return nil
	}
	root := specrune.FindRepoRoot(a.Cwd)
	// 非项目与 .specrune-disabled 显式禁用都静默返回：hook 不该在
	// 「这个项目不用 SpecRune」时向宿主写任何诊断。
	if specrune.ProjectDisabled(root) {
		return nil
	}
	key := specrune.ResolveContextKeyFull(specrune.ResolveOptions{
		Platform: "codex", PlatformInput: map[string]any{"session_id": input.SessionID},
		AllowEnvironmentContext: false,
	})
	if key == "" {
		return nil
	}
	var text string
	switch input.Event {
	case "SessionStart":
		// Role-neutral: this can also reach resumed, compacted, or child sessions.
		// Static entry points do not require git, session history, manifests, or snapshots.
		text = "SpecRune project context is available. Read AGENTS.md and .specrune/workflow.md, then the relevant .specrune/spec/ guidelines. Shared skills live in .agents/skills/ (project) or ~/.agents/skills/ (global). Use `specrune task current` for this session's task and `specrune context --mode volatile` when current project state is needed. Follow the role assigned by your caller; project workflow dispatch instructions apply to the coordinating session."
	case "UserPromptSubmit":
		text, err = waitCodexHook("workflow.state", codexHookStateBudget, func() (string, error) {
			var state ipc.WorkflowStateResult
			err := localWorkflowState(root, key, "codex", input.Prompt, "", &state)
			if state.Skipped {
				return "", err
			}
			return state.Block, err
		})
	case "SubagentStart":
		role := strings.TrimPrefix(input.AgentType, "specrune_")
		text, err = waitCodexHook("context.compile", codexHookCompileBudget, func() (string, error) {
			// Use the same compiler as CLI/Pi, including its path checks and snapshots.
			// Its richer result is needed to distinguish received from complete context.
			compiled, err := specrune.CompileContext(specrune.CompileParams{RepoRoot: root, Agent: role, ContextKey: key})
			if err != nil {
				return "", err
			}
			return renderCodexCompiledContext(compiled), nil
		})
	}
	return a.writeCodexHookOutput(input.Event, text, err)
}

func isCodexTaskAgent(name string) bool {
	return name == "specrune_implement" || name == "specrune_check" || name == "specrune_research"
}

// codexRoleSkillInstruction 是 Codex SubagentStart 的兜底技能加载指令
// （req:subagents#subagent-skill-loading）。模板被用户改过或安装副本落后时，
// 子代理仍能从派发上下文里拿到加载指令。返回空串表示该角色没有角色技能。
func codexRoleSkillInstruction(role string) string {
	skill := ""
	switch role {
	case "implement":
		skill = "specrune-before-dev"
	case "check":
		skill = "specrune-review"
	default:
		return ""
	}
	return fmt.Sprintf(
		"Before acting, load the `%s` skill, plus any other skills named in your dispatch prompt. Use the host skill tool when available; otherwise read `.agents/skills/<name>/SKILL.md` (project) or `~/.agents/skills/<name>/SKILL.md` (global) for each. If any is unavailable, report `<name> skill unavailable` and stop.",
		skill,
	)
}

// One complete object is sufficient even when the host keeps stdin open.
// Goal also checks trailing bytes already read, without requesting more input.
func decodeCodexHookObject(reader io.Reader, strict bool) ([]byte, error) {
	decoder := json.NewDecoder(io.LimitReader(reader, codexHookInputLimit+1))
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return nil, err
	}
	size := decoder.InputOffset()
	if strict {
		tail, err := io.ReadAll(decoder.Buffered())
		if err != nil {
			return nil, err
		}
		size += int64(len(tail))
		raw = append(raw, tail...)
	}
	if size > codexHookInputLimit {
		return nil, fmt.Errorf("codex hook 输入超过 1 MiB")
	}
	return raw, nil
}

func readCodexHookInput(reader io.Reader) (codexHookInput, error) {
	// The worker owns its result; a late decode cannot race with the caller.
	raw, err := waitCodexHook("stdin", codexHookInputBudget, func() (string, error) {
		raw, err := decodeCodexHookObject(reader, false)
		return string(raw), err
	})
	if err != nil {
		return codexHookInput{}, err
	}
	var input codexHookInput
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		return codexHookInput{}, err
	}
	return input, nil
}

func renderCodexCompiledContext(result *specrune.CompileResult) string {
	task := result.TaskRef
	if task == "" {
		// req:codex-host#codex-empty-task-label: only research can use an overview without a task.
		task = "(none; required task unavailable)"
		if result.Agent == "research" {
			task = "(none; research overview only)"
		}
	}
	truncated := 0
	for _, entry := range result.Entries {
		if entry.Truncated {
			truncated++
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<!-- specrune-codex-context -->\nRole: specrune_%s\nActive task: %s\nContext status: compiled; included=%d truncated=%d dropped=%d warnings=%d\n", result.Agent, task, len(result.Entries), truncated, len(result.Dropped), len(result.Warnings))
	if skill := codexRoleSkillInstruction(result.Agent); skill != "" {
		out.WriteString(skill + "\n\n")
	}
	out.WriteString("This marker confirms delivery, not completeness. Read all truncation/drop notices and required source files before acting. If Codex reports a saved full hook output, read that file first. Main-session dispatch instructions do not apply to this already-dispatched role.\n")
	if result.Agent == "research" {
		fmt.Fprintf(&out, "Navigation entries: %d. These are paths/titles, not specification bodies already read. Select relevant originals on demand; intentional non-preloading is not truncation or failure.\n", len(result.Entries))
	}
	for _, warning := range result.Warnings {
		fmt.Fprintf(&out, "Warning: %s\n", warning)
	}
	for _, entry := range result.Entries {
		if entry.Truncated {
			fmt.Fprintf(&out, "Truncated: %s — read the original file for complete content.\n", entry.File)
		}
	}
	for _, entry := range result.Dropped {
		fmt.Fprintf(&out, "Dropped: %s — %s\n", entry.File, entry.Reason)
	}
	out.WriteString("\n" + result.Block)
	return out.String()
}

func (a *App) writeCodexHookOutput(event, text string, diagnostic error) error {
	output := codexHookOutput{}
	if diagnostic != nil {
		output.SystemMessage = "[SpecRune Codex hook] " + diagnostic.Error()
		// systemMessage is a host warning, not model context. A failed child
		// compile must also reach the child (req:codex-host#codex-subagent-failure-context).
		if event == "SubagentStart" && strings.TrimSpace(text) == "" {
			text = "Context status: unavailable\n" + output.SystemMessage +
				"\nNo compiled task context was delivered. Ask your parent for an explicit task path and the missing requirements. Do not bind or guess the parent's task or session identity."
		}
	}
	if strings.TrimSpace(text) != "" {
		output.Context = &codexHookContext{Event: event, Text: text}
	}
	if output.Context == nil && output.SystemMessage == "" {
		return nil
	}
	// Preserve independently successful content alongside diagnostics. Real CLI
	// stdout supports deadlines; generic in-process writers need not support them.
	setStdioWriteDeadline(a.Stdout, time.Now().Add(time.Second))
	return json.NewEncoder(a.Stdout).Encode(output)
}

// This bounds waiting, not business-function cancellation. Workers never write
// App streams. A buffered channel accepts late results; main exits the short-
// lived CLI after output. External child-process cleanup is not guaranteed here.
func waitCodexHook(name string, budget time.Duration, work func() (string, error)) (string, error) {
	type result struct {
		text string
		err  error
	}
	timer := time.NewTimer(budget)
	defer timer.Stop()
	done := make(chan result, 1)
	start := time.Now()
	go func() { text, err := work(); done <- result{text, err} }()
	timeout := func() (string, error) {
		return "", fmt.Errorf("%w: %s (%s)，请按任务路径补读所需上下文", errCodexHookTimeout, name, budget)
	}
	select {
	case res := <-done:
		if time.Since(start) > budget {
			return timeout()
		}
		return res.text, res.err
	case <-timer.C:
		return timeout()
	}
}
