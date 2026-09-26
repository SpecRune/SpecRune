package daemon

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"specrune/internal/ipc"
)

// emitLine 返回一条「往标准输出打一行」的跨平台命令。
//
// 不用 `echo {"type":"result"}` 这种写法：Windows 上 exec 会按自己那套规则
// 给参数里的引号加转义（`"foo"` → `\"foo\"`），而 `cmd` 的 echo 不做反转义，
// 于是子进程吐出来的是 `{\"type\":\"result\"}`——不是合法 JSON。那会让
// 「我用 echo 造的事件」本身变成测试要排查的第一个 bug。
// 写成临时文件再 type / cat，绕开一切引号问题。
//
// 平台分支收在这里，剩下的用例就只剩「子代理到底算成功还是失败」这一件
// 事——那才是这个测试要守的东西。
func emitLine(t *testing.T, line string) (string, []string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(p, []byte(line+"\n"), 0o644); err != nil {
		t.Fatalf("写子代理输出文件失败: %v", err)
	}
	if runtime.GOOS == "windows" {
		return "cmd", []string{"/c", "type", p}
	}
	return "cat", []string{p}
}

// awaitEntry 派发一个子代理并等到它结束，返回最终条目。
func awaitEntry(t *testing.T, m *SubagentManager, cmd string, args []string) ipc.SubagentEntry {
	t.Helper()
	res, err := m.Spawn(context.Background(), ipc.SubagentSpawnParams{
		Role:    "check",
		Command: cmd,
		Args:    args,
	}, "")
	if err != nil {
		t.Fatalf("派发失败: %v", err)
	}
	out, err := m.Await(context.Background(), res.ID, 10*time.Second)
	if err != nil {
		t.Fatalf("等待子代理结束失败: %v", err)
	}
	return out.Entry
}

func newTestManager() *SubagentManager {
	return NewSubagentManager(log.New(io.Discard, "", 0))
}

// TestSubagentExitCodeZeroWithoutAgentEndIsFailure 锁住 §4.5 的核心要求：
// 退出码为 0 但事件流里没有 agent_end 时判定为失败。
//
// 这条用例对应上游 #625 / #626——「子进程退出码 0 但实际失败被误判成功」。
// 它也是 M4 的验收标准，所以这里刻意用最简单的场景：一句话都没说完就
// 体面退出。如果这种都算成功，那「子代理跑完了」对用户就没有任何意义。
func TestSubagentExitCodeZeroWithoutAgentEndIsFailure(t *testing.T) {
	m := newTestManager()
	cmd, args := emitLine(t, `{"type":"message","content":[{"type":"text","text":"partial"}]}`)

	entry := awaitEntry(t, m, cmd, args)

	if entry.State != "failed" {
		t.Fatalf("退出码 0 但无 agent_end，应判失败，实际 state=%s message=%q", entry.State, entry.Message)
	}
	if entry.AgentEnded {
		t.Fatalf("没有 agent_end 事件，AgentEnded 不应为 true")
	}
	if entry.ExitCode != nil && *entry.ExitCode != 0 {
		t.Fatalf("本用例的退出码必须是 0（否则测的不是那个坑），实际 %d", *entry.ExitCode)
	}
	// 失败原因要带得上诊断信息：只知道「失败了」而不知道「它到底说了什么」
	// 会让人重新跑一遍去复现，而长任务的重跑成本很高。
	if entry.Message == "" || !strings.Contains(entry.Message, "agent_end") {
		t.Fatalf("失败原因应说明「没有 agent_end」并附摘要，实际: %q", entry.Message)
	}
}

// TestSubagentEndsSuccessfullyWithEndedAlias 是上面那条的正面对照：
// 事件流报了结束且退出码 0 才算成功。事件刻意用 result 别名而非真实流的
// agent_end——真实事件已由 TestSubagentEndsWithRealPiAgentEnd 端到端覆盖，
// 这里守住 result/done 等兼容别名（自定义 --command 输出）也能驱动结束判定。
func TestSubagentEndsSuccessfullyWithEndedAlias(t *testing.T) {
	m := newTestManager()
	cmd, args := emitLine(t, `{"type":"result","text":"all good"}`)

	entry := awaitEntry(t, m, cmd, args)

	if entry.State != "succeeded" {
		t.Fatalf("有 agent_end 且退出码 0 应判成功，实际 state=%s message=%q", entry.State, entry.Message)
	}
	if !entry.AgentEnded {
		t.Fatalf("事件流里有 agent_end，AgentEnded 应为 true")
	}
}

