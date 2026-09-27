package ocplatform

import (
	"strings"
	"testing"
)

// 这组测试把需求规格 §23 的修复钉在插件源码文本上。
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
		t.Error("插件仍在调用 context.compile：逐轮注入必须走 session.context + workflow.state（规格 §23）")
	}
}

// TestPluginInjectsPerTurnViaSessionContext 钉住逐轮注入的两个方法都在。
//
// 失效模式：只留其一时，模型要么没有身份/路径（缺 stable），要么没有
// workflow-state 面包屑（缺 workflow.state，等于没有 phase 引导）。
func TestPluginInjectsPerTurnViaSessionContext(t *testing.T) {
	src := PluginSource()
	// split 一次调用拿两段：分两次调会把 BuildSessionContext 的 git 成本翻倍，
	// 200ms 逐轮预算（§4.3-3）顶不住，实测首次调用 timeout。
	for _, want := range []string{`"session.context"`, `"workflow.state"`, `mode: "split"`} {
		if !strings.Contains(src, want) {
			t.Errorf("插件缺少 %s（规格 §23.2）", want)
		}
	}
}

// TestPluginBudgetIsTieredByMethod 钉住逐轮预算按方法分档。
//
// 失效模式：单一 200ms 预算下，session.context 每次都超时（实测成本 372ms），
// 稳定段与易变段静默丢失，只有不跑 git 的面包屑能到。症状是「注入时灵时不灵」，
// 且没有任何报错——正是这次排查花掉最久的地方。
func TestPluginBudgetIsTieredByMethod(t *testing.T) {
	src := PluginSource()
	for _, want := range []string{`const DEFAULT_BUDGET_MS = 200`, `const SESSION_CTX_BUDGET_MS = 800`} {
		if !strings.Contains(src, want) {
			t.Errorf("缺少预算常量 %s（规格 §25）", want)
		}
	}
	// session.context 的调用点必须显式传高档预算，否则常量定义了也没用。
	if !strings.Contains(src, `}, SESSION_CTX_BUDGET_MS);`) {
		t.Error("session.context 调用点未传 SESSION_CTX_BUDGET_MS（规格 §25）")
	}
	// 旧的单档常量名不该残留。
	if strings.Contains(src, "COMPILE_BUDGET_MS") {
		t.Error("仍存在 COMPILE_BUDGET_MS 单档预算常量（规格 §25 已改为分档）")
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
			t.Errorf("票据正则未认路径前缀与 .exe（规格 §24）：缺少 %s", want)
		}
	}
	// 旧形态（裸 \bspecrune\s+task）必须已经不存在，否则等于没改。
	if strings.Contains(src, `\bspecrune\s+task`) {
		t.Error("票据正则仍是只认裸 specrune 的旧形态（规格 §24）")
	}
}

// 失效模式：OpenCode v2 的 Message 是 { id, role, content, metadata }。写成
// `parts` 时 push 不抛错（JS 数组 push 无运行时校验），但内容不会到达模型——
// 表现为「注入日志打了字节数、模型却看不见」，是纯静默失效。
func TestPluginPushesVolatileViaContentNotParts(t *testing.T) {
	src := PluginSource()
	if !strings.Contains(src, "content: [{ type: \"text\", text }]") {
		t.Error("易变段 push 未用 content 字段（规格 §23.2；Message 形状实测为 content 而非 parts）")
	}
	if strings.Contains(src, "parts: [") {
		t.Error("插件出现 parts: 字段——Message 用 content，parts 会静默丢失注入内容")
	}
}
