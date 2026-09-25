//go:build darwin

package platform

import (
	"strings"
	"testing"
)

// BuildAutostartPlist 的 XML 少一个闭合标签要到下次登录才暴露，
// 写盘之前先在这里拦住。
func TestBuildAutostartPlist(t *testing.T) {
	got := BuildAutostartPlist("/usr/local/bin/specrune")
	for _, want := range []string{
		"<plist version=\"1.0\">",
		"<string>" + AutostartLabel + "</string>",
		"<string>/usr/local/bin/specrune</string>",
		"<string>daemon</string>",
		"<string>run</string>",
		"<key>RunAtLoad</key>",
		"<true/>",
		"</plist>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("plist 缺 %q:\n%s", want, got)
		}
	}
	// launchd 的 ProgramArguments 数组元素不能带引号：引号会成为
	// 路径的一部分，launchd 直接找不到可执行文件。
	if strings.Contains(got, "<string>\"/") {
		t.Fatalf("数组元素里的路径不应带引号:\n%s", got)
	}
}
