package cli

// pi 扩展会话身份桥接的守护测试（req:cli-contract#env-extension-side-notes）。
//
// 缘起：pi 扩展的 tool_call 钩子曾只拦 bash 工具（Windows 上 pi 的 shell
// 工具叫 powershell，整条注入链路断死），且注入变量名写成
// SPECRUNE_CONTEXT_ID——Go CLI 权威读取名是 TRELLIS_CONTEXT_ID
// （trellis.EnvContextID），即便注入成功 CLI 也读不到。两条断裂叠加，
// Windows 上 task start/finish 全部降级、会话指针建立不起来。
//
// TS 侧没有测试设施，与 env_contract_test.go 的定向内容检查同一思路：
// 把关键行为钉在嵌入源码的文本断言上。断言的是「断裂的教训」而非
// 实现细节，改动实现时若这些断言碍事，先更新本文件与 req:cli-contract#env-extension-side-notes。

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

	// 品牌前缀名从未被 Go 侧读取（req:cli-contract#env-contract-table 契约表无此条目），写它等于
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

// TestPiExtensionUsesPerCallBridge 钉住 req:injection-chain#injection-pipeline-hard-constraints 的实现形态：逐轮上下文获取走
// per-call stdio 桥（每次调用 spawn 一个 `hook-serve`，发一帧、读一帧、随即
// 终止），不得回退到 CLI 直调，也不得回退到 1500ms 缓存补丁。
//
// 为什么是 stdio 桥而非直连套接字：Pi 由 Node 启动，Node 在 Windows 上不支持
// AF_UNIX（实测 EACCES），只有 Bun 能直连。桥子进程每次调用现开、用完即毁
// （req:architecture#injection-bridge-process-shape）——**不常驻**。这是「怎么取」的契约，不是实现细节：一旦有人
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
		t.Error("逐轮注入仍在调 CLI `inject`——逐轮路径必须走分帧桥（req:injection-chain#injection-pipeline-hard-constraints）")
	}
	if strings.Contains(src, "TURN_CACHE_MS") {
		t.Error("1500ms 缓存补丁回归——它是逐轮注入的替代品，不是补丁")
	}
}

// TestPiExtensionHasNoResidentBridgeState 钉住 Pi 侧**不存在常驻复用结构**
// （req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache / req:architecture#bridge-guard-mechanism）。OpenCode 侧有同形断言，这里是同一类故障
// 的第二个发生地。
//
// 断言方向被 req:architecture#bridge-no-cache 的实测反转过：常驻版的 child 引用、`pending` 请求表、按 id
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
				"只读一帧，响应错配结构上不可能发生（req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache）", banned)
		}
	}
	// 反向确认：读完即毁的收束动作必须在场——不留活进程是 per-call 的硬要求。
	// child.stdout?.on("close") 是「桥没给帧就收流」的快速失败：缺了它，子进程
	// 提前退出（超预算、崩溃、半截帧）时宿主会干等 BRIDGE_FALLBACK_MS 走完，
	// 逐轮两次调用就是 3s 停顿——那正好违反「绝不阻塞推理循环」（req:architecture#bridge-degradation-contract）。
	for _, want := range []string{"child.stdin?.end()", "child.kill()", "detached: false", `child.stdout?.on("close"`} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺少 %q——读完不终止子进程就等于白养进程（req:architecture#injection-bridge-process-shape）", want)
		}
	}
	// 熔断必须留着：per-call 下每轮都 spawn，二进制缺失会让每轮都失败，熔断是
	// 唯一的止血手段（req:architecture#bridge-degradation-contract）。**进入冷却必须显式告警**——降级还在跑，
	// 用户只看到「规范好像没生效」，没人知道原因（req:architecture#daemon-lifecycle-retired / req:architecture#bridge-degradation-contract）。
	for _, want := range []string{"MAX_SPAWN_FAILURES", "RETRY_COOLDOWN_MS", "警告：已连续"} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺少熔断要素 %q——每轮都 spawn 时它是唯一的止血手段，静默降级无法归因（req:architecture#bridge-degradation-contract）", want)
		}
	}
}

