package specrune

// 本文件锁住两条**跨宿主**契约：注入哨兵（W10）与逐轮熔断（W8）。
//
// 两条都跨语言边界（Go 常量 ↔ TS 字面量），没有编译器替我们兜底：TS 侧改错一个
// 字符，Go 侧永远编译通过，症状是「宿主去重认不出自己的块」或「桥卡死却不冷却」
// ——静默降级，外部看起来与「正常但没生效」完全一样。所以必须写成断言。

import (
	"regexp"
	"strings"
	"testing"

	"specrune/internal/specrune/dshplatform"
	"specrune/internal/specrune/ocplatform"
	"specrune/internal/specrune/piplatform"
)

// sentinelDeclRe 抓宿主资产里的哨兵字面量**声明**。行首锚定 + 只认 const/export const，
// 避免把注释里出现的 `INJECTION_SENTINEL = "…"` 当成真声明——否则声明被删掉后
// 这条契约测试还会绿，恰好是最坏的一类假阴性。
var sentinelDeclRe = regexp.MustCompile(`(?m)^\s*(?:export\s+)?const\s+INJECTION_SENTINEL\s*=\s*"([^"]*)"`)

// TestInjectionSentinelIsIdenticalAcrossHosts 钉住跨宿主去重约定（req:injection-chain#subagent-dispatch / W10）。
//
// 失效模式：任一侧改了字面量（哪怕只差一个空格），跨宿主的「这块是不是我注入的」
// 判定立刻分叉——历史注入块认不出来，同一份内容叠多层，而两侧都不报错。
// 这条约定此前只对 Pi 成立：plugin.ts 全文无哨兵引用。
//
// 断言分两层：「各宿主彼此一致」+「与 Go 侧 InjectionSentinel 逐字相等」。
// Go 侧识别只认新哨兵，宿主写旧值即是断链。
func TestInjectionSentinelIsIdenticalAcrossHosts(t *testing.T) {
	var hostSentinel string
	for _, host := range []struct {
		name string
		src  string
	}{
		{"opencode/plugin.ts", ocplatform.PluginSource()},
		{"pi/extension.ts", piplatform.ExtensionSource()},
		{"dsh/plugin.js", dshplatform.PluginSource()},
	} {
		m := sentinelDeclRe.FindStringSubmatch(host.src)
		if m == nil {
			t.Errorf("%s 未定义 INJECTION_SENTINEL——该宿主发出的注入块将无法被识别", host.name)
			continue
		}
		if hostSentinel == "" {
			hostSentinel = m[1]
		} else if m[1] != hostSentinel {
			t.Errorf("两宿主哨兵不一致：\n  first = %q\n  %s = %q\n"+
				"历史注入块将互相认不出，去重约定静默失效（req:injection-chain#subagent-dispatch）",
				hostSentinel, host.name, m[1])
		}
		if m[1] != InjectionSentinel {
			t.Errorf("%s 的哨兵 %q 与 Go 侧 InjectionSentinel %q 不逐字相等——"+
				"宿主写入的注入块会被当成普通内容再叠一层",
				host.name, m[1], InjectionSentinel)
		}
	}
}

