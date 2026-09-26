package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"specrune/internal/ipc"
)

// SubagentManager 管理子代理运行实例。
//
// 为什么放在守护进程里而不是让扩展自己 fork：子代理的**可观测性**是
// 本项目的一等目标。派发方（编辑器扩展、CLI）可能是短命的，而一次
// implement 子代理要跑几分钟；把生命周期交给守护进程，客户端断开、
// 编辑器重启都不会让运行中的子代理变成无人观察的孤儿进程。
type SubagentManager struct {
	logger *log.Logger

	mu   sync.Mutex
	runs map[string]*subagentRun
	seq  int64
	// notify 由外部替换为广播函数（server 起来后才能拿到连接表）
	notify func(ipc.SubagentEvent)
}

type subagentRun struct {
	entry  ipc.SubagentEntry
	cmd    *exec.Cmd
	cancel context.CancelFunc
	mu     sync.Mutex
	events []ipc.SubagentEvent
	// output 累积子代理的最终回复文本。
	//
	// 单独存而不是从 events 里拼：事件里的 Detail 会被截断到 2000 字符
	// （为了看板不炸），而派发方需要的是完整回复。两边的需求不同，
	// 用一份数据同时满足只会让其中一边失真。
	output strings.Builder
	done   chan struct{}
	// readers 等两个输出消费 goroutine（stdout / stderr）跑完。
	//
	// 判定前必须等它们：**进程退出不等于它的输出已经被解析**。最后一行
	// agent_end 可能还躺在 scanner 的缓冲里，此刻就去判定，一次成功的
	// 子代理会被判成「退出码 0 但没有 agent_end」——在 Windows 上这不是
	// 理论风险，而是稳定复现（内核报告进程退出的时机早于管道数据到齐）。
	readers sync.WaitGroup

	// agentEnded 标记事件流里出现过结束事件：Pi `--mode json` 的真实结束
	// 事件是 agent_end，result/done/completed 只是为自定义 --command 的输出
	// 保留的兼容别名，真实流里不出现；sawFailure 标记出现过显式的失败事件。
	//
	// 为什么结束判定要靠这两个标记而不是退出码：上游 #625 / #626 的全部
	// 教训就是「退出码 0 但什么都没干」。子进程可能在拿到任務后立刻优雅
	// 退出（0），也可能把错误写进事件流再退出 0——两种情况下 exit code
	// 都说成功，而任务实际上一次工具都没跑完。
	agentEnded bool
	sawFailure bool
}

// mark 记录「我们真的看到了 agent_end」这件事。
func (r *subagentRun) markEnded() {
	r.mu.Lock()
	r.agentEnded = true
	r.mu.Unlock()
}

func (r *subagentRun) markFailed() {
	r.mu.Lock()
	r.sawFailure = true
	r.mu.Unlock()
}

func (r *subagentRun) hasEnded() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.agentEnded
}

func (r *subagentRun) hasFailureEvent() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sawFailure
}

// digest 返回最近若干条事件的紧凑摘要，作为失败原因附带的诊断信息。
//
// 只给摘要而不是整条事件流：失败信息最终会显示在 TUI 与看板的格子里，
// 一份几 MB 的原始 JSON 流既看不了，也会把它们撑爆。真要深挖就去翻
// `subagent.list` 的事件列表。
func (r *subagentRun) digest() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	const keep = 6
	evs := r.events
	if len(evs) > keep {
		evs = evs[len(evs)-keep:]
	}
	parts := make([]string, 0, len(evs))
	for _, e := range evs {
		d := strings.TrimSpace(e.Detail)
		if n := len([]rune(d)); n > 120 {
			d = string([]rune(d)[:120]) + "…"
		}
		if d == "" {
			parts = append(parts, e.Event)
		} else {
			parts = append(parts, e.Event+": "+d)
		}
	}
	if len(parts) == 0 {
		return "事件流为空"
	}
	return strings.Join(parts, " | ")
}

// appendOutput 累积一段回复文本。
func (r *subagentRun) appendOutput(text string) {
	if text == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.output.Len() > 0 {
		r.output.WriteString("\n")
	}
	r.output.WriteString(text)
}

// Output 返回累积的回复文本。
func (r *subagentRun) Output() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.output.String()
}

// snapshot 返回条目的当前副本（含实时事件计数）。
func (r *subagentRun) snapshot() ipc.SubagentEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entry
	e.TurnCount = len(r.events)
	return e
}

// SubagentOutcome 是一次「等待到结束」的完整结果。
type SubagentOutcome struct {
	Entry  ipc.SubagentEntry `json:"entry"`
	Output string            `json:"output"`
}

