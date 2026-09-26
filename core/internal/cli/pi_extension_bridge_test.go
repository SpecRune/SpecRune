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

	// hasContextExport 必须识别 PowerShell 风格前缀，否则对应平台的
	// 命令会被重复注入。
	if !strings.Contains(src, `/^\$env:TRELLIS_CONTEXT_ID\s*=/`) {
		t.Error("hasContextExport 缺少 PowerShell 前缀识别——命令会被重复注入")
	}
}