// TestPluginCountsBridgeTimeoutAsFailure 钉住熔断覆盖超时（W8，req:architecture#bridge-degradation-contract）。
//
// 失效模式是本任务里最阴的一类：桥卡死时不回话，每轮都重试、永不冷却，症状是
// 「注入时灵时不灵且零报错」——恰好是熔断当初要消灭的那个。超时路径不调
// noteFailure 的话，这条预算就只是个装饰。
func TestPluginCountsBridgeTimeoutAsFailure(t *testing.T) {
	src := ocplatform.PluginSource()

	// 超时回调里必须先 noteFailure 再 finish，且这一路的 reason 必须是 timeout。
	re := regexp.MustCompile(`(?s)setTimeout\(\(\) => \{.{0,240}?noteFailure\(\).{0,240}?reason: "timeout"`)
	if !re.MatchString(src) {
		t.Error("超时回调未调用 noteFailure：桥卡死将不计入熔断，持续静默降级且无告警（req:architecture#bridge-degradation-contract）")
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

// TestHostDedupFollowsPersistenceNotSymmetry 钉住「去重必须服从持久化语义，
// 而不是服从两宿主要看起来一致」。
//
// 这条断言是**反向**的：它在 OpenCode 侧要求「不存在」逐轮去重。原因是一次真实事故
// （`10-03-revert-oc-volatile-dedupe`）——此前把 pi 侧的 lastTurn 去重照抄到
// OpenCode，而两者的持久化语义相反：
//
//	pi       append-only 消息**进历史** → 未变不重发是对的（历史已有一份）
//	opencode ev.messages**不进历史**    → 未变不投递 = 该轮没有易变段与面包屑
//
// 后者不是省 token，是**丢信息**：模型会突然失去 git 状态、当前任务与 workflow 引导，
// 且没有任何报错——「注入好像偶尔不生效」正是最难归因的症状。
//
// 写这条测试的动机：那个 bug 之所以能通过 check 环节，是因为当时的断言只验**结构**
// （表在、比较在、push 被门控），没人问「不投递时这一轮还剩什么」。断言的方向对了，
// 问题问错了。同样的直觉（两宿主要对齐）必须在这里被明确挡住。
func TestHostDedupFollowsPersistenceNotSymmetry(t *testing.T) {
	oc := ocplatform.PluginSource()
	pi := piplatform.ExtensionSource()

	// Pi 侧**必须**保留 lastTurn：它的消息进历史，不去重才有意义。
	if !strings.Contains(pi, "lastTurn.get(") {
		t.Error("pi/extension.ts 缺少 lastTurn 去重——pi 的易变段是 append-only 消息、进历史，" +
			"逐字节未变时重复投递才是噪声（req:injection-chain#injection-pipeline-hard-constraints）")
	}

	// OpenCode 侧**必须没有**去重：ev.messages 不进持久历史。
	//
	// 判据分两层，缺一不可：
	//  1. 标识符层——去重的表/键/记录函数一个都不该存在。
	//  2. 结构层——`parts.length > 0` 判定块内，投递**无条件**：不容任何分支、
	//     短路或提前返回。
	//
	// 只做第 1 层会被「换个名字再造一次」绕过，那恰恰是最自然的重犯方式。
	ocCode := stripTSComments(oc)
	for _, banned := range []struct{ ident, why string }{
		{"lastTurn", "去重表不该存在：ev.messages 不进持久历史，跳过投递会让该轮丢失易变段与面包屑"},
		{"markTurn", "送达状态记录函数不该存在——没有跨轮留存的对象可记"},
		{"scopedTurnKey", "去重键不该存在——同上"},
		{"LAST_TURN_LIMIT", "去重表容量上限不该存在：表本身就不该有"},
	} {
		// 匹配**剥掉注释后的代码**而不是裸标识符：plugin.ts 会正当引用
		// `lastTurn` 来解释「为何不去重」，不剥注释就只能退回声明式正则
		// （`const x =` / `function x`），而那种判据会漏掉 `let`/`var`、带
		// 类型标注的声明与箭头函数——也就是漏掉同一处去重的不同写法。
		if regexp.MustCompile(`\b` + banned.ident + `\b`).MatchString(ocCode) {
			t.Errorf("ocplatform/plugin.ts 仍含去重代码（标识符 %s）：%s"+
				"\n  判据：这份内容下一轮还在不在？在 → 可去重；不在 → 去重即丢信息。"+
				"\n  见 10-03-revert-oc-volatile-dedupe（该去重由 10-02 的 W1 引入，已撤销）。",
				banned.ident, banned.why)
		}
	}

	// 结构层分两步：先把长度守卫钉死，再检查守卫块体内部。
	//
	// 守卫必须**恰好**是长度检查。写成 `if (parts.length > 0 && !alreadySent) {`
	// 就把门控藏进了条件里——它落在下面那个窗口之外，只靠窗口查不出来。
	if !regexp.MustCompile(`parts\.length > 0\) \{`).MatchString(ocCode) {
		t.Error("易变段的长度守卫不再是纯长度判断（应为 `if (parts.length > 0) {`）：" +
			"多出来的条件就是投递门控——ev.messages 不进持久历史，跳过即该轮丢失易变段与面包屑")
	}

	// 窗口取该守卫的**整个块体**：起于守卫之后（守卫本身合法），止于「注入易变段」
	// 那行 debug 之前。
	//
	// 终点为什么卡在那行 debug：它自身含一个日志用的三元表达式
	// （`${hasBreadcrumb ? "有" : "无"}`），窗口再往后收一格就会把正常代码判成门控。
	// 别把这个锚点"简化"成后面的 `跳过易变段`——那会让下面 `?` 的检查必然误报。
	const (
		beginAnchor = "if (parts.length > 0) {"
		endAnchor   = "debug(`注入易变段"
	)
	window := extractBetween(ocCode, beginAnchor, endAnchor)
	if window == "" {
		// 取不到窗口 = 锚点漂移。这**必须**报错而不是跳过：静默跳过等于把这条
		// 反向断言整个关掉，而它唯一的职责就是拦住「两宿主要对齐」的直觉。
		t.Fatalf("取不到易变段投递窗口（锚点 %q → %q）：plugin.ts 的形状变了，这条断言"+
			"必须同步复核，否则反向断言形同虚设", beginAnchor, endAnchor)
	}
	if !strings.Contains(window, "ev.messages.push(") {
		t.Errorf("OpenCode 的易变段组装窗口里找不到 ev.messages.push：投递路径变了，需复核。\n%s", window)
	}
	// 换名的同类门控（`const alreadySent = …; if (!alreadySent) push`、
	// `alreadySent ? … : push`、提前 `return`）都在这组关键字的覆盖范围内。
	for _, kw := range []string{"if (", "switch (", "while (", "return", "break", "continue", "throw", "&&", "||", "?"} {
		if strings.Contains(window, kw) {
			t.Errorf("OpenCode 的易变段投递仍被条件化（组装到 push 之间出现 %q）：\n%s\n"+
				"ev.messages 不进持久历史，任何条件投递都可能让该轮丢失易变上下文。", kw, window)
		}
	}
}

// TestStripTSCommentsKeepsCodeAndDropsProse 钉住 stripTSComments 自己。
//
// 它是反向断言的地基：一旦它把代码误当注释吞掉（最典型的是把字符串里的 `//`
// 当成注释），下面那条「去重标识符不存在」的断言就会**永远绿**——症状与「bug 已
// 修」完全一样，是最坏的一类假阴性。
func TestStripTSCommentsKeepsCodeAndDropsProse(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"行注释", "a // lastTurn\nb", "a \nb"},
		{"块注释", "a /* lastTurn */ b", "a   b"},
		{"字符串里的 //", "a = \"http://x\"; // c", "a = \"http://x\"; "},
		{"模板内的转义反引号", "a = `\\`x\\` // y`;", "a = `\\`x\\` // y`;"},
		{"模板内的普通引号", "a = `${x ? \"y\" : \"z\"}`;", "a = `${x ? \"y\" : \"z\"}`;"},
		// plugin.ts:538 真有一行这种形状（`${cond ? \`…\` : ""}`）。本实现不追踪
		// `${}` 嵌套，反引号按出现次序两两配对——内容因此被逐字保留，只是状态机
		// 并不知道自己在插值里。这条用例把这个已知边界钉住：将来若有人改成会误吞
		// `//` 的实现，它会先在这里变红。
		{"模板内的嵌套反引号", "a = `${x ? `y` : `z`}`;", "a = `${x ? `y` : `z`}`;"},
	} {
		if got := stripTSComments(c.src); got != c.want {
			t.Errorf("%s：\n  got  %q\n  want %q", c.name, got, c.want)
		}
	}
}