// NewSubagentManager 构造管理器。
func NewSubagentManager(logger *log.Logger) *SubagentManager {
	return &SubagentManager{logger: logger, runs: map[string]*subagentRun{}}
}

// SetNotifier 设置事件广播函数。
func (m *SubagentManager) SetNotifier(fn func(ipc.SubagentEvent)) {
	m.mu.Lock()
	m.notify = fn
	m.mu.Unlock()
}

func (m *SubagentManager) emit(ev ipc.SubagentEvent) {
	m.mu.Lock()
	fn := m.notify
	run := m.runs[ev.ID]
	m.mu.Unlock()

	if run != nil {
		run.mu.Lock()
		run.events = append(run.events, ev)
		if len(run.events) > 200 {
			run.events = run.events[len(run.events)-200:]
		}
		run.mu.Unlock()
	}
	if fn != nil {
		fn(ev)
	}
}

// SpawnResult 是派发结果。
type SpawnResult struct {
	ID    string `json:"id"`
	Role  string `json:"role"`
	PID   int    `json:"pid"`
	State string `json:"state"`
	// SnapshotID 是本次派发那份注入快照的 ID。
	//
	// 它不塞进 State 里：State 是「运行态」这一列，混进一个快照标识会让
	// 客户端的 switch 判断静默走偏——一个字段承担两种语义，迟早有人读错。
	SnapshotID string `json:"snapshotId,omitempty"`
}

// Spawn 启动一个子代理。
//
// `request.Command` 为空时走内置的 Pi 派发路径（本项目的主平台）；
// 显式给出命令时按原样执行——这条路径同时是测试入口与「用户自己的
// 代理」逃生口，因此它不做任何平台特定的包装。
func (m *SubagentManager) Spawn(ctx context.Context, request ipc.SubagentSpawnParams, prompt string) (*SpawnResult, error) {
	if strings.TrimSpace(request.Role) == "" {
		return nil, fmt.Errorf("缺少 role（implement / check / research）")
	}

	runCtx := ctx
	var cancel context.CancelFunc
	if request.TimeoutMS > 0 {
		runCtx, cancel = context.WithTimeout(ctx, time.Duration(request.TimeoutMS)*time.Millisecond)
	} else {
		runCtx, cancel = context.WithCancel(ctx)
	}

	cmd, err := buildSubagentCommand(runCtx, request, prompt)
	if err != nil {
		cancel()
		return nil, err
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("启动子代理失败: %w", err)
	}

	m.mu.Lock()
	m.seq++
	id := fmt.Sprintf("%s-%d-%d", request.Role, time.Now().Unix(), m.seq)
	m.mu.Unlock()

	run := &subagentRun{
		entry: ipc.SubagentEntry{
			ID:        id,
			Role:      request.Role,
			TaskRef:   request.TaskRef,
			PID:       cmd.Process.Pid,
			State:     "running",
			StartedAt: time.Now().UTC().Format(time.RFC3339),
		},
		cmd:    cmd,
		cancel: cancel,
		done:   make(chan struct{}),
	}

	m.mu.Lock()
	m.runs[id] = run
	m.mu.Unlock()

	m.emit(ipc.SubagentEvent{ID: id, Role: request.Role, Event: "started", Detail: fmt.Sprintf("pid=%d", cmd.Process.Pid)})

	run.readers.Add(2)
	go func() {
		defer run.readers.Done()
		m.consume(id, run, stdout, false)
	}()
	go func() {
		defer run.readers.Done()
		m.consume(id, run, stderr, true)
	}()
	go m.wait(id, run, runCtx)

	return &SpawnResult{ID: id, Role: request.Role, PID: cmd.Process.Pid, State: "running"}, nil
}

// consume 逐行读取子进程输出。
//
// Pi 的 `--mode json` 输出是逐行 JSON。未知行不丢弃而是作为 raw 消息上报：
// 一个「只认识已知字段」的解析器会把升级后新增的事件类型全部吃掉，
// 而那种「事件莫名消失」最难排查。
func (m *SubagentManager) consume(id string, run *subagentRun, r io.Reader, isStderr bool) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if isStderr {
			m.emit(ipc.SubagentEvent{ID: id, Role: run.entry.Role, Event: "progress", Detail: line})
			continue
		}
		ev := parsePiEvent(id, run.entry.Role, line)
		// 回复正文单独累积一份未截断的：emit 出去的 detail 要小，
		// 派发方拿到的正文要完整。
		if ev.Event == "message" {
			run.appendOutput(assistantText(line))
		}
		// 结束信号要在事件进入广播之前就落到 run 上：wait() 与这里的
		// 时序是并行的，晚一步就可能读到「进程已退出、标记还没設」的中间态。
		switch ev.Event {
		case "ended":
			run.markEnded()
		case "failed":
			run.markFailed()
		}
		m.emit(ev)
	}
}

