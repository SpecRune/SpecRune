package cli

// pi 扩展会话身份桥接的守护测试（req:cli-contract#env-extension-side-notes）。
//
// 缘起：pi 扩展的 tool_call 钩子曾只拦 bash 工具（Windows 上 pi 的 shell
// 工具叫 powershell，整条注入链路断死），且注入变量名与 Go CLI 权威读取名
// （specrune.EnvContextID）不一致，即便注入成功 CLI 也读不到。两条断裂叠加，
// Windows 上 task start/finish 全部降级、会话指针建立不起来。
//
// 改名后权威名是 SPECRUNE_CONTEXT_ID，读取与注入两侧都只用它——硬切，无兼容层
// （req:engineering#metadata-rename-contract）。
//
// 与 env_contract_test.go 的定向内容检查同一思路：
// 把关键行为钉在嵌入源码的文本断言上。断言的是「断裂的教训」而非
// 实现细节，改动实现时若这些断言碍事，先更新本文件与 req:cli-contract#env-extension-side-notes。

import (
	"strings"
	"testing"
)

func TestPiExtensionSessionBridge(t *testing.T) {
	src := readPluginFile(t, "pi/src/extension.ts")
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
		"export SPECRUNE_CONTEXT_ID=",
		"$env:SPECRUNE_CONTEXT_ID",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("扩展缺少 %q 注入语句", want)
		}
	}

	// 读取侧只认权威名。
	if !strings.Contains(src, `process.env.SPECRUNE_CONTEXT_ID`) {
		t.Error("扩展读取会话身份必须用权威名 SPECRUNE_CONTEXT_ID")
	}

	// 会话身份必须从宿主权威入口取：pi 的 ExtensionContext **没有** sessionId
	// 字段（docs/extensions.md 的 ctx.sessionManager 一节），只认 getSessionId()。
	// 以前事件与 ctx 上都找不到，于是整个会话身份一路退化到 pi_process_<pid>——
	// 进程级绑定，重启即丢，finish-work 也就没有任务可收尾。
	if !strings.Contains(src, "ctx?.sessionManager?.getSessionId?.()") {
		t.Error("扩展必须用 ctx.sessionManager.getSessionId() 取会话身份——这是 pi 唯一提供的入口")
	}
	// 键要带平台前缀，Go 侧 platformFromContextKey 才认得出会话归属哪个宿主。
	if !strings.Contains(src, "`pi_${trimmed}`") {
		t.Error("会话身份必须带 pi_ 前缀（否则 Go 侧 platformFromContextKey 退化成 session）")
	}
	// 两条废弃通道不能再被当作优先来源：真宿主不提供 sessionId，环境变量只可能是
	// 上一个进程遗留的。宿主通道必须排在最前面。
	if strings.Contains(src, "sessionId?: string;") {
		t.Error("PiContext 不应声明 sessionId——真宿主没有这个字段，声明它会掩盖缺陷")
	}

	// hasContextExport 必须整串识别权威名的赋值（POSIX 与 PowerShell
	// 两种写法都命中），而不是只看行首：`cd x && export SPECRUNE_CONTEXT_ID=…`
	// 这类写法曾经被漏检，命令会被再前缀一层。
	if !strings.Contains(src, `/SPECRUNE_CONTEXT_ID\s*=/.test(cmd)`) {
		t.Error("hasContextExport 应整串匹配身份变量赋值——只看行首会让非行首写法被重复注入")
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
	src := readPluginFile(t, "pi/src/extension.ts")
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
	src := readPluginFile(t, "pi/src/extension.ts")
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
	src := readPluginFile(t, "pi/src/extension.ts")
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

// TestPiExtensionHasNoSubagentTransport 钉住「Pi 扩展不注册模型工具、不自带子代理
// 运输层」（req:subagents#subagent-host-dispatch）。
//
// 缘起：扩展曾自带 GG/NB 双适配器——约九百行裸接缝字面量与轮询编排，代价是与第三方
// 扩展的实现细节耦合、与宿主的 delegate 工具互斥。裁决改为「派发交给宿主的模型工具」，
// 这条守卫把删除钉成可机械检查的形态：接缝字面量回来，必是有人又把运输层搬了回来。
func TestPiExtensionHasNoSubagentTransport(t *testing.T) {
	src := readPluginFile(t, "pi/src/extension.ts")
	for _, banned := range []string{
		"registerTool",
		"specrune_subagent",
		"@gotgenes/pi-subagents",
		"pi-subagents-lite",
		"SUBAGENTS_SERVICE_KEY",
		"Symbol.for",
		// 事件前缀整体禁：GG 用 subagents:started/completed/failed，NB 用 subagents:rpc:v1:*，
		// 只钉其中几个字面量会留出「换个事件名搬回来」的口子。
		"subagents:",
		"subagent:async-",
		"pi install npm:pi-subagents",
		"interface SubagentTransport",
	} {
		if strings.Contains(src, banned) {
			t.Errorf("pi 扩展重新出现子代理运输层痕迹 %q——派发归宿主模型工具（req:subagents#subagent-host-dispatch）", banned)
		}
	}
	// 识别层必须在：宿主装了哪家就点名哪家，一家都没有就明说没有。
	// 只删不添等于把派发指引一起删掉，主会话会重新变回「自己干」或幻觉出一个工具。
	for _, want := range []string{
		`const DELEGATE_TOOL_HINTS = ["acp_delegate", "subagent", "Agent"] as const;`,
		"function detectDelegateTool(pi: PiApi)",
		`const DISPATCH_SECTION = "specrune-dispatch";`,
		"options.sections[DISPATCH_SECTION] = dispatch;",
		"no sub-agent dispatch tool",
		// 两套角色语义：acp_delegate 不读 .pi/agents，必须映射到它自己的固定角色
		// （req:subagents#host-dispatch-detection）；pi-subagents 家族直接吃角色名。
		`agent: "worker"`,
		`agent: "reviewer"`,
		`agent: "researcher"`,
		"specrune-implement (implementation)",
		// curated context 由子代理自己编译：三条角色线各自把定义文件与 compile 角色配好，
		// 配错（implement 读 check 的角色定义）会让子代理用错视角干活。
		"specrune context compile --role ${role}",
		`.pi/agents/specrune-implement.md", "implement"`,
		`.pi/agents/specrune-check.md", "check"`,
		`.pi/agents/specrune-research.md", "research"`,
		"fan-out read-only check",
		"one requirements lens and one engineering lens",
		"same frozen diff and round",
		"assign every existing open/fixed finding to exactly one lens",
		"never run parallel implement or writable checks on the same task",
		// 无 sections 的老宿主走整体替换分支；这条分支丢了，派发纪律在这类宿主上整段消失。
		"systemPrompt:",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("pi 扩展缺宿主派发识别要素 %q（req:subagents#host-dispatch-guard）", want)
		}
	}
}

