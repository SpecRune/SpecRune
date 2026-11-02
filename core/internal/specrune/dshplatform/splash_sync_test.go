package dshplatform

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// splashSyncKeyframes 首启动画的关键帧名——splash.html 与面板 client.js
// 双处同源，改一处漏另一处就是「两端首启观感分叉」。
var splashSyncKeyframes = []string{"spCarve", "spGlow", "spWelcomeTitle", "spWelcomeIn", "spWelcomeOut"}

// splashAnimationValue 抓出 client.js 样式模板里 sp* 动画的 animation 值
// （含时长 / 缓动 / 延迟，逐字）。animation:none 是显式关闭，不算。
var splashAnimationValue = regexp.MustCompile("animation:(sp(?:Carve|Glow|WelcomeTitle|WelcomeIn|WelcomeOut)[^;}]+)")

// TestSplashAnimationStaysInSync 守护首启动画的双处同源（10-23-intro-splash-window）。
//
// 面板（client.js AppWelcome，彩蛋重播通道）与壳层 splash 窗（renderer/
// splash.html，首启）各持一份动画实现：面板是 no-build 自包含注入，抽公共
// 文件会引入构建依赖，被 design 否决——接受两份，代价是本测试盯同步。
//
// 判据比 implement.md 的「token 数量一致」更严：每个 sp* 动画值必须
// **逐字**出现在 splash.html 里。数量比对挡不住「改了时长但条数没变」这类
// 分叉；逐字比对让任何一侧的参数漂移都当场失败。
func TestSplashAnimationStaysInSync(t *testing.T) {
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

	splashPath := filepath.Join("..", "..", "..", "..",
		"dsh-specrune", "deepseek-harness", "apps", "desktop", "renderer", "splash.html")
	splash, err := os.ReadFile(splashPath)
	if err != nil {
		// splash.html 住在 dsh-specrune（独立仓，被 .gitignore 排除）。主仓 CI 检出
		// 后天然没有这个目录——本地验这条，CI 里跳过，否则每次流水线都红在这里。
		t.Skipf("dsh-specrune 未检出（%s）：%v", splashPath, err)
	}
	splashText := string(splash)

	for _, kf := range splashSyncKeyframes {
		decl := "@keyframes " + kf
		if !strings.Contains(src, decl) {
			t.Fatalf("client.js 缺少 %s", decl)
		}
		if !strings.Contains(splashText, decl) {
			t.Fatalf("splash.html 缺少 %s——动画必须与 client.js 双处同步", decl)
		}
	}

	for _, m := range splashAnimationValue.FindAllStringSubmatch(src, -1) {
		if !strings.Contains(splashText, m[1]) {
			t.Fatalf("splash.html 缺少 animation 值 %q——改动画参数必须双处同步（client.js 与 renderer/splash.html）", m[1])
		}
	}
	// 反向：splash 侧新增 client.js 没有的 sp* 动画值同样是分叉（例如 splash
	// 自己加了条会跑的动画而面板重播没有）。
	for _, m := range splashAnimationValue.FindAllStringSubmatch(splashText, -1) {
		if !strings.Contains(src, m[1]) {
			t.Fatalf("client.js 缺少 animation 值 %q——splash.html 的动画必须能在 client.js 找到同值（双处同源）", m[1])
		}
	}
}