// assistantText 从一行 Pi JSON 输出里取 assistant 回复正文；不是回复行时返回空串。
//
// Pi `--mode json` 的真实形态是 {"type":"message_end","message":{"role":
// "assistant","content":[...]}——正文藏在 message 字段里，且 user 消息
// 也是同样的信封，必须按 role 过滤，否则把任务描述当成回复累积。
func assistantText(line string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(line), &obj); err != nil {
		return ""
	}
	switch firstString(obj, "type", "event", "kind") {
	case "message", "assistant", "text", "output":
		return extractText(obj)
	case "message_end":
		if inner, ok := obj["message"].(map[string]any); ok {
			if firstString(inner, "role") == "assistant" {
				return extractText(inner)
			}
		}
	}
	return ""
}

// Await 阻塞等待指定实例结束，返回最终状态与完整输出。
//
// timeout <= 0 表示一直等下去。调用方应当自己带上超时：一个不会返回的
// 等待比一次明确的超时失败糟糕得多。
func (m *SubagentManager) Await(ctx context.Context, id string, timeout time.Duration) (*SubagentOutcome, error) {
	m.mu.Lock()
	run := m.runs[id]
	m.mu.Unlock()
	if run == nil {
		return nil, fmt.Errorf("找不到子代理运行实例: %s", id)
	}

	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	select {
	case <-run.done:
	case <-ctx.Done():
		return nil, fmt.Errorf("等待子代理结束超时: %s", id)
	}

	return &SubagentOutcome{Entry: run.snapshot(), Output: run.Output()}, nil
}

// parsePiEvent 把子代理输出的一行转成统一事件。
//
// 事件类型以 Pi `--mode json` 的真实输出为准（docs/json.md）：会话结束
// 是 `agent_end`，单个回答完成是 `message_end`，逐 token 进度是
// `message_update`。早先凭想象写的 `result`/`done` 在真实流里从未出现，
// 导致 agent_end 被当普通进度、每次成功的子代理都被误判为失败。
func parsePiEvent(id, role, line string) ipc.SubagentEvent {
	ev := ipc.SubagentEvent{ID: id, Role: role}

	var obj map[string]any
	if err := json.Unmarshal([]byte(line), &obj); err != nil {
		ev.Event = "message"
		ev.Detail = line
		return ev
	}

	kind := firstString(obj, "type", "event", "kind")
	switch kind {
	case "tool_call", "tool_use", "tool", "tool_execution_start", "tool_execution_update", "tool_execution_end":
		ev.Event = "tool"
		ev.Tool = firstString(obj, "name", "tool", "toolName", "tool_name")
		ev.Detail = firstString(obj, "detail", "input", "arguments")
		if ev.Detail == "" {
			if inner, ok := obj["result"].(map[string]any); ok {
				ev.Detail = extractText(inner)
			}
		}
		if len(ev.Detail) > 500 {
			ev.Detail = ev.Detail[:500] + "…"
		}
	case "result", "end", "done", "completed", "agent_end":
		ev.Event = "ended"
		ev.Detail = firstString(obj, "result", "text", "message")
	case "error", "failed":
		ev.Event = "failed"
		ev.Detail = firstString(obj, "message", "error", "detail")
	case "message", "assistant", "text", "output", "message_end":
		ev.Event = "message"
		ev.Detail = extractText(obj)
		if ev.Detail == "" {
			if inner, ok := obj["message"].(map[string]any); ok {
				ev.Detail = extractText(inner)
			}
		}
	default:
		ev.Event = "progress"
		if kind != "" {
			ev.Detail = kind
		} else {
			ev.Detail = line
		}
	}
	if len(ev.Detail) > 2000 {
		ev.Detail = ev.Detail[:2000] + "…"
	}
	return ev
}

