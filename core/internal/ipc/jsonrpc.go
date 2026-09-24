// Package ipc 实现 SpecRune 守护进程与客户端之间的 JSON-RPC 2.0 通信。
//
// 传输层是本地 AF_UNIX 流式套接字，分帧见 frame.go。
// 不监听 TCP：避免端口冲突与防火墙弹窗。
package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// ProtocolVersion 由客户端与守护进程双向校验。
//
// 版本不一致时客户端应当请求守护进程重启——这是守护进程架构最经典的
// 坑：升级后旧实例还在跑，新客户端与旧协议对不上（僵尸进程）。
const ProtocolVersion = 1

// JSON-RPC 2.0 标准错误码。
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
	// CodeUnauthorized 是本项目的自定义错误码（-32000 段为 JSON-RPC
	// 预留给实现的区间）：访问令牌缺失或不匹配。
	//
	// 它必须有别于「方法不存在」这类普通错误：客户端要靠这个码区分
	// 「守护进程在，但我没有资格调它」与「守护进程坏了」。前者要去核
	// 令牌文件，后者才需要杀进程重来——混在一起会导致客户端在令牌
	// 不一致时反复杀掉一个健康的守护进程。
	CodeUnauthorized = -32001
)

// Request 是一条 JSON-RPC 请求（ID 为空表示通知）。
//
// Token 是本项目的扩展字段：JSON-RPC 本身没有「请求头」的位置，
// 而守护进程能读写任意已注册仓库，调用资格必须在每一次请求上校验。
// 放在顶层而不是塞进每个方法的 params 里，是为了让校验只有一处实现——
// 三十多个方法各带一个 token 字段，迟早会漏掉其中的某一个。
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	Token   string          `json:"token,omitempty"`
}

// ErrUnauthorized 表示一条连接因鉴权失败被服务端关闭。
var ErrUnauthorized = errors.New("specrune: 访问令牌无效")

// IsNotification 判断是否为通知（无需回复）。
func (r *Request) IsNotification() bool { return len(r.ID) == 0 }

// Response 是一条 JSON-RPC 响应。
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error 是 JSON-RPC 错误对象。
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("rpc %d: %s", e.Code, e.Message) }

// NewError 构造一个错误响应体。
func NewError(code int, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Handler 处理一条请求并返回结果。
type Handler interface {
	Handle(req *Request) (any, *Error)
}

// HandlerFunc 让普通函数满足 Handler。
type HandlerFunc func(req *Request) (any, *Error)

// Handle 实现 Handler。
func (f HandlerFunc) Handle(req *Request) (any, *Error) { return f(req) }

// Conn 是一条已建立的消息通道，可并发发送。
type Conn struct {
	raw    io.ReadWriteCloser
	reader *bufio.Reader
	writeM sync.Mutex
	// token 是每条请求都要捎上的访问令牌，见 Request.Token。
	token string

	closeOnce sync.Once
	closed    chan struct{}
}

// NewConn 包装一条底层连接。
func NewConn(rw io.ReadWriteCloser) *Conn { return NewConnWithToken(rw, "") }

// NewConnWithToken 包装一条底层连接并附带访问令牌。
func NewConnWithToken(rw io.ReadWriteCloser, token string) *Conn {
	return &Conn{
		raw:    rw,
		reader: bufio.NewReaderSize(rw, 64<<10),
		token:  token,
		closed: make(chan struct{}),
	}
}

// Send 发送一条 JSON 值（自动加 Content-Length 分帧）。
func (c *Conn) Send(v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.writeM.Lock()
	defer c.writeM.Unlock()
	return WriteMessage(c.raw, payload)
}

// Notify 发送一条通知（无 ID）。
func (c *Conn) Notify(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.Send(&Request{JSONRPC: "2.0", Method: method, Params: raw, Token: c.token})
}

// ReadRequest 读取并解析一条请求。
func (c *Conn) ReadRequest() (*Request, error) {
	payload, err := ReadMessage(c.reader)
	if err != nil {
		return nil, err
	}
	var req Request
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, &Error{Code: CodeParseError, Message: "请求不是合法 JSON: " + err.Error()}
	}
	if req.Method == "" {
		return nil, &Error{Code: CodeInvalidRequest, Message: "缺少 method 字段"}
	}
	return &req, nil
}

// Notification 是服务端主动推送的通知（无 ID）。
type Notification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// ReadNotification 读取一条服务端推送的通知。
//
// 为什么必须有一条「只收通知」的专用连接：Call 在等待自己的响应时会跳过
// 所有无 ID 的消息（见 Call 里 len(resp.ID) == 0 那个 continue），所以在
// 一条并发发起 Call 的连接上收通知必然丢事件——而守护进程恰恰只在状态
// 变化的那一刻推一次，丢掉就再也不会重来。
func (c *Conn) ReadNotification() (*Notification, error) {
	payload, err := ReadMessage(c.reader)
	if err != nil {
		return nil, err
	}
	var n Notification
	if err := json.Unmarshal(payload, &n); err != nil {
		return nil, &Error{Code: CodeParseError, Message: "通知不是合法 JSON: " + err.Error()}
	}
	if n.Method == "" {
		return nil, &Error{Code: CodeInvalidRequest, Message: "通知缺少 method 字段"}
	}
	return &n, nil
}

