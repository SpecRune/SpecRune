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

// TestPiExtensionUsesPerCallBridge 钉住 §4.3-3 的实现形态：逐轮上下文获取走
// per-call stdio 桥（每次调用 spawn 一个 `hook-serve`，发一帧、读一帧、随即
// 终止），不得回退到 CLI 直调，也不得回退到 1500ms 缓存补丁。
//
// 为什么是 stdio 桥而非直连套接字：Pi 由 Node 启动，Node 在 Windows 上不支持
// AF_UNIX（实测 EACCES），只有 Bun 能直连。桥子进程每次调用现开、用完即毁
// （需求规格 §26.1）——**不常驻**。这是「怎么取」的契约，不是实现细节：一旦有人
// 把 bridge.call 换回 execFile，用户的每一轮推理关键路径上就又多了一次进程创建，
// 而且那还是「无分帧、无降级」的那种。
func TestPiExtensionUsesPerCallBridge(t *testing.T) {
	src := trellispi.ExtensionSource()
	for _, want := range []string{
		`"hook-serve"`,
		"class HookBridge",
		`"session.context"`,
		`"workflow.state"`,
		"systemPromptOptions",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺少 per-call 桥/结构化 prompt 段的关键实现 %q", want)
		}
	}
	if strings.Contains(src, `"inject"`) {
		t.Error("逐轮注入仍在调 CLI `inject`——逐轮路径必须走分帧桥（§4.3-3）")
	}
	if strings.Contains(src, "TURN_CACHE_MS") {
		t.Error("1500ms 缓存补丁回归——它是逐轮注入的替代品，不是补丁")
	}
}

// TestPiExtensionHasNoResidentBridgeState 钉住 Pi 侧**不存在常驻复用结构**
// （需求规格 §26.1 / §26.3 / §26.7）。OpenCode 侧有同形断言，这里是同一类故障
// 的第二个发生地。
//
// 断言方向被 §26.3 的实测反转过：常驻版的 child 引用、`pending` 请求表、按 id
// 配对响应、`alive()` 探测、跨调用 buf 累积全是为「一个进程服务多轮」存在的，
// 而 per-call 之后一次调用只发一帧、只读一帧，响应错配结构上不可能发生。
//
// 留着它们不是冗余而是负债：每一件都带来「长命进程里的状态需要保持新鲜」的
// 义务（读 deadline 杀死桥、失效管道漏写），而新进程没有状态，也就不需要新鲜。
func TestPiExtensionHasNoResidentBridgeState(t *testing.T) {
	src := trellispi.ExtensionSource()
	for _, banned := range []string{
		"private child",
		"private pending",
		"private nextId",
		"private buf",
		"private alive",
		"private starting",
		"private drop",
		"private failAll",
		"this.child",
	} {
		if strings.Contains(src, banned) {
			t.Errorf("pi 扩展出现常驻复用结构 %q——per-call 之后一次调用只发一帧、"+
				"只读一帧，响应错配结构上不可能发生（规格 §26.1 / §26.3）", banned)
		}
	}
	// 反向确认：读完即毁的收束动作必须在场——不留活进程是 per-call 的硬要求。
	// child.stdout?.on("close") 是「桥没给帧就收流」的快速失败：缺了它，子进程
	// 提前退出（超预算、崩溃、半截帧）时宿主会干等 BRIDGE_FALLBACK_MS 走完，
	// 逐轮两次调用就是 3s 停顿——那正好违反「绝不阻塞推理循环」（§26.5）。
	for _, want := range []string{"child.stdin?.end()", "child.kill()", "detached: false", `child.stdout?.on("close"`} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺少 %q——读完不终止子进程就等于白养进程（规格 §26.1）", want)
		}
	}
	// 熔断必须留着：per-call 下每轮都 spawn，二进制缺失会让每轮都失败，熔断是
	// 唯一的止血手段（规格 §26.5）。**进入冷却必须显式告警**——降级还在跑，
	// 用户只看到「规范好像没生效」，没人知道原因（§3.4 / §26.5）。
	for _, want := range []string{"MAX_SPAWN_FAILURES", "RETRY_COOLDOWN_MS", "警告：已连续"} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺少熔断要素 %q——每轮都 spawn 时它是唯一的止血手段，静默降级无法归因（规格 §26.5）", want)
		}
	}
}

// TestPiExtensionHasNoBudgetConstant 钉住预算档位表**只存在于 Go 侧**
// （需求规格 §26.2）。
//
// 这条是修一个活 bug 的闸门：Pi 侧曾只有一个对所有方法统一使用的 200ms 常数，
// 而 `session.context` 的实测净成本是 372ms（§25.1），于是 Pi 的稳定段与易变段
// **至今每轮静默超时**，只有不跑 git 的面包屑能到。§25.2 的 800ms 档当时只落到
// 了 OpenCode。
//
// 两个宿主现在共用同一座 stdio 桥，预算表在 `cli/hookserve.go` 按方法查；TS 侧
// 再带一份常数不只是冗余，它会让「预算有几个来源」这个问题重新出现。
func TestPiExtensionHasNoBudgetConstant(t *testing.T) {
	src := trellispi.ExtensionSource()
	for _, banned := range []string{"BUDGET_MS", "CONTEXT_DEADLINE_MS", "COMPILE_BUDGET_MS"} {
		if strings.Contains(src, banned) {
			t.Errorf("pi 扩展出现 TS 侧预算常数 %s——预算档位表只存在于 Go 侧（§26.2）", banned)
		}
	}
	// 兜底超时必须留着：扩展仍需要「等不到响应就降级」才不阻塞推理循环。
	// 它不是预算值，但缺了它桥一挂死就永远挂着。
	if !strings.Contains(src, "BRIDGE_FALLBACK_MS") {
		t.Error("pi 扩展缺少桥不可用时的降级兜底超时——桥挂住会拖住推理循环（§26.5）")
	}
}
