package specrune

import (
	"os"
	"path/filepath"
	"testing"
)

// installchannel_test.go 锁死安装渠道判定（req:npm/npm-distribution#launcher-contract）：
// 显式 env 优先、node_modules 路径兜底、_npx 临时目录单独识别。
// 这三个谓词分别守着 upgrade 分流到 npm、init 的 npx 提示与 doctor 报告，判错任一个
// 都会让 npm 用户拿到错误的升级路径或一份会消失的钩子。

func TestInstallChannelForMatchesNodeModules(t *testing.T) {
	cases := []struct {
		name    string
		exePath string
		want    string
	}{
		{"POSIX 全局 npm", "/usr/local/lib/node_modules/specrune-windows-x64/bin/specrune", InstallChannelNPM},
		{"Windows 全局 npm", `C:\Users\alice\AppData\Roaming\npm\node_modules\specrune-windows-x64\bin\specrune.exe`, InstallChannelNPM},
		{"Windows 大小写不敏感", `C:\Users\alice\AppData\Roaming\npm\Node_Modules\specrune\bin\specrune.exe`, InstallChannelNPM},
		{"POSIX npx 临时目录", "/home/alice/.npm/_npx/abc123/node_modules/specrune-darwin-arm64/bin/specrune", InstallChannelNPM},
		{"pnpm store 路径", "/home/alice/.local/share/pnpm/global/5/node_modules/specrune/bin/specrune", InstallChannelNPM},
		{"相对 node_modules 路径", "node_modules/specrune/bin/specrune", InstallChannelNPM},
		{"独立安装", "/usr/local/bin/specrune", InstallChannelStandalone},
		{"Windows 独立安装", `C:\Tools\specrune\specrune.exe`, InstallChannelStandalone},
		{"同前缀目录不算", `C:\Tools\my_node_modules_backup\specrune.exe`, InstallChannelStandalone},
		{"空路径", "", InstallChannelStandalone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := InstallChannelFor(tc.exePath); got != tc.want {
				t.Errorf("InstallChannelFor(%q) = %q, want %q", tc.exePath, got, tc.want)
			}
		})
	}
}

func TestIsNpxTempPath(t *testing.T) {
	cases := []struct {
		name    string
		exePath string
		want    bool
	}{
		{"Windows npx", `C:\Users\alice\AppData\Local\npm-cache\_npx\abc123\node_modules\specrune-windows-x64\bin\specrune.exe`, true},
		{"POSIX npx", "/home/alice/.npm/_npx/abc123/node_modules/specrune-darwin-arm64/bin/specrune", true},
		{"npx 根目录末尾", "/home/alice/.npm/_npx/", true},
		{"npm 全局安装不是 npx", "/usr/local/lib/node_modules/specrune/bin/specrune", false},
		{"独立安装", "/usr/local/bin/specrune", false},
		{"同前缀目录不算", "/home/alice/.npm/_npx_backup/specrune", false},
		{"空路径", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsNpxTempPath(tc.exePath); got != tc.want {
				t.Errorf("IsNpxTempPath(%q) = %v, want %v", tc.exePath, got, tc.want)
			}
		})
	}
}

func TestInstallChannelPrefersLauncherEnv(t *testing.T) {
	for _, value := range []string{"npm", "NPM", " npm "} {
		t.Setenv(LauncherEnv, value)
		if got := InstallChannel(); got != InstallChannelNPM {
			t.Errorf("%s=%q 时 InstallChannel() = %q, want %q", LauncherEnv, value, got, InstallChannelNPM)
		}
	}
}

func TestInstallChannelFallsBackToExecutablePath(t *testing.T) {
	t.Setenv(LauncherEnv, "")
	// 测试二进制不在 node_modules 下：兜底路径判定应给出 standalone。
	if got := InstallChannel(); got != InstallChannelStandalone {
		t.Errorf("无 launcher 信号时 InstallChannel() = %q, want %q（可执行文件: %s）",
			got, InstallChannelStandalone, ExecutablePath())
	}
}

func TestExecutablePathIsUsable(t *testing.T) {
	p := ExecutablePath()
	if p == "" {
		t.Fatal("ExecutablePath 返回空串——os.Executable 在测试进程上失败")
	}
	if !filepath.IsAbs(p) {
		t.Errorf("ExecutablePath = %q，应为绝对路径", p)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("ExecutablePath 指向的文件不可访问: %v", err)
	}
}
