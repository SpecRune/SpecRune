package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// 本文件锁死 req:upgrade-contract#upgrade-behavior-contract（upgrade 命令契约）：版本比较、资产命名、
// checksums 解析，以及经 httptest 注入的端到端流程——网络交互不触真网。
// 失败安全是 req:upgrade-contract#upgrade-behavior-contract 硬约束，对应「校验失败后旧二进制 byte 级不变」的断言。

func TestNeedsUpgrade(t *testing.T) {
	cases := []struct {
		local, latest string
		want          bool
	}{
		// 相等：剥 v 前缀后比较（req:upgrade-contract#upgrade-behavior-contract）。
		{"v0.1.5", "v0.1.5", false},
		{"0.1.5", "v0.1.5", false},
		{"v0.1.5", "0.1.5", false},
		// 分段数字比较：不是字符串比较——10 > 9。
		{"v0.1.9", "v0.1.10", true},
		{"v0.2.0", "v0.1.10", false},
		{"v0.1.5", "v0.1.6", true},
		{"v1.0.0", "v0.9.9", false},
		// 段数不齐补零。
		{"v0.2", "v0.2.0", false},
		{"v0.2", "v0.2.1", true},
		{"v0", "v0.0.1", true},
		// dev 构建一律视为可升级（req:upgrade-contract#upgrade-behavior-contract：dev 版本号不可信）。
		{"0.0.0-dev", "v0.1.5", true},
		{"0.1.0-dev", "v0.1.4", true},
		{"dev", "v0.1.5", true},
		{"", "v0.1.5", true},
		// 本地无法解析为数字段：可升级。
		{"abc", "v0.1.5", true},
		// 远端 tag 非数字段形态：保守放行（req:upgrade-contract#upgrade-behavior-contract）。
		{"v0.1.5", "nightly", true},
	}
	for _, tc := range cases {
		if got := needsUpgrade(tc.local, tc.latest); got != tc.want {
			t.Errorf("needsUpgrade(%q, %q) = %v, want %v", tc.local, tc.latest, got, tc.want)
		}
	}
}

func TestUpgradeAssetName(t *testing.T) {
	// 与 Taskfile release 任务命名严格一致（req:upgrade-contract#upgrade-behavior-contract）；windows 必带 .exe，
	// 其余平台必不带——扩展名跟 GOOS 走，不跟宿主走。
	cases := []struct {
		tag, goos, arch, want string
	}{
		{"v0.1.5", "windows", "amd64", "specrune_v0.1.5_windows_amd64.exe"},
		{"v0.1.5", "windows", "arm64", "specrune_v0.1.5_windows_arm64.exe"},
		{"v0.1.5", "linux", "amd64", "specrune_v0.1.5_linux_amd64"},
		{"v0.1.5", "linux", "arm64", "specrune_v0.1.5_linux_arm64"},
		{"v0.1.5", "darwin", "amd64", "specrune_v0.1.5_darwin_amd64"},
		{"v0.1.5", "darwin", "arm64", "specrune_v0.1.5_darwin_arm64"},
	}
	for _, tc := range cases {
		// arch 由 runtime.GOARCH 决定，只跑与本机 arch 匹配的用例；
		// 矩阵的另一半由资产选取失败路径的报错信息兜底。
		if tc.arch != runtime.GOARCH {
			continue
		}
		if got := upgradeAssetName(tc.tag, tc.goos); got != tc.want {
			t.Errorf("upgradeAssetName(%q, %q) = %q, want %q", tc.tag, tc.goos, got, tc.want)
		}
	}
}

