package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"specrune/internal/specrune"
)

// upgrade 命令：自更新。独立二进制从 GitHub Release 下载替换（req:upgrade-contract#upgrade-behavior-contract）；
// npm 安装转到 npm 升级链（req:upgrade-contract#installer-self-update）。
//
// 失败安全是本命令的硬约束（req:upgrade-contract#upgrade-behavior-contract）：查询、下载、校验、替换任何
// 一步失败，现有二进制必须 byte 级不变。替换用 rename 链而非覆盖写——Windows 禁止
// 写/删运行中的 exe，但允许 rename。

const (
	// upgradeAPIURL 查询最新稳定版；该端点天然排除 prerelease（req:upgrade-contract#upgrade-behavior-contract）。
	upgradeAPIURL = "https://api.github.com/repos/SpecRune/SpecRune/releases/latest"
	// upgradeOldSuffix 旧二进制的改名后缀；不做回滚命令（req:upgrade-contract#upgrade-known-limits），回滚靠
	// 手工把 .old 改回原名。
	upgradeOldSuffix = ".old"
)

// ghRelease / ghAsset 只取 API 返回里本命令消费的字段。
type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name string `json:"name"`
	// URL 是 API 资产端点（assets[].url）。私有仓的 browser_download_url
	// 只认浏览器会话，Bearer 无效（2026-09-30 实测 404），故不用它。
	URL string `json:"url"`
}

// upgradeDeps 收拢 upgrade 的全部外部依赖：生产路径由 cmdUpgrade 装配
// 默认值，测试经 httptest 注入替身，全程不触网。
type upgradeDeps struct {
	apiURL  string
	client  *http.Client
	token   string // 可选 GitHub 令牌；私有仓阶段必需（匿名一律 404）
	exePath string // 运行中二进制的路径；空则由 os.Executable() 探测
	// npm 渠道（req:upgrade-contract#installer-self-update）：查版本 / 找全局目录 /
	// 装全局包走 npm，零值是真实 npm；测试注入替身。
	npm             npmDeps
	locateInstaller func(adapter string) (autoUpdateInstaller, error) // 零值按 PATH → exe 同级找 specrune-<adapter>
}

func (deps upgradeDeps) installerFor(adapter string) (autoUpdateInstaller, error) {
	if deps.locateInstaller != nil {
		return deps.locateInstaller(adapter)
	}
	return findAutoUpdateInstaller(adapter)
}

// newRequest 统一构造请求：带令牌时挂 Bearer，私有仓的 API 与资产下载
// 均靠它过鉴权（req:upgrade-contract#upgrade-behavior-contract）。
func (deps upgradeDeps) newRequest(method, url string) (*http.Request, error) {
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	if deps.token != "" {
		req.Header.Set("Authorization", "Bearer "+deps.token)
	}
	return req, nil
}

// upgradeToken 取可选的 GitHub 令牌：本仓当前为**私有**（GitHub 对匿名
// 访问私有仓一律 404，与不存在不可区分），配置令牌后 API 与资产下载均可
// 过鉴权；仓库转公开后无令牌也能匿名工作。变量名对齐 gh CLI 的约定
// （GITHUB_TOKEN 优先，GH_TOKEN 兼容）。
func upgradeToken() string {
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		return t
	}
	return os.Getenv("GH_TOKEN")
}

// cmdUpgrade 实现 `specrune upgrade`（req:upgrade-contract#upgrade-behavior-contract）。
func (a *App) cmdUpgrade(args []string) error {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	check := fs.Bool("check", false, "只查询最新版本，不下载不替换")
	if err := a.parseFlagSet(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usagef("upgrade 不接受位置参数: %s", strings.Join(fs.Args(), " "))
	}

	deps := upgradeDeps{
		apiURL: upgradeAPIURL,
		client: &http.Client{Timeout: 120 * time.Second},
		token:  upgradeToken(),
	}
	return a.runUpgrade(*check, deps)
}

