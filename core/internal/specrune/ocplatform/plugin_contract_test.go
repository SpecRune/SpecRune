package ocplatform

import (
	"strings"
	"testing"
)

// 这组测试把 req:injection-runtime#opencode-rpc-injection 的修复钉在插件源码文本上。
//
// 为什么用文本断言而不是行为测试：插件是 TS 资产，由 Bun 在宿主里加载，Go 侧
// 没有能驱动它的运行时。已有的先例是 env_contract_test.go 对内嵌 TS 做文本扫描，
// 以及 pi_extension_bridge_test.go 把行为钉在源码文本上——同一思路。
//
// 每条断言都对应一个**已经真实发生过的**失效模式，不是形式主义。

// TestPluginDoesNotCallContextCompile 钉住「逐轮注入不再调子代理派发专用方法」。
//
// 失效模式：context.compile 要求会话已绑定任务，无任务时守护进程回业务错误，
// 插件按设计静默跳过 → 模型收到零上下文，且永远拿不到 workflow.state 的
// no_task 引导块。症状是「注入静默失效」，极难归因（曾被 worktree 缺陷掩盖）。
func TestPluginDoesNotCallContextCompile(t *testing.T) {
	src := PluginSource()
	// 带引号才是调用点；注释里出现过这个名字（说明来龙去脉），不算。
	if strings.Contains(src, `"context.compile"`) {
		t.Error("插件仍在调用 context.compile：逐轮注入必须走 session.context + workflow.state（req:injection-runtime#opencode-rpc-injection）")
	}
}

// TestPluginInjectsPerTurnViaSessionContext 钉住逐轮注入的两个方法都在。
//
// 失效模式：只留其一时，模型要么没有身份/路径（缺 stable），要么没有
// workflow-state 面包屑（缺 workflow.state，等于没有 phase 引导）。
func TestPluginInjectsPerTurnViaSessionContext(t *testing.T) {
	src := PluginSource()
	// split 一次调用拿两段：分两次调会把 BuildSessionContext 的 git 成本翻倍，
	// 200ms 逐轮预算（req:injection-chain#injection-pipeline-hard-constraints）顶不住，实测首次调用 timeout。
	for _, want := range []string{`"session.context"`, `"workflow.state"`, `mode: "split"`} {
		if !strings.Contains(src, want) {
			t.Errorf("插件缺少 %s（req:injection-runtime#rpc-injection-contract）", want)
		}
	}
}

// TestPluginHasNoBudgetConstants 钉住预算档位表**只存在于 Go 侧**。
//
// 断言方向是被 req:architecture#bridge-budget-tiers 反转过的：原先这里断言「两个预算常数存在」，那是
// TS 侧自带预算的形态。两个宿主即将（现已）共用同一座 stdio 桥，预算只能有
// 一个来源——`cli/hookserve.go` 按方法查表。TS 侧再写一份常数不只是冗余：
// 它正是「Pi 至今每轮静默超时」的成因（单一 200ms 对 372ms 实测成本），
// 症状是「注入时灵时不灵」且没有任何报错。
//
// 只禁「预算」类常数，不禁兜底超时：扩展仍需要「等不到响应就降级」的
// 超时兜底（BRIDGE_FALLBACK_MS），它不是决定成败的预算值。
func TestPluginHasNoBudgetConstants(t *testing.T) {
	src := PluginSource()
	for _, banned := range []string{"BUDGET_MS", "CONTEXT_DEADLINE_MS", "COMPILE_BUDGET_MS"} {
		if strings.Contains(src, banned) {
			t.Errorf("插件出现 TS 侧预算常数 %s——预算档位表只存在于 Go 侧（req:architecture#bridge-budget-tiers）", banned)
		}
	}
}

