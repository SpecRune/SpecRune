package platform

// 自启动入口校验的共享测试。平台特定的落盘内容另有带 build tag 的测试
// （unit 文件在 autostart_linux_test.go，plist 在 autostart_darwin_test.go）；
// Windows 的注册表实现不在此测：单测不该写真机的 HKCU Run 键。

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutostartCommandQuotesExe(t *testing.T) {
	got := AutostartCommand(`C:\Program Files\SpecRune\specrune.exe`)
	if got != `"C:\Program Files\SpecRune\specrune.exe" daemon run` {
		t.Fatalf("AutostartCommand = %q", got)
	}
}

func TestInstallAutostartRejectsBadPaths(t *testing.T) {
	cases := []struct {
		name string
		exe  string
	}{
		{"空路径", "  "},
		{"相对路径", "specrune.exe"},
		{"文件不存在", filepath.Join(t.TempDir(), "missing.exe")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := InstallAutostart(tc.exe); err == nil {
				t.Fatalf("exe = %q，应当报错", tc.exe)
			}
		})
	}
}

func TestAutostartEntryName(t *testing.T) {
	// 条目名是三平台共用的对外标识（注册表值名 / unit 名 / Label 主体），
	// 变了会让旧登记变成孤儿条目，卸载扫不到。
	if AutostartEntryName != "specrune" {
		t.Fatalf("AutostartEntryName = %q", AutostartEntryName)
	}
	if !errors.Is(ErrAutostartNotInstalled, ErrAutostartNotInstalled) || ErrAutostartNotInstalled.Error() == "" {
		t.Fatal("ErrAutostartNotInstalled 必须是非空哨兵错误")
	}
	if strings.TrimSpace(AutostartEntryName) == "" {
		t.Fatal("unreachable")
	}
}
