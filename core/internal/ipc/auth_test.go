package ipc

import (
	"errors"
	"net"
	"testing"
	"time"
)

// requireToken 构造一个只认固定令牌的鉴权函数。
func requireToken(tok string) AuthFunc {
	return func(req *Request) *Error {
		if req.Token != tok {
			return NewError(CodeUnauthorized, "访问令牌无效")
		}
		return nil
	}
}

// serveWithAuth 在 goroutine 里跑一条带鉴权的连接，返回客户端侧连接与
// 服务端结束原因的 channel。
//
// 用 net.Pipe 而不是真实套接字：这里要测的是协议层的处置（拒绝/放行 +
// 连接是否继续），跟传输介质无关。真套接字只会让测试变慢，并引入
// 路径长度、平台差异这些与本题无关的失败源。
func serveWithAuth(t *testing.T, auth AuthFunc, clientToken string) (*Conn, <-chan error) {
	t.Helper()
	local, remote := net.Pipe()
	errc := make(chan error, 1)
	go func() {
		errc <- ServeConnWithAuth(NewConn(remote), HandlerFunc(func(req *Request) (any, *Error) {
			return map[string]any{"ok": true}, nil
		}), auth)
	}()
	t.Cleanup(func() { _ = local.Close() })
	return NewConnWithToken(local, clientToken), errc
}

func TestServeConnWithAuthRejectsWrongToken(t *testing.T) {
	const secret = "token-abc"
	cli, serverErr := serveWithAuth(t, requireToken(secret), "wrong-token")

	var out map[string]any
	err := cli.Call(1, "daemon.ping", struct{}{}, &out)
	if err == nil {
		t.Fatalf("令牌错误竟然被放行: %#v", out)
	}
	var rpcErr *Error
	if !errors.As(err, &rpcErr) {
		t.Fatalf("期望返回 JSON-RPC 错误对象，实际 %T: %v", err, err)
	}
	if rpcErr.Code != CodeUnauthorized {
		t.Fatalf("期望错误码 %d（未授权），实际 %d: %s", CodeUnauthorized, rpcErr.Code, rpcErr.Message)
	}

	// 回完这一条必须断开：令牌不对的对端没有资格继续占着这条连接，
	// 也没有资格靠反复试探来猜令牌。
	//
	// 这里必须愿意等一小会儿：客户端收到错误回包时，服务端那个 goroutine
	// 只是「即将」走到 return，此刻立刻去看 channel 是空的。
	select {
	case srvErr := <-serverErr:
		if !errors.Is(srvErr, ErrUnauthorized) {
			t.Fatalf("期望服务端以 %v 结束，实际 %v", ErrUnauthorized, srvErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("服务端在令牌错误后仍没有关闭连接")
	}
}

func TestServeConnWithAuthAcceptsMatchingToken(t *testing.T) {
	const secret = "token-abc"
	cli, serverErr := serveWithAuth(t, requireToken(secret), secret)

	var out map[string]any
	if err := cli.Call(1, "daemon.ping", struct{}{}, &out); err != nil {
		t.Fatalf("正确令牌被拒绝: %v", err)
	}
	if out["ok"] != true {
		t.Fatalf("期望服务端结果 ok=true，实际 %#v", out)
	}

	select {
	case srvErr := <-serverErr:
		t.Fatalf("服务端不应因鉴权断开连接，实际已结束: %v", srvErr)
	default:
	}
}

func TestServeConnWithoutAuthIgnoresToken(t *testing.T) {
	local, remote := net.Pipe()
	t.Cleanup(func() {
		_ = local.Close()
		_ = remote.Close()
	})
	go func() {
		_ = ServeConn(NewConn(remote), HandlerFunc(func(req *Request) (any, *Error) {
			return map[string]any{"ok": true}, nil
		}))
	}()

	var out map[string]any
	if err := NewConn(local).Call(1, "daemon.ping", struct{}{}, &out); err != nil {
		t.Fatalf("未启用鉴权时不应校验令牌: %v", err)
	}
}