// installChannel 判定本次升级目标所属的安装渠道。
//
// 显式 launcher 信号优先；测试注入的 exePath 次之；两者都没有时沿用当前进程
// 的判定（InstallChannel 已包含 env + os.Executable）。
func (deps upgradeDeps) installChannel() string {
	if ch := specrune.InstallChannel(); ch == specrune.InstallChannelNPM {
		return ch
	}
	if deps.exePath != "" {
		return specrune.InstallChannelFor(deps.exePath)
	}
	return specrune.InstallChannelStandalone
}

// runUpgrade 执行升级主流程。拆出依赖参数纯粹为了测试注入。
func (a *App) runUpgrade(checkOnly bool, deps upgradeDeps) error {
	// npm 安装的二进制归 npm 管：rename 替换会破坏下一次 npm 操作，且启动器版本
	// 与平台包会失配。npm 渠道走 npm 自己的升级链，分流必须在任何网络请求之前，
	// 不碰 GitHub（req:npm/npm-distribution#launcher-contract）。
	if deps.installChannel() == specrune.InstallChannelNPM {
		return a.runNpmUpgrade(checkOnly, deps)
	}
	rel, err := fetchLatestRelease(deps)
	if err != nil {
		return err
	}
	latest := rel.TagName
	if latest == "" {
		return fmt.Errorf("GitHub 返回的 release 缺少 tag_name")
	}

	local := a.Version
	switch {
	case !needsUpgrade(local, latest):
		a.ui().OKf("已是最新版本 %s", local)
		return nil
	case checkOnly:
		a.ui().OKf("可升级: %s -> %s", local, latest)
		return nil
	}

	asset, err := pickAsset(rel)
	if err != nil {
		return err
	}

	exePath, err := resolveExePath(deps)
	if err != nil {
		return err
	}

	// 下载与校验落定前失败：临时文件尚未产生或已在 downloadAsset 内清理，
	// 这里无需兜底删除。
	tmpPath, err := a.downloadAsset(deps, asset, exePath)
	if err != nil {
		return err
	}
	// 从这里起任何失败都要清掉临时文件再返回（best-effort，与 io.go 的
	// cleanup 同风格）；swapBinary 成功会把 tmpPath 置空（rename 后已不存在）。
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := verifyChecksum(deps, rel, asset, tmpPath); err != nil {
		return err
	}

	if err := swapBinary(exePath, tmpPath); err != nil {
		return err
	}
	tmpPath = ""

	a.ui().OKf("已升级: %s -> %s", local, latest)
	a.ui().Warn("如本仓 .specrune/ 模板需要同步，请运行 specrune update")
	return nil
}

// fetchLatestRelease 查询最新稳定 release（req:upgrade-contract#upgrade-behavior-contract）。
func fetchLatestRelease(deps upgradeDeps) (*ghRelease, error) {
	req, err := deps.newRequest("GET", deps.apiURL)
	if err != nil {
		return nil, err
	}
	// GitHub API 的版本化媒体类型：显式声明，避免将来默认值变更踩雷。
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := deps.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("查询最新版本失败（检查网络）: %w", err)
	}
	// 读路径的 Close 错误无从补救，显式丢弃以满足 errcheck。
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("查询最新版本失败: HTTP %d", resp.StatusCode)
	}
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("解析 release 信息失败: %w", err)
	}
	return &rel, nil
}

// needsUpgrade 判断本地版本是否需要升级到 latest（req:upgrade-contract#upgrade-behavior-contract 版本比较契约）。
//
// 规则：剥 `v` 前缀按 `.` 分段数字比较，段数不齐补零；相等返回 false；本地无法解析
// 为数字段（含 `dev` 形态）→ 一律 true——dev 版本号不可信，不能作为「比远端新」的依据。
func needsUpgrade(local, latest string) bool {
	local = strings.TrimPrefix(strings.TrimSpace(local), "v")
	latest = strings.TrimPrefix(strings.TrimSpace(latest), "v")
	if local == latest {
		return false
	}
	localSegs, ok := parseVersionSegs(local)
	if !ok {
		return true
	}
	latestSegs, ok := parseVersionSegs(latest)
	if !ok {
		// 远端 tag 不是数字段形态：交给用户自行判断，保守放行升级——
		// 远端是发布者的意图。
		return true
	}
	for i := range max(len(localSegs), len(latestSegs)) {
		l, r := segAt(localSegs, i), segAt(latestSegs, i)
		if l != r {
			return l < r
		}
	}
	return false
}

