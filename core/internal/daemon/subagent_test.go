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

// TestSubagentEndsSuccessfullyWithAgentEnd 是上面那条的正面对照：
// 有 agent_end 时退出码 0 才算成功。
func TestSubagentEndsSuccessfullyWithAgentEnd(t *testing.T) {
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