// TestSubagentEndsWithRealPiAgentEnd 锁住 Pi `--mode json` 的真实结束事件：
// 真实流里没有 result/done，会话结束是 {"type":"agent_end"}。曾经它被
// 当成普通进度，每次成功的子代理都被误判为失败（退出码 0 但「没有」
// agent_end）——这条用例就是那次事故的回归。
func TestSubagentEndsWithRealPiAgentEnd(t *testing.T) {
	m := newTestManager()
	cmd, args := emitLine(t, `{"type":"agent_end","messages":[],"willRetry":false}`)

	entry := awaitEntry(t, m, cmd, args)

	if entry.State != "succeeded" {
		t.Fatalf("真实 agent_end 事件且退出码 0 应判成功，实际 state=%s message=%q", entry.State, entry.Message)
	}
	if !entry.AgentEnded {
		t.Fatalf("收到 agent_end，AgentEnded 应为 true")
	}
}

// TestParsePiEventClassifiesRealPiStream 对照 docs/json.md 的真实事件流，
// 防止解析器再漂回凭想象写的类型表。
func TestParsePiEventClassifiesRealPiStream(t *testing.T) {
	cases := []struct {
		line string
		evt  string
	}{
		{`{"type":"agent_start"}`, "progress"},
		{`{"type":"turn_start"}`, "progress"},
		{`{"type":"message_update","assistantMessageEvent":{"type":"text_delta"}}`, "progress"},
		{`{"type":"agent_end","messages":[]}`, "ended"},
		{`{"type":"message_end","message":{"role":"user","content":"task"}}`, "message"},
		{`{"type":"tool_execution_start","toolCallId":"c1","toolName":"bash","args":{}}`, "tool"},
	}
	for _, tc := range cases {
		got := parsePiEvent("id", "check", tc.line)
		if got.Event != tc.evt {
			t.Errorf("%s -> %s, want %s", tc.line, got.Event, tc.evt)
		}
	}
}

// TestAssistantTextExtractsPiMessageEnd 锁住回复正文的真实信封：
// assistant 正文在 message_end 的 message 字段里，且 user 消息必须被滤掉，
// 否则任务描述会被当成子代理的回复返回给派发方。
func TestAssistantTextExtractsPiMessageEnd(t *testing.T) {
	assistant := `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"check report"}]}}`
	if got := assistantText(assistant); got != "check report" {
		t.Fatalf("assistant 正文提取失败, got %q", got)
	}
	user := `{"type":"message_end","message":{"role":"user","content":"the task description"}}`
	if got := assistantText(user); got != "" {
		t.Fatalf("user 消息不应累积为回复, got %q", got)
	}
}

// TestSubagentFailureEventFailsDespiteZeroExit 覆盖「体面地失败」：
// 事件流里明确报了失败，进程却优雅退出（0）。
func TestSubagentFailureEventFailsDespiteZeroExit(t *testing.T) {
	m := newTestManager()
	cmd, args := emitLine(t, `{"type":"error","message":"tool rejected"}`)

	entry := awaitEntry(t, m, cmd, args)

	if entry.State != "failed" {
		t.Fatalf("事件流里有失败事件就应判失败，实际 state=%s", entry.State)
	}
	if entry.AgentEnded {
		t.Fatalf("没有 agent_end 事件，AgentEnded 不应为 true")
	}
}

// TestSubagentNonZeroExitIsFailure 保证老路径没有被新判定带偏：
// 非零退出码仍然是失败。
func TestSubagentNonZeroExitIsFailure(t *testing.T) {
	m := newTestManager()
	cmd, args := exitCode1()

	entry := awaitEntry(t, m, cmd, args)

	if entry.State != "failed" {
		t.Fatalf("非零退出码应判失败，实际 state=%s", entry.State)
	}
}

func exitCode1() (string, []string) {
	if runtime.GOOS == "windows" {
		return "cmd", []string{"/c", "exit 1"}
	}
	return "sh", []string{"-c", "exit 1"}
}
