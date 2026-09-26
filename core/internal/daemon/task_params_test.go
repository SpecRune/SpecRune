package daemon

// task.create IPC 参数契约的守护测试（需求规格 §16）。
//
// 缘起：CLI 侧 create 发送 noStart/force/meta，但 ipc.TaskCreateParams 缺这三个
// 字段、handler 重建 CreateParams 时再度丢弃——--no-start 在守护进程路径下
// 静默失效，自动绑定了本不该绑定的会话指针；仓库外因拿不到身份被 ContextKey
// 守卫兜住而不可见，在注入 TRELLIS_CONTEXT_ID 的宿主里必现。
//
// handler 依赖活的 server 实例，没有轻量直调基建，所以按
// pi_extension_bridge_test.go 的「把行为钉在源码文本」思路分两段锁：
// 解码层（真调用 decodeParams，锁 JSON tag）+ 透传文本（锁 handler 不丢字段）。
// 改动实现（如换成结构体整体透传）时，同步更新本文件与 §16。

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"specrune/internal/ipc"
)

func TestTaskCreateParamsDecodeKeepsBehaviorFlags(t *testing.T) {
	raw := `{"repoRoot":"/r","title":"t","force":true,"noStart":true,"meta":{"k":"v"}}`
	req := &ipc.Request{Params: json.RawMessage(raw)}
	p, rpcErr := decodeParams[ipc.TaskCreateParams](req)
	if rpcErr != nil {
		t.Fatalf("decode: %v", rpcErr)
	}
	if !p.Force || !p.NoStart {
		t.Fatalf("行为开关跨解码丢失: force=%v noStart=%v", p.Force, p.NoStart)
	}
	if p.Meta["k"] != "v" {
		t.Fatalf("meta 跨解码丢失: %#v", p.Meta)
	}
}

func TestTaskCreateHandlerPassesBehaviorFlagsThrough(t *testing.T) {
	src, err := os.ReadFile("handler.go")
	if err != nil {
		t.Fatalf("读 handler.go: %v", err)
	}
	// 第二环：解码只保证结构体收得到，handler 重建 CreateParams 时漏传
	// 照样断链。p.NoStart / p.Force / p.Meta 三个表达式在本文件外只有
	// 透传处会出现。
	for _, want := range []string{"p.Force", "p.NoStart", "p.Meta"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("handler.go 缺少透传 %q——create 行为开关会在 IPC 路径再次丢失", want)
		}
	}
}