// TestPiExtensionHasNoBudgetConstant 钉住预算档位表**只存在于 Go 侧**
// （req:architecture#bridge-budget-tiers）。
//
// 这条是修一个活 bug 的闸门：Pi 侧曾只有一个对所有方法统一使用的 200ms 常数，
// 而 `session.context` 的实测净成本是 372ms（req:injection-chain#budget-tier-background），于是 Pi 的稳定段与易变段
// **至今每轮静默超时**，只有不跑 git 的面包屑能到。req:injection-chain#budget-tier-contract 的 800ms 档当时只落到
// 了 OpenCode。
//
// 两个宿主现在共用同一座 stdio 桥，预算表在 `cli/hookserve.go` 按方法查；TS 侧
// 再带一份常数不只是冗余，它会让「预算有几个来源」这个问题重新出现。
func TestPiExtensionHasNoBudgetConstant(t *testing.T) {
	src := trellispi.ExtensionSource()
	for _, banned := range []string{"BUDGET_MS", "CONTEXT_DEADLINE_MS", "COMPILE_BUDGET_MS"} {
		if strings.Contains(src, banned) {
			t.Errorf("pi 扩展出现 TS 侧预算常数 %s——预算档位表只存在于 Go 侧（req:architecture#bridge-budget-tiers）", banned)
		}
	}
	// 兜底超时必须留着：扩展仍需要「等不到响应就降级」才不阻塞推理循环。
	// 它不是预算值，但缺了它桥一挂死就永远挂着。
	if !strings.Contains(src, "BRIDGE_FALLBACK_MS") {
		t.Error("pi 扩展缺少桥不可用时的降级兜底超时——桥挂住会拖住推理循环（req:architecture#bridge-degradation-contract）")
	}
}

