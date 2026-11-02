package specrune

import (
	"fmt"
	"os"
	"path/filepath"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/ocplatform"
)

// PlatformInstallResult 记录平台资产的落盘情况。
//
// 与 PiInstallResult 是同一个东西：InstallPiPlatform 先写出了这个类型，名字
// 就定下来了；OpenCode 平台复用同一结构，别名只为了让 ocplatform_install.go
// 不必顶着「Pi」的名字读代码。
type PlatformInstallResult = PiInstallResult

// InstallOpencodePlatform 把 OpenCode v2 平台的适配资产落到仓库里。
//
// 落三样东西：
//   - `.opencode/plugins/specrune.ts`       插件本体
//   - `.opencode/agents/specrune-*.md`      子代理定义
//   - `.opencode/commands/specrune/*.md`    命令（正文在 assets 包）
//
// 技能不在这个函数里：OpenCode v2 的发现路径包含共享根 `.agents/skills`
// （Project compatibility），所以技能只由 InstallSharedSkills 落一份；往
// `.opencode/skills` 再写一份副本没有收益，反而因为那边优先级更高，副本一旧
// 就会压过共享根里的新内容。
//
// 全部是纯自有文件：OpenCode v2 启动时自动加载该目录，没有任何需要合并的
// 用户配置——这与 Pi 的「生成物 + 混合所有权 settings.json」两段式不同，
// 安装因此是原子的：要么全落，要么什么都不动。
func InstallOpencodePlatform(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	res := &PlatformInstallResult{}

	writeGenerated := func(rel, content string) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			// 跳过分支只在磁盘内容与本次模板逐字节一致时认领：内容不同说明
			// 用户改过它，重记哈希会把那份改动刷成基线，后续 update 判成
			// auto-update 静默覆盖。已有的旧基线条目由 InitializeHashes 的
			// Merge 保留，不因这里不认领而丢失。
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(content) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if err := WriteFileAtomic(abs, []byte(content), 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		if existed {
			res.Updated = append(res.Updated, rel)
		} else {
			res.Created = append(res.Created, rel)
		}
		return nil
	}

	if err := writeGenerated(ocplatform.PluginRelPath, ocplatform.PluginSource()); err != nil {
		return nil, err
	}
	for _, a := range ocplatform.Agents() {
		if err := writeGenerated(ocplatform.AgentDir+"/"+a.Name, a.Content); err != nil {
			return nil, err
		}
	}
	// 文件名不加前缀：子目录名 `specrune/` 已经是命令组前缀，
	// `/specrune/start` 与 Pi 侧 `/specrune-start` 指向同一份正文。
	for _, c := range assets.Commands() {
		if err := writeGenerated(ocplatform.CommandDir+"/"+c.Name+".md", c.Content); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// ---- 平台注册（platform.go registry） ----

// ocPlatform 把 OpenCode v2 的接线收进平台 registry。
type ocPlatform struct{}

func (ocPlatform) ID() string          { return "opencode" }
func (ocPlatform) Desc() string        { return "OpenCode 插件（.opencode/plugins/specrune.ts）" }
func (ocPlatform) DefaultOn() bool     { return true }
func (ocPlatform) DisplayName() string { return "OpenCode v2" }
func (ocPlatform) ConfigDir() string   { return ocplatform.PlatformDir }

// InstalledByMarker 只认插件本体 `.opencode/plugins/specrune.ts`：这个文件名由本工具
// 固定，OpenCode 自己不生成（req:backend/storage-guidelines#platform-detection）。
// `.opencode/` 目录与 agents / commands 都不算证据——用户自己的代理与命令就住在那儿。
func (ocPlatform) InstalledByMarker(cwd string) bool {
	return fileExists(filepath.Join(cwd, filepath.FromSlash(ocplatform.PluginRelPath)))
}

func (ocPlatform) Install(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	return InstallOpencodePlatform(repoRoot, force, recorder)
}

func (ocPlatform) Templates() map[string]string {
	out := map[string]string{}
	// 命令模板共享一源、按平台各落一份（这里是 OpenCode 的落位，
	// 子目录名即命令组）。
	for _, c := range assets.Commands() {
		out[ocplatform.CommandDir+"/"+c.Name+".md"] = c.Content
	}
	// OpenCode 的插件与代理是纯自有文件，落盘即全部内容，模板就是源码本身。
	out[ocplatform.PluginRelPath] = ocplatform.PluginSource()
	for _, a := range ocplatform.Agents() {
		out[ocplatform.AgentDir+"/"+a.Name] = a.Content
	}
	return out
}

// StructuredFileSpec 为 nil：OpenCode 没有混合所有权文件——插件与代理是
// 纯自有文件整文件删除，settings 类条目不存在。
func (ocPlatform) StructuredFileSpec() *StructuredFileSpec { return nil }

func init() { RegisterPlatform(ocPlatform{}) }