// ReadNotifications 持续读取通知直到 ctx 取消或连接断开，逐条交给 fn。
//
// 为什么要轮流设读超时而不是裸读：ReadMessage 会一直阻塞到有数据为止，
// 而 ctx 的取消只发生在调用方的 goroutine 里。不设超时的话，一条已经
// 没人要的连接会永远卡在读上——Shutdown 看起来成功了，goroutine 却泄漏了。
// 超时因此可以算是「定期醒来问一次还要不要我」的机制，而不是超时本身。
func (c *Conn) ReadNotifications(ctx context.Context, fn func(*Notification)) error {
	const readDeadline = 500 * time.Millisecond
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if d, ok := c.raw.(interface{ SetReadDeadline(time.Time) error }); ok {
			_ = d.SetReadDeadline(time.Now().Add(readDeadline))
		}
		n, err := c.ReadNotification()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			// ctx 取消时连接通常也被关掉，此时真正的退出原因是取消，
			// 而不是那个 i/o 错误——别把「正常退出」报成故障。
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			return err
		}
		fn(n)
	}
}

// Close 关闭底层连接，可重复调用。
func (c *Conn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.closed)
		err = c.raw.Close()
	})
	return err
}

// Done 在连接关闭时关闭，供 select 使用。
func (c *Conn) Done() <-chan struct{} { return c.closed }

// AuthFunc 校验一条请求的调用资格，返回非 nil 表示拒绝。
type AuthFunc func(req *Request) *Error

// ServeConn 在一条连接上跑请求循环，直到连接关闭。
//
// 单连接串行处理：本项目并发量极小，串行反而让「同一客户端的请求
// 按发出顺序生效」成为可依赖的语义（任务状态变更尤其需要）。
func ServeConn(c *Conn, h Handler) error { return ServeConnWithAuth(c, h, nil) }

// ServeConnWithAuth 在一条连接上跑请求循环，每条请求先过 auth。
//
// 鉴权失败的处置是「回一条错误 + 关闭连接」而不是「每次都回错误继续聊」：
// 令牌不对意味着对面不是我们认可的调用方，它没有资格占用这条连接，
// 也没有资格靠反复试探来猜令牌。
//
// auth 为 nil 表示不校验（测试与进程内直连场景）。
func ServeConnWithAuth(c *Conn, h Handler, auth AuthFunc) error {
	for {
		req, err := c.ReadRequest()
		if err != nil {
			var rpcErr *Error
			if errors.As(err, &rpcErr) {
				// 解析类错误不回 ID（可能根本没有 ID），按规范回 null
				_ = c.Send(&Response{JSONRPC: "2.0", Error: rpcErr})
				continue
			}
			return err
		}

		if auth != nil {
			if authErr := auth(req); authErr != nil {
				if !req.IsNotification() {
					_ = c.Send(&Response{JSONRPC: "2.0", ID: req.ID, Error: authErr})
				}
				return fmt.Errorf("%w: %s", ErrUnauthorized, authErr.Message)
			}
		}

		result, rpcErr := h.Handle(req)
		if req.IsNotification() {
			continue
		}
		resp := &Response{JSONRPC: "2.0", ID: req.ID, Error: rpcErr}
		if rpcErr == nil {
			resp.Result = result
		}
		if err := c.Send(resp); err != nil {
			return err
		}
	}
}

// Call 以同步请求-响应方式调用远端方法（客户端侧使用）。
func (c *Conn) Call(id int64, method string, params, out any) error {
	rawParams, err := json.Marshal(params)
	if err != nil {
		return err
	}
	rawID, err := json.Marshal(id)
	if err != nil {
		return err
	}
	// Send 内部已经持有写锁；这里再加一次会是同一把不可重入锁上的自死锁。
	if err := c.Send(&Request{JSONRPC: "2.0", ID: rawID, Method: method, Params: rawParams, Token: c.token}); err != nil {
		return err
	}

	for {
		payload, err := ReadMessage(c.reader)
		if err != nil {
			return err
		}
		var resp Response
		if err := json.Unmarshal(payload, &resp); err != nil {
			return fmt.Errorf("响应不是合法 JSON: %w", err)
		}
		// 跳过通知与服务端主动推送
		if len(resp.ID) == 0 {
			continue
		}
		if resp.Error != nil {
			return resp.Error
		}
		if out == nil {
			return nil
		}
		raw, err := json.Marshal(resp.Result)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, out)
	}
}