// TestPluginSpawnsPerCallHookServe 钉住注入桥的进程形态（req:architecture#injection-bridge-process-shape）。
//
// 失效模式有几类，每一类都对应一次真实事故或一类整类故障：
//   - 回到套接字：套接字路径长度、用户级运行时目录、访问令牌、peer credentials
//     四类问题一并回来（req:engineering#transport-af-unix-retired / req:engineering#runtime-directory-retired / req:architecture#daemon-lifecycle-retired）。
//   - detached：子进程不绑宿主生命周期，2026-09-25 那次「两分钟倍增出上百
//     进程」的递归拉起事故整类成因在结构上无法消失。
//   - token：桥只与自己的父进程通信，不该有鉴权面。
func TestPluginSpawnsPerCallHookServe(t *testing.T) {
	src := PluginSource()
	if !strings.Contains(src, `"hook-serve"`) {
		t.Error("插件未 spawn `hook-serve` 子进程——注入链必须走 stdio 桥（req:architecture#injection-bridge-process-shape）")
	}
	if strings.Contains(src, `"daemon", "run"`) {
		t.Error("插件仍在 spawn `daemon run`——全局单例进程已随注入链改造退出（req:architecture#injection-bridge-process-shape）")
	}
	if strings.Contains(src, "daemon.token") {
		t.Error("插件仍在读访问令牌——stdio 桥无鉴权面，令牌随守护进程一起消失（req:architecture#injection-bridge-process-shape）")
	}
	if strings.Contains(src, `from "node:net"`) {
		t.Error("插件仍 import node:net——套接字路径已整体退役（req:architecture#injection-bridge-process-shape）")
	}
	// detached 的缺席要显式钉住：它是「父子同生共死」这条结构性收益的开关。
	if strings.Contains(src, "detached: true") {
		t.Error("插件仍以 detached 拉起子进程——宿主退出后残留进程的风险回来了（req:architecture#injection-bridge-process-shape）")
	}
}

// TestPluginHasNoResidentBridgeState 钉住 TS 侧**不存在常驻复用结构**
// （req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache / req:architecture#bridge-guard-mechanism）。
//
// 断言方向是被 req:architecture#bridge-no-cache 的实测反转过的。常驻版的整套机制（child 引用、`pending`
// 请求表、按 id 配对响应、`alive()` 存活探测、跨调用的 buf 累积）都是为
// 「一个进程服务多轮」服务的，而 per-call 之后**一次调用只发一帧、只读一帧，
// 响应错配在结构上不可能发生**——那套机制失去存在理由。
//
// 它们不只是冗余：每一件都是「长命进程里的状态需要保持新鲜」带来的义务，
// 而新进程没有状态，也就不需要新鲜。留着它们等于把 req:architecture#bridge-no-cache 列出的整类故障
// （读 deadline 杀死常驻桥、哨兵失效的空操作、漏掉的写路径）重新请回来。
func TestPluginHasNoResidentBridgeState(t *testing.T) {
	src := PluginSource()
	// 字段与方法的完整声明形态（带 `private` 前缀）——比裸词更精确，
	// 免得注释里出现这些词就误报。
	for _, banned := range []string{
		"private child",    // 保存 child 引用
		"private pending",  // pending 请求表
		"private nextId",   // 按 id 配对响应
		"private buf",      // 跨调用累积的缓冲
		"private alive",    // 存活探测
		"private starting", // 并发 spawn 去重（只为常驻存在）
		"private drop",     // 销毁常驻实例
		"private failAll",  // 批量作废在飞请求
		"this.child",       // 同上（this 形式）
	} {
		if strings.Contains(src, banned) {
			t.Errorf("插件出现常驻复用结构 %q——per-call 之后一次调用只发一帧、"+
				"只读一帧，响应错配结构上不可能发生（req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache）", banned)
		}
	}
	// 反向确认：per-call 的收束动作必须在场（读完即毁，不留活进程）。
	// child.stdout?.on("close") 是「桥没给帧就收流」的快速失败：缺了它，子进程
	// 提前退出（超预算、崩溃、半截帧）时宿主会干等 BRIDGE_FALLBACK_MS 走完，
	// 而 injectContext 逐轮要发两次调用——那就是 3s 停顿，正好违反
	// 「绝不阻塞推理循环」（req:architecture#bridge-degradation-contract）。
	for _, want := range []string{"child.stdin?.end()", "child.kill()", "detached: false", `child.stdout?.on("close"`} {
		if !strings.Contains(src, want) {
			t.Errorf("per-call 桥缺少 %q——读完不终止子进程就等于白养进程（req:architecture#injection-bridge-process-shape）", want)
		}
	}
	// 熔断必须留着：per-call 下每轮都 spawn，二进制缺失会让每轮都失败，
	// 熔断是唯一的止血手段（req:architecture#bridge-degradation-contract）。
	for _, want := range []string{"MAX_SPAWN_FAILURES", "RETRY_COOLDOWN_MS"} {
		if !strings.Contains(src, want) {
			t.Errorf("per-call 桥缺少熔断 %q——每轮都 spawn 时它是唯一的止血手段（req:architecture#bridge-degradation-contract）", want)
		}
	}
}