func extractText(obj map[string]any) string {
	if s := firstString(obj, "text", "content", "message", "detail"); s != "" {
		return s
	}
	// content 可能是 [{type:text, text:...}] 形态
	if list, ok := obj["content"].([]any); ok {
		var parts []string
		for _, item := range list {
			if m, ok := item.(map[string]any); ok {
				if s := firstString(m, "text"); s != "" {
					parts = append(parts, s)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func firstString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func (m *SubagentManager) wait(id string, run *subagentRun, runCtx context.Context) {
	err := run.cmd.Wait()

	// 先把两份输出读完，再做结束判定。理由见 subagentRun.readers 的注释：
	// 少了这一步，Windows 上几乎每次都会把「还没看清最后一行」误判成失败。
	//
	// 被取消 / 超时时这一步不会挂住：cmd.Wait 返回意味着子进程已死，
	// 它的管道随即关闭，scanner 会立刻读到 EOF 退出循环。
	run.readers.Wait()

	exitCode := 0
	if run.cmd.ProcessState != nil {
		exitCode = run.cmd.ProcessState.ExitCode()
	}

	state := "succeeded"
	message := ""
	switch {
	case runCtx.Err() == context.DeadlineExceeded:
		state, message = "failed", "超时"
	case runCtx.Err() == context.Canceled:
		state, message = "cancelled", "已取消"
	case err != nil:
		state, message = "failed", err.Error()
	case run.hasFailureEvent():
		// 事件流里明确报了失败，而进程恰好以 0 退出。这种「体面地失败」
		// 是最难发现的一类：日志里看不到崩溃，监控里看不到非零退出码，
		// 只有派发方知道这一轮什么都没做。
		state, message = "failed", "事件流中出现失败事件"
	case !run.hasEnded():
		// 规格 §4.5：退出码为 0 但未发出 agent_end 时判定为失败。
		//
		// 这不是防御性编程——它是这类子代理最常见的真实故障形态：进程
		// 正常退出，但它在做任何事之前就退出了（比如启动参数被拒、
		// 等待 stdin 立即 EOF）。把它算成成功，用户看到的是「implement
		// 子代理跑完了，代码却一行没改」。
		state = "failed"
		message = fmt.Sprintf("退出码为 0 但事件流中没有 agent_end，判定为失败（摘要：%s）", run.digest())
	}
	if state == "succeeded" && !run.hasEnded() {
		// 兜底：走到这里说明上面某一支分支判断被改坏了，宁可疑罪从有。
		state, message = "failed", "内部判定缺失：未能确认 agent_end"
	}

	// entry 只由 run.mu 保护。早先这里借的是 m.mu，而读取侧（List /
	// snapshot）走 run.mu——同一份数据被两把锁分别读写，是真正会丢更新
	// 的竞态，不是理论问题。
	run.mu.Lock()
	run.entry.State = state
	run.entry.ExitCode = &exitCode
	run.entry.EndedAt = time.Now().UTC().Format(time.RFC3339)
	run.entry.Message = message
	run.entry.AgentEnded = run.agentEnded
	run.mu.Unlock()

	ev := ipc.SubagentEvent{ID: id, Role: run.entry.Role, Event: state}
	if ev.Event == "succeeded" {
		ev.Event = "ended"
	}
	ev.Detail = message
	m.emit(ev)
	close(run.done)
}

// Cancel 取消一个运行中的子代理。
func (m *SubagentManager) Cancel(id string) error {
	m.mu.Lock()
	run, ok := m.runs[id]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("找不到子代理运行实例: %s", id)
	}
	if run.cancel != nil {
		run.cancel()
	}
	if run.cmd != nil && run.cmd.Process != nil {
		_ = run.cmd.Process.Kill()
	}
	return nil
}

// List 返回全部运行实例（含已结束的，供看板展示历史）。
func (m *SubagentManager) List() []ipc.SubagentEntry {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]ipc.SubagentEntry, 0, len(m.runs))
	for _, r := range m.runs {
		out = append(out, r.snapshot())
	}
	return out
}

// Events 返回某个实例的近期事件。
func (m *SubagentManager) Events(id string) []ipc.SubagentEvent {
	m.mu.Lock()
	run := m.runs[id]
	m.mu.Unlock()
	if run == nil {
		return nil
	}
	run.mu.Lock()
	defer run.mu.Unlock()
	out := make([]ipc.SubagentEvent, len(run.events))
	copy(out, run.events)
	return out
}

// Reap 周期清理已经结束很久的实例记录，避免看板无限增长。
func (m *SubagentManager) Reap(stop <-chan struct{}) {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			cutoff := time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339)
			m.mu.Lock()
			for id, r := range m.runs {
				s := r.snapshot()
				if s.State != "running" && s.EndedAt != "" && s.EndedAt < cutoff {
					delete(m.runs, id)
				}
			}
			m.mu.Unlock()
		}
	}
}