// parseVersionSegs 把 "1.2.3" 解析成数字段；出现非数字段即失败。
func parseVersionSegs(v string) ([]int, bool) {
	if v == "" {
		return nil, false
	}
	parts := strings.Split(v, ".")
	segs := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, r := range p {
			if r < '0' || r > '9' {
				return nil, false
			}
			n = n*10 + int(r-'0')
		}
		segs = append(segs, n)
	}
	return segs, true
}

func segAt(segs []int, i int) int {
	if i < len(segs) {
		return segs[i]
	}
	return 0
}

// pickAsset 按 req:upgrade-contract#upgrade-behavior-contract 的命名规则选本机平台资产，与 Taskfile release 严格一致。
func pickAsset(rel *ghRelease) (*ghAsset, error) {
	want := upgradeAssetName(rel.TagName, runtime.GOOS)
	for i := range rel.Assets {
		if rel.Assets[i].Name == want {
			return &rel.Assets[i], nil
		}
	}
	names := make([]string, 0, len(rel.Assets))
	for _, as := range rel.Assets {
		names = append(names, as.Name)
	}
	return nil, fmt.Errorf("release %s 缺少本平台资产 %s（现有: %s）",
		rel.TagName, want, strings.Join(names, ", "))
}

// upgradeAssetName 拼平台资产名：specrune_<tag>_<os>_<arch>[.exe]，
// 与 Taskfile release 任务的命名严格一致（req:upgrade-contract#upgrade-behavior-contract）。goos 参数化以便测试
// 覆盖三平台矩阵。
func upgradeAssetName(tag, goos string) string {
	name := "specrune_" + tag + "_" + goos + "_" + runtime.GOARCH
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// resolveExePath 取正在运行的二进制的真实路径。解析符号链接：经 symlink 安装时
// （/usr/local/bin/specrune -> ...），升级目标是实体文件而非链接本身。不做 PATH 搜索
// （req:upgrade-contract#upgrade-behavior-contract）——升级「这一份」。
func resolveExePath(deps upgradeDeps) (string, error) {
	path := deps.exePath
	if path == "" {
		var err error
		if path, err = os.Executable(); err != nil {
			return "", fmt.Errorf("定位自身可执行文件失败: %w", err)
		}
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("解析可执行文件路径失败: %w", err)
	}
	return abs, nil
}

// downloadAsset 把资产下载到目标同目录的临时文件（req:upgrade-contract#upgrade-behavior-contract），返回临时路径。
func (a *App) downloadAsset(deps upgradeDeps, asset *ghAsset, exePath string) (string, error) {
	tmpPath := filepath.Join(filepath.Dir(exePath),
		fmt.Sprintf(".state.upgrade.%d.tmp", os.Getpid()))

	if err := downloadToFile(deps, asset.URL, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	a.ui().Warn("已下载 %s", asset.Name)
	return tmpPath, nil
}

func downloadToFile(deps upgradeDeps, url, dst string) error {
	resp, err := deps.getAsset(url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // 读路径的 Close 错误无从补救，资源不泄漏即可
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	// 出错时留下半截文件由调用方清理，这里只如实报错；Close 错误被
	// Copy 错误掩盖是刻意的。
	if _, err = io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		return fmt.Errorf("写临时文件失败: %w", err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("写临时文件失败: %w", err)
	}
	return nil
}

// verifyChecksum 从 release 资产清单里找 checksums.txt（它本身就是一个
// 资产），比对刚下载的临时文件。只防传输损坏，不防投毒（req:upgrade-contract#upgrade-known-limits）。
func verifyChecksum(deps upgradeDeps, rel *ghRelease, asset *ghAsset, tmpPath string) error {
	checksums, err := fetchChecksums(deps, rel)
	if err != nil {
		return err
	}
	want, ok := checksums[asset.Name]
	if !ok {
		return fmt.Errorf("checksums.txt 缺少 %s 的校验值", asset.Name)
	}
	got, err := fileSHA256(tmpPath)
	if err != nil {
		return fmt.Errorf("计算校验值失败: %w", err)
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("校验失败: 期望 SHA256 %s，实际 %s", want, got)
	}
	return nil
}

// fetchChecksums 经 API 资产端点拉取并解析 checksums.txt。
func fetchChecksums(deps upgradeDeps, rel *ghRelease) (map[string]string, error) {
	for i := range rel.Assets {
		if rel.Assets[i].Name != checksumsAssetName {
			continue
		}
		resp, err := deps.getAsset(rel.Assets[i].URL)
		if err != nil {
			return nil, err
		}
		// checksums.txt 体量与资产数线性相关，1MiB 上限足够并防异常响应。
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close() // 读路径的 Close 错误无从补救，显式丢弃以满足 errcheck
		if err != nil {
			return nil, fmt.Errorf("读取 checksums.txt 失败: %w", err)
		}
		return parseChecksums(string(body)), nil
	}
	return nil, fmt.Errorf("release %s 缺少 checksums.txt 资产", rel.TagName)
}

// checksumsAssetName 是 release 里校验清单的固定资产名（Taskfile release 约定）。
const checksumsAssetName = "checksums.txt"

// getAsset 经 API 资产端点取资产（octet-stream）。GitHub 收到后 302 到预签名 S3：
// Go 客户端跨域重定向自动剥离 Authorization，S3 只认签名参数，无需特殊处理。
func (deps upgradeDeps) getAsset(url string) (*http.Response, error) {
	req, err := deps.newRequest("GET", url)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := deps.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载失败（检查网络）: %w", err)
	}
	// 读路径的 Close 错误无从补救，显式丢弃以满足 errcheck；调用方负责读 Body。
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

// parseChecksums 解析 sha256sum 格式：hex + 两个空格 + 文件名；二进制模式
// 是空格 + `*` + 文件名，故 `*` 在文件名侧。以「hex 段恰为 64 位十六进制」
// 鉴别有效行，乱行跳过——校验环节对缺失条目另有硬失败。
func parseChecksums(body string) map[string]string {
	out := map[string]string{}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		hexsum, name, ok := strings.Cut(line, " ")
		if !ok || !isSHA256Hex(hexsum) {
			continue
		}
		name = strings.TrimPrefix(strings.TrimSpace(name), "*")
		if name == "" {
			continue
		}
		out[name] = hexsum
	}
	return out
}

// isSHA256Hex 判定 s 是否恰为 64 位十六进制（SHA256 摘要的固定长度）。
func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' {
			continue
		}
		return false
	}
	return true
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	// 读路径的 Close 错误无从补救，显式丢弃以满足 errcheck。
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// swapBinary 执行 rename 链替换（req:upgrade-contract#upgrade-behavior-contract）：当前 exe → .old，新文件 → 原路径；
// 第二跳失败则把 .old 改回原路径尽力还原。成败均不破坏现有可用二进制。
func swapBinary(exePath, newPath string) error {
	oldPath := exePath + upgradeOldSuffix
	if err := os.Rename(exePath, oldPath); err != nil {
		return fmt.Errorf("备份旧二进制失败: %w", err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		if rerr := os.Rename(oldPath, exePath); rerr != nil {
			// 还原失败是最坏情况：把两个错误都如实端出来。
			return errors.Join(
				fmt.Errorf("放置新二进制失败: %w", err),
				fmt.Errorf("还原旧二进制也失败（%s 仍在）: %w", oldPath, rerr),
			)
		}
		return fmt.Errorf("放置新二进制失败（已还原旧版）: %w", err)
	}
	if runtime.GOOS != "windows" {
		// Windows 的执行位由扩展名决定，chmod 只翻只读位，跳过；Unix 上下载落盘的
		// 0644 必须补执行位。
		if err := os.Chmod(exePath, 0o755); err != nil {
			return fmt.Errorf("设置执行权限失败: %w", err)
		}
	}
	// .old 清理在 Windows 上常因旧进程仍持有映像而失败：静默容忍
	// （req:upgrade-contract#upgrade-behavior-contract），留待下次升级覆盖。
	_ = os.Remove(oldPath)
	return nil
}