// TestPluginLaunchesNpmCmdShimOnWindows 钉住 npm 安装形态的 Windows 起桥路径
// （req:backend/npm-distribution#launcher-contract）。
//
// 失效模式：npm 全局 bin 只有 specrune.cmd，插件写死 specrune.exe 时 spawn
// 直接 ENOENT/EINVAL；桥起不来 → 每轮注入降级，而错误只出现在宿主日志里。
// 只加 .cmd 定位还不够：spawn 不能直接执行 .cmd，必须经 cmd.exe；超时只 kill
// cmd.exe 又会把真正的 specrune 子进程留成孤儿。
func TestPluginLaunchesNpmCmdShimOnWindows(t *testing.T) {
	src := PluginSource()
	for _, want := range []string{
		`"SPECRUNE_BIN"`,
		`"specrune.exe"`,
		`"specrune.cmd"`,
		`"cmd.exe"`,
		`"taskkill"`,
		"windowsVerbatimArguments: true",
		`"/d"`,
		`"/s"`,
		`"/c"`,
		`"/T"`,
		`"/F"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("插件缺少 %s——npm 安装的 Windows 起桥路径不完整（req:backend/npm-distribution#launcher-contract）", want)
		}
	}
	if !strings.Contains(src, `/\.(?:cmd|bat)$/i`) {
		t.Error("SPECRUNE_BIN 未识别 .cmd/.bat 后缀——指向 shim 时仍会直接 spawn")
	}
	envIdx := strings.Index(src, `process.env["SPECRUNE_BIN"]`)
	exeIdx := strings.Index(src, `findOnPath("specrune.exe")`)
	cmdIdx := strings.Index(src, `findOnPath("specrune.cmd")`)
	if envIdx < 0 || exeIdx < 0 || cmdIdx < 0 || envIdx >= exeIdx || exeIdx >= cmdIdx {
		t.Errorf("定位顺序必须是 SPECRUNE_BIN → specrune.exe → specrune.cmd（index: env=%d exe=%d cmd=%d）", envIdx, exeIdx, cmdIdx)
	}
}

// TestPluginTicketRegexAcceptsWindowsPaths 钉住 shell 票据的正则认得 Windows 调用形态。
//
// 失效模式：正则只认裸 `specrune` 时，Windows 上带路径与 .exe 的调用（agent 的
// 常态：`& bin\specrune.exe task start <ref>`）一律不匹配 → 票据不写 →
// `task start` 走降级模式、指针绑不上。症状「绑不上 session」与 worktree 缺陷
// 同表，极易互相掩盖。
//
// 这里只能做文本断言：TS 正则用 `\b`，Go 的 RE2 不支持，无法在 Go 侧求值。
// 真正验行为要靠 e2e（跑一次 opencode run，看 shell-tickets 目录是否落文件）。
func TestPluginTicketRegexAcceptsWindowsPaths(t *testing.T) {
	src := PluginSource()
	// 路径前缀组 + 可选 .exe：缺任何一个，Windows 调用就匹配不上。
	for _, want := range []string{`(?:[^\s;&|]*[\\/])?specrune(?:\.exe)?`} {
		if !strings.Contains(src, want) {
			t.Errorf("票据正则未认路径前缀与 .exe（req:injection-runtime#windows-shell-ticket）：缺少 %s", want)
		}
	}
	// 旧形态（裸 \bspecrune\s+task）必须已经不存在，否则等于没改。
	if strings.Contains(src, `\bspecrune\s+task`) {
		t.Error("票据正则仍是只认裸 specrune 的旧形态（req:injection-runtime#windows-shell-ticket）")
	}
}

// TestPluginTicketBridgesSessionRecord 钉住 `session record` 也在票据写端。
//
// 失效模式：正则与 Go 侧白名单都只认 task 的 start/current/finish，于是
// OpenCode 下 `session record` 永远拿不到会话身份——而记录头的 session /
// platform / task 三项全靠它。症状与「OpenCode 绑不上 session」同表，Pi 走
// 注入变量却正常，于是同一个缺口在两个宿主上表现不同，最容易被读成宿主 bug。
//
// 与上一条一样只能文本断言（TS 正则在 Go 的 RE2 里无法求值）。
func TestPluginTicketBridgesSessionRecord(t *testing.T) {
	src := PluginSource()
	if !strings.Contains(src, `session\s+(record)`) {
		t.Error("票据正则未覆盖 session record：OpenCode 靠票据拿会话身份，" +
			"少这一条，记录头的 session/platform/task 恒空（req:injection-runtime#shell-ticket-contract）")
	}
}

// 失效模式：OpenCode v2 的 Message 是 { id, role, content, metadata }。写成
// `parts` 时 push 不抛错（JS 数组 push 无运行时校验），但内容不会到达模型——
// 表现为「注入日志打了字节数、模型却看不见」，是纯静默失效。
func TestPluginPushesVolatileViaContentNotParts(t *testing.T) {
	src := PluginSource()
	// 只钉字段名与形状，不钉 text 的**表达式**：`text` 已随哨兵与去重改造而变
	// （`${INJECTION_SENTINEL}\n${text}`），钉字面量会在每次内容组装调整时
	// 假报，而这条契约要防的从来不是表达式本身。
	//
	// 但载荷键名 `text` 仍必须钉住：宿主 Message 的正文读 `.text`，写成
	// `.body` 之类不会编译报错、不会打日志，只是模型**看不见内容**——正是
	// 本用例要防的静默失效。断点取在 `text:`（键名末的冒号），既容忍表达式
	// 变化又保住字段形状。
	if !strings.Contains(src, `content: [{ type: "text", text:`) {
		t.Error("易变段 push 未用 content 字段（req:injection-runtime#rpc-injection-contract；Message 形状实测为 content 而非 parts）")
	}
	if strings.Contains(src, "parts: [") {
		t.Error("插件出现 parts: 字段——Message 用 content，parts 会静默丢失注入内容")
	}
}

// no_task 模板源的 --slug 守护不在本包：ocplatform 的测试 import specrune 会成环
// （specrune 经 managedpaths.go 反向依赖 ocplatform），该断言落在模板的家
// （specrune 包 workflowtemplates_notask_test.go 的 TestNoTaskTemplatesKeepSlugExample），
// 且它钉的本就是模板源自己。

// TestPluginConsultsHostForSubagentDetection 钉子代理判定咨询宿主（req:injection-runtime#workflow-state-decision）。
//
// 失效模式：删掉 ctx.session.get 的调用后插件照常注入、一切走主会话路径——
// req:injection-runtime#workflow-state-consistency 的矛盾口径静默回归，子代理重新收到 no_task 建任务引导，而全部测试
// （除 harness）都还绿着。parentID 判据必须同场：agent 名单会漂移（内置改名、
// 用户自定义），只配辅助信号，不做主判定（research/01 §4 旁路评级）。
func TestPluginConsultsHostForSubagentDetection(t *testing.T) {
	src := PluginSource()
	if !strings.Contains(src, "session.get") {
		t.Error("插件不再调用 ctx.session.get——子代理判定脱离宿主事实，矛盾口径静默回归（req:injection-runtime#workflow-state-decision）")
	}
	if !strings.Contains(src, "parentID") {
		t.Error("插件不再以 parentID 判定子代理——agent 名单会漂移，不得做主判定（req:injection-runtime#workflow-state-decision）")
	}
}

// TestPluginPassesRoleForSubagentSessions 钉 role 传参（req:injection-runtime#workflow-state-decision）。
//
// 失效模式：判定在、传参丢——workflow.state 永远不带 role，Go 侧的 delegated
// 分支不可达，修了等于没修；症状与病灶期完全相同（子代理收 no_task 引导），
// 且 Go 侧自己的测试全绿（语义在 Go，接线断了只有这里看得见）。
func TestPluginPassesRoleForSubagentSessions(t *testing.T) {
	src := PluginSource()
	if !strings.Contains(src, `role: "subagent"`) {
		t.Error("插件未向 workflow.state 传 role: \"subagent\"——delegated 分支不可达，req:injection-runtime#workflow-state-consistency 修复形同虚设")
	}
	// 判定失败降级的方向性：role 只在判定成立时出现，缺省路径不得带上它
	// （缺省 = 逐字节现行为，req:injection-runtime#opencode-rpc-injection/req:task-lifecycle#task-create-slug-required 语义锁定）。条件展开写法是唯一形态，
	// 换成无条件 params.role = ... 会把主会话也标成子代理。
	if !strings.Contains(src, "isSub ? { role: \"subagent\" } : {}") {
		t.Error("role 传参未做条件展开——缺省路径必须逐字节现行为（req:injection-runtime#workflow-state-decision design D2）")
	}
}
