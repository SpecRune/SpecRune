package cli

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"specrune/internal/specrune"
)

// upgrade_installchannel_test.go 锁死「npm 安装不得自更新」（req:backend/npm-distribution#launcher-contract）。
//
// 关键判据不是错误文案本身，而是**零网络请求**：守卫若放在 fetchLatestRelease
// 之后，npm 用户已经连上了 GitHub、读到了「可升级」，随后才被替换环节坑掉；
// `--check` 也一样——它会让用户以为升级可用，而真正执行时必然失败。

// zeroRequestServer 返回一个记录请求次数的 server；测试断言它为 0。
func zeroRequestServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","assets":[]}`))
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

func TestUpgradeRejectsNpmLauncherBeforeNetwork(t *testing.T) {
	server, hits := zeroRequestServer(t)
	// exePath 故意放一个普通路径：把「env 优先」与「路径兜底」分开验证。
	exe := filepath.Join(t.TempDir(), "specrune-bin")
	t.Setenv(specrune.LauncherEnv, "npm")

	app := newUpgradeTestApp("v0.1.4")
	deps := upgradeDeps{apiURL: server.URL, client: server.Client(), exePath: exe}
	for _, checkOnly := range []bool{false, true} {
		err := app.runUpgrade(checkOnly, deps)
		if err == nil || !strings.Contains(err.Error(), "npm i -g specrune@latest") {
			t.Fatalf("checkOnly=%v: npm 安装必须拒绝并提示 npm 升级命令, got %v", checkOnly, err)
		}
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("npm 安装被拒前发起了 %d 次 HTTP 请求，want 0", got)
	}
}

func TestUpgradeRejectsNodeModulesPathBeforeNetwork(t *testing.T) {
	server, hits := zeroRequestServer(t)
	// 路径兜底：绕过 npm 启动器直接执行平台包里的二进制时没有 env。
	exe := filepath.Join(t.TempDir(), "node_modules", "specrune-windows-x64", "bin", "specrune.exe")
	t.Setenv(specrune.LauncherEnv, "")

	app := newUpgradeTestApp("v0.1.4")
	deps := upgradeDeps{apiURL: server.URL, client: server.Client(), exePath: exe}
	if err := app.runUpgrade(false, deps); err == nil || !strings.Contains(err.Error(), "npm i -g specrune@latest") {
		t.Fatalf("node_modules 路径必须拒绝并提示 npm 升级命令, got %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("node_modules 路径被拒前发起了 %d 次 HTTP 请求，want 0", got)
	}
}

func TestUpgradeInstallChannelUsesInjectedExePath(t *testing.T) {
	t.Setenv(specrune.LauncherEnv, "")
	deps := upgradeDeps{exePath: filepath.Join("x", "node_modules", "specrune", "bin", "specrune")}
	if got := deps.installChannel(); got != specrune.InstallChannelNPM {
		t.Fatalf("deps.installChannel() = %q, want %q", got, specrune.InstallChannelNPM)
	}
	deps.exePath = filepath.Join("x", "bin", "specrune")
	if got := deps.installChannel(); got != specrune.InstallChannelStandalone {
		t.Fatalf("普通路径 deps.installChannel() = %q, want %q", got, specrune.InstallChannelStandalone)
	}
}