// extractBetween 取 src 中 begin..end 之间的片段（不含 end 本身）。找不到返回 ""。
func extractBetween(src, begin, end string) string {
	_, after, ok := strings.Cut(src, begin)
	if !ok {
		return ""
	}
	before, _, ok := strings.Cut(after, end)
	if !ok {
		return ""
	}
	return before
}

// stripTSComments 去掉 TS 源码里的注释，只留代码。
//
// 反向断言要在**代码**里找去重标识符，而 plugin.ts 有大段注释正当引用 `lastTurn`
// 来解释「为何不去重」。剥掉注释之后判据就能用裸标识符：既不会把说明文字当成
// 代码而误报，也不会漏掉 `let`/`var`、带类型标注的声明这些声明式正则照顾不到的
// 写法。
//
// 只处理 `//` 与块注释，并跳过字符串/模板字面量（含反斜杠转义）：把字面量里的
// `//` 当成注释会把后半行代码整段吞掉，那是假阴性里最糟的一种——症状与「bug 已
// 修」一模一样。正则字面量不特殊处理：本文件的两处正则不含 `//`、块注释记号或
// 引号，逐字符透传即可。
func stripTSComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			// 丢弃到行尾，换行本身保留（保住行数，报错时才读得懂）。
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				b.WriteByte('\n')
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			// 整段丢弃后补一个空格：直接拼接会把两侧记号粘成一个（`a/**/b` → `ab`）。
			i += 2
			for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
				i++
			}
			if i+1 < len(src) {
				i++ // 落在 '/' 上，外层再 ++ 越过它
			}
			b.WriteByte(' ')
		case c == '"' || c == '\'' || c == '`':
			// 连引号带转义整段透传，避免把内容里的 `//` 误判成注释。
			q := c
			b.WriteByte(c)
			i++
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					b.WriteByte(src[i])
					b.WriteByte(src[i+1])
					i += 2
					continue
				}
				b.WriteByte(src[i])
				if src[i] == q {
					break
				}
				i++
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