func TestParseChecksums(t *testing.T) {
	// goreleaser 的 checksums.txt 是 sha256sum 格式：hex（恰 64 位）+ 两个空格 + 文件名。
	const (
		sumA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		sumB = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
		sumC = "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
	)
	body := sumA + "  specrune_v0.1.5_linux_amd64\n" +
		sumB + "  specrune_v0.1.5_windows_amd64.exe\n" +
		"\n" +
		sumC + " *specrune_v0.1.5_darwin_arm64\n" +
		"this line is garbage\n" +
		"short  not-a-real-entry\n"
	got := parseChecksums(body)
	want := map[string]string{
		"specrune_v0.1.5_linux_amd64":       sumA,
		"specrune_v0.1.5_windows_amd64.exe": sumB,
		"specrune_v0.1.5_darwin_arm64":      sumC,
	}
	if len(got) != len(want) {
		t.Fatalf("parseChecksums 解析出 %d 条, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("checksums[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func sha256Hex(t *testing.T, b []byte) string {
	t.Helper()
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// newUpgradeTestApp 构造带静默输出流的 App（对齐 lifecycle_test 的构造风格）；
// upgrade 的断言只看副作用与返回值，样式输出落 Builder 无需解析。
func newUpgradeTestApp(version string) *App {
	return &App{Version: version, Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader("")}
}

// upgradeFixture 组装一个假的 GitHub：/releases/latest 返回 release JSON，
// /download/<资产> 返回资产内容，/download/checksums.txt 返回校验清单。
type upgradeFixture struct {
	t       *testing.T
	server  *httptest.Server
	newBody []byte
	oldBody []byte
	gotAuth string // 最近一次 /releases/latest 请求的 Authorization 头
}

func newUpgradeFixture(t *testing.T, latestTag, assetName string) *upgradeFixture {
	t.Helper()
	fx := &upgradeFixture{
		t:       t,
		newBody: []byte("NEW-BINARY-" + latestTag),
		oldBody: []byte("OLD-BINARY"),
	}
	assetSum := sha256Hex(t, fx.newBody)
	releaseJSON := fmt.Sprintf(
		`{"tag_name":%q,"assets":[`+
			`{"name":%q,"url":"%s/assets/%s"},`+
			`{"name":"checksums.txt","url":"%s/assets/checksums.txt"}]}`,
		latestTag, assetName, "{{BASE}}", assetName, "{{BASE}}")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, r *http.Request) {
		fx.gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, strings.ReplaceAll(releaseJSON, "{{BASE}}", fx.server.URL))
	})
	// 私有仓的下载入口是 API 资产端点（Accept: octet-stream），不是
	// browser_download_url（req:upgrade-contract#upgrade-behavior-contract）；fixture 照实镜像。
	mux.HandleFunc("GET /assets/"+assetName, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(fx.newBody)
	})
	mux.HandleFunc("GET /assets/checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  %s\n", assetSum, assetName)
	})
	fx.server = httptest.NewServer(mux)
	t.Cleanup(fx.server.Close)
	return fx
}

func (fx *upgradeFixture) deps(exePath string) upgradeDeps {
	return upgradeDeps{apiURL: fx.server.URL + "/releases/latest", client: fx.server.Client(), exePath: exePath}
}

// TestUpgradeSendsBearerToken 锁死私有仓鉴权契约（req:upgrade-contract#upgrade-behavior-contract/req:upgrade-contract#upgrade-known-limits）：deps 带
// 令牌时，API 请求必须挂 Bearer 头。
func TestUpgradeSendsBearerToken(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v9.9.9", upgradeAssetName("v9.9.9", runtime.GOOS))
	exe := fx.writeOldBinary(dir)

	deps := fx.deps(exe)
	deps.token = "tok-123"
	app := newUpgradeTestApp("v9.9.9") // 已是最新，只打查询这一发
	if err := app.runUpgrade(false, deps); err != nil {
		t.Fatalf("runUpgrade: %v", err)
	}
	if fx.gotAuth != "Bearer tok-123" {
		t.Errorf("Authorization = %q, want %q", fx.gotAuth, "Bearer tok-123")
	}
}

// writeOldBinary 落一个「已安装」的旧二进制，返回其路径。
func (fx *upgradeFixture) writeOldBinary(dir string) string {
	fx.t.Helper()
	path := filepath.Join(dir, "specrune-bin")
	if err := os.WriteFile(path, fx.oldBody, 0o755); err != nil {
		fx.t.Fatalf("写旧二进制: %v", err)
	}
	return path
}

func TestUpgradeSuccessReplacesBinary(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v9.9.9", upgradeAssetName("v9.9.9", runtime.GOOS))
	exe := fx.writeOldBinary(dir)

	app := newUpgradeTestApp("v0.1.4")
	if err := app.runUpgrade(false, fx.deps(exe)); err != nil {
		t.Fatalf("runUpgrade: %v", err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatalf("读升级后二进制: %v", err)
	}
	if string(got) != string(fx.newBody) {
		t.Errorf("升级后内容 = %q, want %q", got, fx.newBody)
	}
	// Unix 上执行位必须补上（req:upgrade-contract#upgrade-behavior-contract：下载落盘 0644，替换后 0755）。
	// Windows 的 chmod 只翻只读位，os.Stat 的 Perm() 恒为 0666，
	// 该断言仅对 Unix 有意义；swapBinary 内部同样按 GOOS 跳过 chmod。
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(exe); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("升级后权限 = %v, want 0755 (err=%v)", info.Mode().Perm(), err)
		}
	}
	// 临时文件不残留。
	if entries, _ := filepath.Glob(filepath.Join(dir, ".state.upgrade.*")); len(entries) != 0 {
		t.Errorf("临时文件残留: %v", entries)
	}
}

