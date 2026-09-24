package daemon

import (
	"testing"

	"specrune/internal/ipc"
)

func TestServerAuthorizeRequiresMatchingToken(t *testing.T) {
	s := &Server{token: "secret-token"}
	auth := s.authorize()
	if auth == nil {
		t.Fatalf("配了令牌却没有生成鉴权函数")
	}

	if err := auth(&ipc.Request{Token: "secret-token"}); err != nil {
		t.Fatalf("正确令牌被拒绝: %v", err)
	}
	if err := auth(&ipc.Request{Token: "wrong"}); err == nil {
		t.Fatalf("错误令牌被放行")
	} else if err.Code != ipc.CodeUnauthorized {
		t.Fatalf("期望错误码 %d，实际 %d", ipc.CodeUnauthorized, err.Code)
	}
	// 不携带令牌等同于携带了一个错的：没有「免票通道」。
	if err := auth(&ipc.Request{}); err == nil {
		t.Fatalf("缺少令牌时被放行")
	}
}

// TestServerAuthorizeDisabledWhenNoToken 锁住一个容易写反的方向。
//
// 令牌文件读不出来时（首次启动写失败、被权限策略拦下），守护进程要么
// 「不校验继续服务」，要么「校验一个空串然后拒绝一切」。后者会把自身
// 变成一个任何客户端都连不上的黑盒，而用户看到的只是「SpecRune 坏了」。
func TestServerAuthorizeDisabledWhenNoToken(t *testing.T) {
	s := &Server{}
	if auth := s.authorize(); auth != nil {
		t.Fatalf("没有令牌时不该启用鉴权，否则守护进程会把所有人拒之门外")
	}
}
