package cli

// pi 扩展会话身份桥接的守护测试（需求规格 §13.4）。
//
// 缘起：pi 扩展的 tool_call 钩子曾只拦 bash 工具（Windows 上 pi 的 shell
// 工具叫 powershell，整条注入链路断死），且注入变量名写成
// SPECRUNE_CONTEXT_ID——Go CLI 权威读取名是 TRELLIS_CONTEXT_ID
// （trellis.EnvContextID），即便注入成功 CLI 也读不到。两条断裂叠加，
// Windows 上 task start/finish 全部降级、会话指针建立不起来。
//
// TS 侧没有测试设施，与 env_contract_test.go 的定向内容检查同一思路：
// 把关键行为钉在嵌入源码的文本断言上。断言的是「断裂的教训」而非
// 实现细节，改动实现时若这些断言碍事，先更新本文件与 §13.4。

import (
	"strings"
	"testing"

	trellispi "specrune/internal/trellis/piplatform"
)

func TestPiExtensionSessionBridge(t *testing.T) {
	src := trellispi.ExtensionSource()
	if src == "" {
		t.Fatal("扩展源码为空——embed 资产缺失")
	}

	// 两个 shell 工具都必须被拦截：漏掉 powershell 则 Windows 上不注入，
	// 漏掉 bash 则 POSIX 上不注入。
	for _, tool := range []string{"bash", "powershell"} {
		if !strings.Contains(src, `ev.toolName === "`+tool+`"`) {
			t.Errorf("tool_call 钩子缺少对 %q 工具的拦截——对应平台的会话身份注入会整体失效", tool)
		}
	}

	// 注入变量名必须与 Go 侧权威读取名一致；两种 shell 语法各一条。
	for _, want := range []string{
		"export TRELLIS_CONTEXT_ID=",
		"$env:TRELLIS_CONTEXT_ID",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("扩展缺少 %q 注入语句", want)
		}
	}

	// 品牌前缀名从未被 Go 侧读取（§13.3 契约表无此条目），写它等于
	// 静默丢弃会话身份。唯一允许的出处是「为什么不能用它」的教训注释。
	if got := strings.Count(src, "SPECRUNE_CONTEXT_ID"); got > 1 {
		t.Errorf("SPECRUNE_CONTEXT_ID 出现 %d 次（至多允许教训注释里的 1 次）——注入变量名回归了", got)
	}

	// hasContextExport 必须整串识别 TRELLIS_CONTEXT_ID 赋值（POSIX 与 PowerShell
	// 两种写法都命中），而不是只看行首：`cd x && export TRELLIS_CONTEXT_ID=…`
	// 这类写法曾经被漏检，命令会被再前缀一层。
	if !strings.Contains(src, `/TRELLIS_CONTEXT_ID\s*=/`) {
		t.Error("hasContextExport 应整串匹配 TRELLIS_CONTEXT_ID 赋值——只看行首会让非行首写法被重复注入")
	}
}

// TestPiExtensionUsesResidentConnection 钉住 §4.3-3 的修复：逐轮上下文获取
// 必须走常驻连接，不得每轮 spawn CLI（也不得回退到 1500ms 缓存补丁）。
//
// 为什么是常驻子进程 stdio 桥而非直连套接字：Pi 由 Node 启动，Node 在 Windows
// 上不支持 AF_UNIX（实测 EACCES），只有 Bun 能直连。桥子进程一次 spawn、逐轮
// 复用 stdin/stdout——这是「怎么取」的契约，不是实现细节：一旦有人把 bridge.call
// 换回 execFile，用户的每一轮推理关键路径上就又多了一次进程创建。
func TestPiExtensionUsesResidentConnection(t *testing.T) {
	src := trellispi.ExtensionSource()
	for _, want := range []string{
		`"hook-serve"`,
		"class HookBridge",
		`"session.context"`,
		`"workflow.state"`,
		"systemPromptOptions",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺少常驻桥/结构化 prompt 段的关键实现 %q", want)
		}
	}
	if strings.Contains(src, `"inject"`) {
		t.Error("逐轮注入仍在调 CLI `inject`——违反 §4.3-3（每轮禁止创建进程）")
	}
	if strings.Contains(src, "TURN_CACHE_MS") {
		t.Error("1500ms 缓存补丁回归——它是常驻连接的替代品，不是补丁")
	}
}
