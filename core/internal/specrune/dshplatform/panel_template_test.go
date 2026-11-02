package dshplatform

import (
	"regexp"
	"strings"
	"testing"
)

// cssRuleInNormalState 匹配「从当前位置开始就是面板 CSS 类名」。
// 必须用 ^ 锚定：不带锚定会在任意 `.` 处命中后面窗口里的规则（实测把
// `st.setAttribute` 的点当成起点，误报正常代码）。
// 不要求后跟 `{`：实测的 bug 形态是注释里写了 `.sp-badge`（只有类名，
// 没有花括号），要求 `{` 就漏掉了。JS 里 `.sp-xxx` 只可能是 CSS 漏到
// 字符串外——合法的类名引用都在引号里，不以 `.` 开头。
var cssRuleInNormalState = regexp.MustCompile(`^\.sp-[a-z][a-zA-Z0-9_-]*`)

// TestPanelClientCSSStaysInTemplateLiterals 守住「样式模板字符串不被提前截断」。
//
// 为什么需要（10-21 实录，一次让整个桌面端起不来）：面板样式是模板字符串，
// 其中的 /* */ 是字符串内容不是注释。注释里写反引号会就地终止模板字符串，
// 后面几百行 CSS 被当成 JS 求值——sp-badge 里的 badge 成为裸标识符，插件
// import 抛 badge is not defined，DSH 判 entry 未激活 → boot 致命 → 应用退出。
//
// 为什么静态语法检查挡不住：反引号成对出现时语法完全合法（模板字符串被切成
// 两段，中间那段恰好是合法的成员访问表达式），node --check 与 go vet 都无感。
//
// 判据：按 JS 词法扫一遍，模板字符串**内部不识别注释**（这是 JS 的语义）。
// 若在「非模板字符串」状态下仍能看到 CSS 规则头，说明样式内容漏到了字符串
// 外面——这正是截断的指纹。
func TestPanelClientCSSStaysInTemplateLiterals(t *testing.T) {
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

	const (
		normal = iota
		template
		lineComment
		blockComment
		singleQuote
		doubleQuote
	)
	state := normal
	line := 1
	var leaked []int

	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '\n' {
			line++
			if state == lineComment {
				state = normal
			}
			continue
		}
		switch state {
		case lineComment:
			continue
		case blockComment:
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				state = normal
				i++
			}
			continue
		case template:
			// 模板字符串内：反引号一律结束字符串，反斜杠转义下一个字符。
			// 这里刻意**不**识别 /* 注释——JS 也不识别，正是 bug 的成因。
			switch c {
			case '\\':
				i++
			case '`':
				state = normal
			}
			continue
		case singleQuote:
			switch c {
			case '\\':
				i++
			case '\'':
				state = normal
			}
			continue
		case doubleQuote:
			switch c {
			case '\\':
				i++
			case '"':
				state = normal
			}
			continue
		}

		// normal
		if c == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				state = lineComment
				i++
				continue
			}
			if src[i+1] == '*' {
				state = blockComment
				i++
				continue
			}
		}
		if c == '`' {
			state = template
			continue
		}
		// 普通字符串：类名引用都在引号里（querySelector(".sp-page")），
		// 不隔离就会把它们当成漏到字符串外的 CSS。
		if c == '\'' {
			state = singleQuote
			continue
		}
		if c == '"' {
			state = doubleQuote
			continue
		}
		if c == '.' && cssRuleInNormalState.MatchString(src[i:min(i+80, len(src))]) {
			leaked = append(leaked, line)
		}
	}

	if len(leaked) > 0 {
		lines := make([]string, 0, min(len(leaked), 5))
		for _, ln := range leaked[:min(len(leaked), 5)] {
			lines = append(lines, itoa(ln))
		}
		t.Fatalf("样式内容漏到模板字符串外（第 %s 行，共 %d 处）——模板字符串被提前截断。\n"+
			"常见原因：样式字符串内的注释写了反引号，反引号终止了字符串，\n"+
			"后面的 CSS 被当成 JS 求值（症状是插件 import 报某个裸标识符未定义，\n"+
			"整个面板 entry 不激活、桌面端 boot 直接退出）。改注释，别包反引号。",
			strings.Join(lines, "、"), len(leaked))
	}
}

// itoa 避免为一行转换引入 strconv（本包测试只用这一处）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// TestPanelTooltipContract 守住「悬停提示一律官方 Tooltip + portal」契约
// （panel-ui-contract §7，10-22 断环产物，两轮修复才到位）：
//
// 第一轮只把原生 title 换成官方 Tooltip——气泡是 position:fixed，面板卡片
// 全是 backdrop-filter 磨砂，这种祖先会把 fixed 后代的包含块改成自己，气泡
// 跑偏或被裁剪（症状：部分提示不显示、部分弹在无关位置），又部署复测一轮
// 才发现要 portal。第二轮的教训做成机器闸门：漏 portal、DOM 元素回退原生
// title，都在 go test 阶段拦下，不再依赖部署后人眼复测。
//
// 词法局限（接受）：props 对象里模板字面量含 `}` 时块会被截短，只能漏报
// 不能误报；Modal/Menu 的 title 是组件 prop（标题栏文案），不在拦截范围。
// anchorCall 匹配可能承载悬停提示的锚点调用头（面板 DOM 标签 + 官方
// Button/Pill）。RE2 没有 lookahead，拦截在测试体里做块扫描。
var (
	tooltipCall  = regexp.MustCompile(`(?s)h\(Tooltip, \{.*?\}`)
	anchorCall   = regexp.MustCompile(`(?s)h\((?:"(?:span|button|h1|div)"|Button|Pill), \{.*?\}`)
	templateSpan = regexp.MustCompile("`[^`]*`")
)

func TestPanelTooltipContract(t *testing.T) {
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

	// 先把模板字面量压成占位：`${…}` 里的 } 会把 props 块截短，压掉后
	// 「到第一个 } 为止」才是真正的 props 边界。STYLE 大模板在别处，这里
	// 的反引号只可能是文案插值，成对剥除是安全的。
	src = templateSpan.ReplaceAllString(src, "`…`")

	// 每个 Tooltip 都必须带 portal: true。逐个取 props 块（到第一个 } 为止），
	// 块内找不到 portal: true 即违例。
	for _, m := range tooltipCall.FindAllString(src, -1) {
		props := m[len("h(Tooltip, {"):]
		if idx := strings.Index(props, "}"); idx >= 0 {
			props = props[:idx]
		}
		if !strings.Contains(props, "portal: true") {
			t.Fatalf("Tooltip 缺 portal: true（props 块：%q）——磨砂卡片内 fixed 气泡会跑偏/被裁，见 panel-ui-contract §7", props)
		}
	}

	for _, m := range anchorCall.FindAllString(src, -1) {
		props := m
		if idx := strings.Index(props, "}"); idx >= 0 {
			props = props[:idx]
		}
		if strings.Contains(props, "title:") {
			t.Fatalf("面板 DOM/官方组件上出现原生 title（%q…）——DSH webview 基本不显示，须改官方 Tooltip，见 panel-ui-contract §7", m)
		}
	}
}
