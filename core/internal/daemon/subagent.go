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

	go m.consume(id, run, stdout, false)
	go m.consume(id, run, stderr, true)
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
		m.emit(ev)
	}
}

// assistantText 从一行 Pi JSON 输出里取回复正文；不是回复行时返回空串。
func assistantText(line string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(line), &obj); err != nil {
		return ""
	}
	switch firstString(obj, "type", "event", "kind") {
	case "message", "assistant", "text", "output":
		return extractText(obj)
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
	case "tool_call", "tool_use", "tool":
		ev.Event = "tool"
		ev.Tool = firstString(obj, "name", "tool", "tool_name")
		ev.Detail = firstString(obj, "detail", "input", "arguments")
		if len(ev.Detail) > 500 {
			ev.Detail = ev.Detail[:500] + "…"
		}
	case "result", "end", "done", "completed":
		ev.Event = "ended"
		ev.Detail = firstString(obj, "result", "text", "message")
	case "error", "failed":
		ev.Event = "failed"
		ev.Detail = firstString(obj, "message", "error", "detail")
	case "message", "assistant", "text", "output":
		ev.Event = "message"
		ev.Detail = extractText(obj)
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
	}

	// entry 只由 run.mu 保护。早先这里借的是 m.mu，而读取侧（List /
	// snapshot）走 run.mu——同一份数据被两把锁分别读写，是真正会丢更新
	// 的竞态，不是理论问题。
	run.mu.Lock()
	run.entry.State = state
	run.entry.ExitCode = &exitCode
	run.entry.EndedAt = time.Now().UTC().Format(time.RFC3339)
	run.entry.Message = message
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