// TestPiAgentDefinitionsIntersectionFrontmatter 钉住 agent 定义的交集约束
// （req:subagents#host-dispatch-agent-definition）：三份定义的 frontmatter 只能用三家交集字段的扁平标量。
//
// GG 的解析器是真 YAML，Lite 是朴素解析器；`|` 块标量之类的 YAML 专有写法
// 在 Lite 侧会解析失败。定义层不排它（Lite 虽不进本期运输，文件要能被读）。
func TestPiAgentDefinitionsIntersectionFrontmatter(t *testing.T) {
	agents := readPluginAgentFiles(t, "pi")
	if len(agents) < 3 {
		t.Fatalf("embed 代理定义只有 %d 份，embed 资产可能缺失", len(agents))
	}
	for name, content := range agents {
		lines := strings.Split(content, "\n")
		if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
			t.Fatalf("%s 缺少 frontmatter", name)
		}
		end := -1
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				end = i
				break
			}
		}
		if end < 0 {
			t.Fatalf("%s frontmatter 未闭合", name)
		}
		for _, line := range lines[1:end] {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			before, after, ok := strings.Cut(trimmed, ":")
			if !ok {
				t.Errorf("%s frontmatter 行不是扁平键值: %q（req:subagents#host-dispatch-agent-definition）", name, line)
				continue
			}
			key := strings.TrimSpace(before)
			value := strings.TrimSpace(after)
			switch key {
			case "name", "description", "tools", "model", "thinking", "max_turns":
				// 三家交集字段（req:subagents#host-dispatch-agent-definition）。
			default:
				t.Errorf("%s frontmatter 字段 %q 不在三家交集内（req:subagents#host-dispatch-agent-definition）", name, key)
			}
			if strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
				t.Errorf("%s frontmatter 字段 %q 用了块标量——Lite 朴素解析器会解析失败（req:subagents#host-dispatch-agent-definition）", name, key)
			}
		}
	}
}