// TestPiExtensionSubagentTransportContract 钉住子代理运输层的字面量契约
// （req:subagents#subagent-transport-compat）。
//
// 缘起：接缝字面量（GG 的服务符号、事件名，NB 的 RPC 通道名）在扩展里都是
// 裸字符串，无 import 可依赖，上游改名只会静默失联——服务取不到还有「未安装」
// 兜底，事件名变了则事件路径死、轮询路径活，半失效更难察觉。集中常量区 +
// 「每个字面量全源恰一次」是可机械检查的形态：字面量再出现必是有人绕过了常量。
// 另钉住两个教训：GG 探测结果禁止缓存（2026-09-30 实测：任一子会话关停会
// unpublish 共享服务且无再发布，接缝可在会话中途消失）；steered 必须在 GG
// 终态集合里（它不走失败事件，事件丢失退化为纯轮询时漏掉它会悬挂到超时）。
func TestPiExtensionSubagentTransportContract(t *testing.T) {
	src := trellispi.ExtensionSource()

	// 接口存在：运输层可插拔是 req:subagents#subagent-transport-compat 的裁决本体，不是内部重构细节。
	for _, want := range []string{
		"interface SubagentTransport",
		`name: "gotgenes" | "nicobailon"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺少运输层契约要素 %q（req:subagents#subagent-transport-compat）", want)
		}
	}

	// 接缝字面量集中在常量区：每个恰好出现一次（定义处），其余引用常量。
	for _, lit := range []string{
		"@gotgenes/pi-subagents:service",
		"subagents:completed",
		"subagents:failed",
		"subagents:started",
		"subagents:rpc:v1:ready",
		"subagents:rpc:v1:request",
		"subagents:rpc:v1:reply:",
		"subagent:async-complete",
		"subagent:async-started",
		"pi install npm:@gotgenes/pi-subagents",
		"pi install npm:pi-subagents",
		"pi-subagents-lite",
	} {
		if n := strings.Count(src, lit); n != 1 {
			t.Errorf("接缝字面量 %q 出现 %d 次（应为 1：常量区定义一次，其余引用常量，req:subagents#transport-guard）", lit, n)
		}
	}

	// steered 在 GG 终态集合里：终态集合七值全收，缺它就是一条悬挂路径（req:subagents#transport-adapter-seam）。
	// 断言必须钉在集合的初始化式上，不能只查全源裸串——"steered" 同时出现在
	// 状态类型联合与归一分支里，只查全源会在集合漏掉它时假通过（实测：把
	// steered 从 GG_TERMINAL_STATES 删掉，裸串断言仍绿）。
	tsStart := strings.Index(src, "const GG_TERMINAL_STATES")
	if tsStart < 0 {
		t.Fatal("pi 扩展缺少 GG 终态集合常量（req:subagents#transport-adapter-seam）")
	}
	terminalSet := src[tsStart:]
	if end := strings.Index(terminalSet, "]"); end >= 0 {
		terminalSet = terminalSet[:end]
	}
	for _, want := range []string{"completed", "steered", "aborted", "stopped", "error"} {
		if !strings.Contains(terminalSet, `"`+want+`"`) {
			t.Errorf("GG 终态集合缺 %q——事件丢失退化为纯轮询时会悬挂到超时（req:subagents#transport-adapter-seam）", want)
		}
	}

	// 探测顺序 GG → NB（req:subagents#transport-probe-order）：服务符号强信号先于 ping 往返。
	start := strings.Index(src, "async function resolveTransport")
	if start < 0 {
		t.Fatal("pi 扩展缺少 resolveTransport——探测顺序是 req:subagents#transport-probe-order 的字面量契约")
	}
	body := src[start:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	gg := strings.Index(body, "getGotgenesService()")
	nb := strings.Index(body, "detectNicobailon(pi)")
	if gg < 0 || nb < 0 {
		t.Error("resolveTransport 缺少 GG/NB 探测调用（req:subagents#transport-probe-order）")
	} else if gg > nb {
		t.Error("探测顺序回归：GG 服务符号必须先于 NB ping（req:subagents#transport-probe-order）")
	}

	// GG 探测结果禁止缓存：服务可在会话中途被任一子会话关停拆除（req:subagents#transport-probe-order）。
	// NB 的正结果缓存变量叫 nbAvailable；GG 侧出现同型缓存名即回归。
	// 这条是按变量名拦的（文本守卫的固有上限）：改了名又缓存仍会漏网，
	// 真正的兜底是上面「resolveTransport 体内现查 getGotgenesService()」——
	// 把查找搬出派发路径会被那条抓住。
	for _, banned := range []string{"ggAvailable", "ggCache", "gotgenesAvailable"} {
		if strings.Contains(src, banned) {
			t.Errorf("pi 扩展出现 GG 探测缓存 %q——GG 服务可被子会话关停拆除，必须每次派发现查（req:subagents#transport-probe-order）", banned)
		}
	}
}

// TestPiAgentDefinitionsIntersectionFrontmatter 钉住 agent 定义的交集约束
// （req:subagents#transport-agent-definition）：三份定义的 frontmatter 只能用三家交集字段的扁平标量。
//
// GG 的解析器是真 YAML，Lite 是朴素解析器；`|` 块标量之类的 YAML 专有写法
// 在 Lite 侧会解析失败。定义层不排它（Lite 虽不进本期运输，文件要能被读）。
func TestPiAgentDefinitionsIntersectionFrontmatter(t *testing.T) {
	agents := trellispi.Agents()
	if len(agents) < 3 {
		t.Fatalf("embed 代理定义只有 %d 份，embed 资产可能缺失", len(agents))
	}
	for _, a := range agents {
		lines := strings.Split(a.Content, "\n")
		if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
			t.Fatalf("%s 缺少 frontmatter", a.Name)
		}
		end := -1
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				end = i
				break
			}
		}
		if end < 0 {
			t.Fatalf("%s frontmatter 未闭合", a.Name)
		}
		for _, line := range lines[1:end] {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			idx := strings.Index(trimmed, ":")
			if idx < 0 {
				t.Errorf("%s frontmatter 行不是扁平键值: %q（req:subagents#transport-agent-definition）", a.Name, line)
				continue
			}
			key := strings.TrimSpace(trimmed[:idx])
			value := strings.TrimSpace(trimmed[idx+1:])
			switch key {
			case "name", "description", "tools", "model", "thinking", "max_turns":
				// 三家交集字段（req:subagents#transport-agent-definition）。
			default:
				t.Errorf("%s frontmatter 字段 %q 不在三家交集内（req:subagents#transport-agent-definition）", a.Name, key)
			}
			if strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
				t.Errorf("%s frontmatter 字段 %q 用了块标量——Lite 朴素解析器会解析失败（req:subagents#transport-agent-definition）", a.Name, key)
			}
		}
	}
}
