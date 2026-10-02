package trellis

// 本文件锁住两条**跨宿主**契约：注入哨兵（W10）与逐轮熔断（W8）。
//
// 两条都跨语言边界（Go 常量 ↔ TS 字面量），没有编译器替我们兜底：TS 侧改错一个
// 字符，Go 侧永远编译通过，症状是「宿主去重认不出自己的块」或「桥卡死却不冷却」
// ——静默降级，外部看起来与「正常但没生效」完全一样。所以必须写成断言。

import (
	"regexp"
	"strings"
	"testing"

	"specrune/internal/trellis/ocplatform"
	"specrune/internal/trellis/piplatform"
)

// sentinelDeclRe 抓 TS 侧的哨兵字面量定义。
var sentinelDeclRe = regexp.MustCompile(`INJECTION_SENTINEL\s*=\s*"([^"]*)"`)

// TestInjectionSentinelIsIdenticalInBothHosts 钉住跨宿主去重约定（§4.5 / W10）。
//
// 失效模式：任一侧改了字面量（哪怕只差一个空格），跨宿主的「这块是不是我注入的」
// 判定立刻分叉——历史注入块认不出来，同一份内容叠多层，而两侧都不报错。
// 这条约定此前只对 Pi 成立：plugin.ts 全文无哨兵引用。
func TestInjectionSentinelIsIdenticalInBothHosts(t *testing.T) {
	for _, host := range []struct {
		name string
		src  string
	}{
		{"opencode/plugin.ts", ocplatform.PluginSource()},
		{"pi/extension.ts", piplatform.ExtensionSource()},
	} {
		m := sentinelDeclRe.FindStringSubmatch(host.src)
		if m == nil {
			t.Errorf("%s 未定义 INJECTION_SENTINEL——该宿主发出的注入块将无法被识别", host.name)
			continue
		}
		if m[1] != InjectionSentinel {
			t.Errorf("%s 的哨兵与 Go 侧不一致：\n  ts  = %q\n  go  = %q\n"+
				"两宿主的历史注入块将互相认不出，去重约定静默失效（§4.5）",
				host.name, m[1], InjectionSentinel)
		}
	}
}

// TestPluginCountsBridgeTimeoutAsFailure 钉住熔断覆盖超时（W8，§26.5）。
//
// 失效模式是本任务里最阴的一类：桥卡死时不回话，每轮都重试、永不冷却，症状是
// 「注入时灵时不灵且零报错」——恰好是熔断当初要消灭的那个。超时路径不调
// noteFailure 的话，这条预算就只是个装饰。
func TestPluginCountsBridgeTimeoutAsFailure(t *testing.T) {
	src := ocplatform.PluginSource()

	// 超时回调里必须先 noteFailure 再 finish，且这一路的 reason 必须是 timeout。
	re := regexp.MustCompile(`(?s)setTimeout\(\(\) => \{.{0,240}?noteFailure\(\).{0,240}?reason: "timeout"`)
	if !re.MatchString(src) {
		t.Error("超时回调未调用 noteFailure：桥卡死将不计入熔断，持续静默降级且无告警（§26.5）")
	}

	// 「连续失败」必须名副其实：成功后清零计数，否则偶发超时会在长会话里攒够
	// 三次，把一个基本健康的桥打进冷却，而告警文案却写着「连续 3 次」。
	if !regexp.MustCompile(`finish\(\{ ok: true, value:[\s\S]{0,80}?\}\);`).MatchString(src) {
		t.Error("插件源码形状与预期不符，成功路径断言需要复核")
	}
	if !regexp.MustCompile(`private noteSuccess\(\)`).MatchString(src) {
		t.Error("缺少成功后的计数重置：failures 只增不减，熔断判的就不再是「连续失败」")
	}
	// 重置必须真的接在成功分支上，否则 noteSuccess 只是一个没人调的死函数。
	if !regexp.MustCompile(`noteSuccess\(\);\s*\n\s*finish\(\{ ok: true`).MatchString(src) {
		t.Error("noteSuccess 未接在成功分支上——定义了却不被调用，计数器仍只增不减")
	}
}

// TestBothHostsDedupUnchangedVolatileSegment 钉住两宿主对易变段做**同一个**去重（W1）。
//
// 失效模式：易变段内含 GIT STATUS + RECENT COMMITS，一轮之内内容常常逐字节不变。
// 缺去重时同一段话每轮重发——模型看到的是重复内容，历史里却多了一份，成本上升且
// 没有任何报错。此前只有 Pi 做去重，OpenCode 无条件 push，两宿主行为不对称而
// 「两宿主同构」的说法仍然成立。
//
// 这里钉的是**结构**而非运行时行为：真实投递要靠 plugin_e2e_test.go（假 CLI 是
// POSIX 脚本，Windows 上 skip，在 CI 的 ubuntu + node22 上跑）。跨语言没有编译器
// 兜底，少一侧的结构在本机只能靠断言发现，所以这一层不能省。
func TestBothHostsDedupUnchangedVolatileSegment(t *testing.T) {
	// Pi：判「与上次不同才发」；OpenCode：判「与上次相同就不发」。方向相反但同源。
	for _, host := range []struct {
		name string
		src  string
	}{
		{"pi/extension.ts", piplatform.ExtensionSource()},
		{"opencode/plugin.ts", ocplatform.PluginSource()},
	} {
		if !strings.Contains(host.src, "lastTurn.get(") {
			t.Errorf("%s 没有逐轮去重：易变段内容未变时仍会被重复投递（§4.3-1 append-only）", host.name)
		}
	}

	// 去重表的容量必须封顶：宿主进程可能长时间不退出，逐轮覆盖同一 sessionID 时
	// 实际占用是「活跃会话数」量级，不封顶就是无界增长。
	if !strings.Contains(ocplatform.PluginSource(), "LAST_TURN_LIMIT") {
		t.Error("OpenCode 的去重表未设容量上限——长会话里是无界增长")
	}

	// OpenCode 的 push 必须真的被去重门控住（未变的分支在 if 里，push 在 else 里）。
	// 只断言「表存在」不够：一个永不读该表的空壳同样能通过。
	gated := regexp.MustCompile(`(?s)lastTurn\.get\([\s\S]{0,400}?\} else \{[\s\S]{0,400}?ev\.messages\.push\(`)
	if !gated.MatchString(ocplatform.PluginSource()) {
		t.Error("OpenCode 的易变段 push 未被去重门控——表在、比较在，但没有守在 push 之前")
	}
}
