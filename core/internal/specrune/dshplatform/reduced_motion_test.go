package dshplatform

import (
	"regexp"
	"strings"
	"testing"
)

// cssRule 是一条 CSS 规则，reduced 标记它是否位于
// prefers-reduced-motion: reduce 块内。
type cssRule struct {
	selector string
	body     string
	reduced  bool
}

// animationDecl 取出一条 animation 声明的值，用来区分「主动画」与
// 「显式关掉」——后者（animation:none）本来就是降级写法，不该要求它再被覆盖。
var animationDecl = regexp.MustCompile(`animation\s*:\s*([^;}]+)`)

// hasActiveAnimation 判断声明体里是否有真正的动画（值不是 none）。
func hasActiveAnimation(body string) bool {
	for _, m := range animationDecl.FindAllStringSubmatch(body, -1) {
		if strings.TrimSpace(m[1]) != "none" {
			return true
		}
	}
	return false
}

// cssComment 匹配 CSS 注释：解析前必须先剥掉，否则注释会被当成选择器前缀
// （注释就写在规则前面，collectRules 从上一个 `}` 之后一路扫到 `{`）。
var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// collectRules 把 CSS 切成规则列表，递归展开 @media 外壳。
//
// 不用正则切规则：降级块的选择器是跨行写的（`.sp-welcomeRune,` 换行
// `.sp-wl1,` …），按行匹配会整条漏掉——第一版测试正是这么误报的。
func collectRules(css string, inReduced bool, out *[]cssRule) {
	i := 0
	for i < len(css) {
		open := strings.IndexByte(css[i:], '{')
		if open < 0 {
			return
		}
		open += i
		selector := strings.TrimSpace(css[i:open])

		// 声明体：花括号配平（@media 与规则都适用）
		depth, j := 1, open+1
		for j < len(css) && depth > 0 {
			switch css[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
			j++
		}
		if j > len(css) {
			return
		}
		body := css[open+1 : j-1]

		switch {
		case strings.HasPrefix(selector, "@media"):
			reduced := inReduced || strings.Contains(selector, "prefers-reduced-motion")
			collectRules(body, reduced, out)
		case strings.HasPrefix(selector, "@"):
			// @keyframes / @font-face：内部不是选择器，整体跳过
		case selector == "":
			// 注释残段
		default:
			*out = append(*out, cssRule{selector: selector, body: body, reduced: inReduced})
		}
		i = j
	}
}

// TestReducedMotionCoversEveryAnimation 守住「减弱动态效果」下每个动画都被
// 降级块覆盖（不限于欢迎层：7 个降级块管着卡片、徽标呼吸、按钮按压等）。
//
// 为什么需要（10-22 实录，用户实测报障）：降级块原本写
// `.sp-welcomeRune path{animation:none}`（特异性 0,1,1），而正常块是
// `.sp-welcomeRune .sp-wl1{animation:spCarve}`（0,2,0）——降级规则输了，
// 开了「减弱动态效果」刻线照跑。意图写在注释里没用，得机器盯。
//
// 判据：正常块里每个声明了**真动画**（animation 值不是 none）的选择器，都
// 必须在降级块里以**同一选择器**出现。不推算通用特异性——那要
// 完整 CSS 级联模型且容易误报；只锁欢迎层这一族，改错必然被抓住。
func TestReducedMotionCoversEveryAnimation(t *testing.T) {
	const name = "lib/client.js"
	var src string
	for _, f := range PanelFiles() {
		if f.Name == name {
			src = f.Content
			break
		}
	}
	if src == "" {
		t.Fatalf("面板包里找不到 %s（embed 布局变了？）", name)
	}

	const marker = "st.textContent = `"
	start := strings.Index(src, marker)
	if start < 0 {
		t.Fatal("找不到样式模板字符串（st.textContent = `…`）")
	}
	start += len(marker)
	end := strings.Index(src[start:], "`;\n")
	if end < 0 {
		t.Fatal("样式模板字符串没有闭合")
	}

	css := cssComment.ReplaceAllString(src[start:start+end], "")
	var rules []cssRule
	collectRules(css, false, &rules)

	reducedSel := map[string]bool{}
	for _, r := range rules {
		if !r.reduced {
			continue
		}
		for one := range strings.SplitSeq(r.selector, ",") {
			reducedSel[normalizeSelector(one)] = true
		}
	}

	var missing []string
	seen := map[string]bool{}
	for _, r := range rules {
		if r.reduced || !hasActiveAnimation(r.body) {
			continue
		}
		for one := range strings.SplitSeq(r.selector, ",") {
			one = normalizeSelector(one)
			if seen[one] {
				continue
			}
			if !reducedSel[one] {
				seen[one] = true
				missing = append(missing, one)
			}
		}
	}

	if len(missing) > 0 {
		t.Fatalf("以下选择器在正常态有 animation，但「减弱动态效果」块里没有同名规则：\n  %s\n"+
			"降级块必须用**与正常块相同的选择器**——写更宽的选择器（例如把\n"+
			".sp-welcomeRune .sp-wl1 降成 .sp-welcomeRune path）特异性不够，\n"+
			"压不住正常规则，动画照跑（10-22 用户实测：开了减弱动态效果仍有刻线）。",
			strings.Join(missing, "\n  "))
	}
}

// normalizeSelector 抹平空白，让 `.a  .b` 与 `.a .b` 等价。
func normalizeSelector(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