func TestUpgradeChecksumMismatchKeepsOldBinary(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v9.9.9", upgradeAssetName("v9.9.9", runtime.GOOS))
	exe := fx.writeOldBinary(dir)
	// 资产内容在 fixture 拍下 checksum 之后被替换——模拟传输损坏/投毒。
	fx.newBody = []byte("TAMPERED")

	app := newUpgradeTestApp("v0.1.4")
	err := app.runUpgrade(false, fx.deps(exe))
	if err == nil {
		t.Fatal("校验失败必须报错")
	}
	got, rerr := os.ReadFile(exe)
	if rerr != nil || string(got) != string(fx.oldBody) {
		t.Errorf("校验失败后旧二进制必须 byte 级不变: got %q err %v", got, rerr)
	}
	// 坏资产不残留。
	if entries, _ := filepath.Glob(filepath.Join(dir, ".state.upgrade.*")); len(entries) != 0 {
		t.Errorf("临时文件残留: %v", entries)
	}
}

func TestUpgradeAlreadyLatest(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v0.1.5", upgradeAssetName("v0.1.5", runtime.GOOS))
	exe := fx.writeOldBinary(dir)

	app := newUpgradeTestApp("v0.1.5")
	if err := app.runUpgrade(false, fx.deps(exe)); err != nil {
		t.Fatalf("已是最新时应成功退出: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != string(fx.oldBody) {
		t.Error("已是最新时不得触碰二进制")
	}
}

func TestUpgradeCheckOnlyDoesNotTouchBinary(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v9.9.9", upgradeAssetName("v9.9.9", runtime.GOOS))
	exe := fx.writeOldBinary(dir)

	app := newUpgradeTestApp("v0.1.4")
	if err := app.runUpgrade(true, fx.deps(exe)); err != nil {
		t.Fatalf("--check: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != string(fx.oldBody) {
		t.Error("--check 不得触碰二进制")
	}
}

func TestUpgradeAPIDown(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v9.9.9", upgradeAssetName("v9.9.9", runtime.GOOS))
	exe := fx.writeOldBinary(dir)
	fx.server.Close() // 模拟网络不可达

	app := newUpgradeTestApp("v0.1.4")
	if err := app.runUpgrade(false, fx.deps(exe)); err == nil {
		t.Fatal("API 不可达必须报错")
	}
	if got, _ := os.ReadFile(exe); string(got) != string(fx.oldBody) {
		t.Error("API 失败不得触碰二进制")
	}
}

func TestUpgradeMissingPlatformAsset(t *testing.T) {
	dir := t.TempDir()
	// 故意给一个非本平台的资产名，pickAsset 必须硬失败而不是乱下。
	fx := newUpgradeFixture(t, "v9.9.9", "specrune_v9.9.9_planet9_mars")
	exe := fx.writeOldBinary(dir)

	app := newUpgradeTestApp("v0.1.4")
	err := app.runUpgrade(false, fx.deps(exe))
	if err == nil || !strings.Contains(err.Error(), "缺少本平台资产") {
		t.Fatalf("缺资产必须点名报错, got %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != string(fx.oldBody) {
		t.Error("缺资产不得触碰二进制")
	}
}

func TestUpgradeDevVersionUpgrades(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v0.1.5", upgradeAssetName("v0.1.5", runtime.GOOS))
	exe := fx.writeOldBinary(dir)

	// dev 构建即便版本号「更大」（0.1.0-dev vs 0.1.5 的段比较不可信），
	// 也必须走升级（req:upgrade-contract#upgrade-behavior-contract）。
	app := newUpgradeTestApp("0.1.0-dev")
	if err := app.runUpgrade(false, fx.deps(exe)); err != nil {
		t.Fatalf("dev 版本应可升级: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != string(fx.newBody) {
		t.Error("dev 版本升级后二进制未替换")
	}
}

func TestUpgradeLocalNewerThanLatest(t *testing.T) {
	dir := t.TempDir()
	fx := newUpgradeFixture(t, "v0.1.5", upgradeAssetName("v0.1.5", runtime.GOOS))
	exe := fx.writeOldBinary(dir)

	// 本地比远端新（如本地构建的新 tag）：不动。
	app := newUpgradeTestApp("v0.2.0")
	if err := app.runUpgrade(false, fx.deps(exe)); err != nil {
		t.Fatalf("本地较新时应成功退出: %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != string(fx.oldBody) {
		t.Error("本地较新时不得触碰二进制")
	}
}
