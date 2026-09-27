package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"specrune/internal/ipc"
)

// cmdHookServe 是 Pi 扩展逐轮注入的常驻桥（需求规格 §4.3-3）。
//
// 为什么需要它：Pi 由 Node 启动，而 Node 在 Windows 上不支持 AF_UNIX——
// 扩展无法直连守护进程套接字（Node v26 实测 EACCES；OpenCode 能直连是因为
// 它跑在 Bun 上）。于是由这个长驻 Go 子进程承担 transport：扩展在会话首次
// 需要注入时 spawn 一次，之后逐轮复用它的 stdin/stdout 帧管道。领域逻辑
// 仍只在 Go 一处（§4.3-5），逐轮不再创建进程。
//
// 协议与 ipc 套接字同一分帧（LSP 式 Content-Length）。每个子进程只服务
// 一个宿主：读一帧请求、写一帧响应，直到 stdin 关闭或出现不可恢复的解帧
// 错误——后者直接结束服务，让扩展重起一个新桥，比在坏流上继续猜更安全。
func (a *App) cmdHookServe(args []string) error {
	if a.Stdin == nil {
		return fmt.Errorf("hook-serve 需要 stdin")
	}
	reader := bufio.NewReader(a.Stdin)
	for {
		payload, err := ipc.ReadMessage(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return nil
		}
		var req hookRequest
		if jerr := json.Unmarshal(payload, &req); jerr != nil {
			// 没有可回的 id，只能丢弃这一帧、继续等下一帧。
			continue
		}
		resp := hookResponse{ID: req.ID}
		if derr := a.hookDispatch(req.Method, req.Params, &resp); derr != nil {
			resp.Error = derr.Error()
		}
		out, merr := json.Marshal(resp)
		if merr != nil {
			continue
		}
		if werr := ipc.WriteMessage(a.Stdout, out); werr != nil {
			return nil
		}
	}
}

type hookRequest struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// hookResponse 是逐轮注入桥的统一响应形状。字段按方法互斥使用：
// session.context 用 Text/Stable/Volatile/Status，workflow.state 用 Block/Skipped/Status。
type hookResponse struct {
	ID       int    `json:"id"`
	Text     string `json:"text,omitempty"`
	Stable   string `json:"stable,omitempty"`
	Volatile string `json:"volatile,omitempty"`
	Block    string `json:"block,omitempty"`
	Skipped  bool   `json:"skipped,omitempty"`
	Status   string `json:"status,omitempty"`
	Error    string `json:"error,omitempty"`
}

// hookDispatch 把一条桥请求映射到进程内的只读实现。
//
// 刻意不走守护进程：这两个方法都是纯读盘（BuildSessionContext /
// LoadWorkflow），进程内实现让注入链在守护进程缺席时依然完整工作——桥的存在
// 本就是为了摆脱对「Node 能连套接字」的依赖，不该再引入新的运行时依赖。
func (a *App) hookDispatch(method string, params json.RawMessage, resp *hookResponse) error {
	switch method {
	case "session.context":
		var p struct {
			RepoRoot   string `json:"repoRoot"`
			Mode       string `json:"mode"`
			ContextKey string `json:"contextKey"`
		}
		if err := json.Unmarshal(blankJSON(params), &p); err != nil {
			return err
		}
		var res ipc.SessionContextResult
		if err := localSessionContext(p.RepoRoot, p.Mode, "", p.ContextKey, false, &res); err != nil {
			return err
		}
		resp.Text = res.Text
		resp.Stable = res.Stable
		resp.Volatile = res.Volatile
		resp.Status = res.Status
	case "workflow.state":
		var p struct {
			RepoRoot   string `json:"repoRoot"`
			ContextKey string `json:"contextKey"`
			Prompt     string `json:"prompt"`
		}
		if err := json.Unmarshal(blankJSON(params), &p); err != nil {
			return err
		}
		var res ipc.WorkflowStateResult
		if err := localWorkflowState(p.RepoRoot, p.ContextKey, "", p.Prompt, &res); err != nil {
			return err
		}
		resp.Block = res.Block
		resp.Skipped = res.Skipped
		resp.Status = res.Status
	default:
		return fmt.Errorf("未知的 hook 方法 %q", method)
	}
	return nil
}

// blankJSON 把空参数补成空对象，避免 json.Unmarshal(nil) 报错。
func blankJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	return raw
}
