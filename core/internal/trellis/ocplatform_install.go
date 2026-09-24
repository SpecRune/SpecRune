package trellis

import (
	"fmt"
	"path/filepath"

	"specrune/internal/trellis/assets"
	"specrune/internal/trellis/ocplatform"
)

// PlatformInstallResult 记录平台资产的落盘情况。
//
// 与 PiInstallResult 是同一个东西：InstallPiPlatform 先写出了这个类型，名字
// 就定下来了；OpenCode 平台复用同一结构，别名只为了让 ocplatform_install.go
// 不必顶着「Pi」的名字读代码。
type PlatformInstallResult = PiInstallResult

// InstallOpencodePlatform 把 OpenCode v2 平台的适配资产落到仓库里。
//
// 落四样东西：
//   - `.opencode/plugins/specrune.ts`       插件本体
//   - `.opencode/agents/trellis-*.md`       子代理定义
//   - `.opencode/skills/specrune-*/**`      共享技能（正文在 assets 包）
//   - `.opencode/commands/specrune/*.md`    命令（正文在 assets 包）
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
			// 跳过的也要认领：那份文件是我们上一次写出去的模板。
			recorder.Record(rel)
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
	for _, s := range assets.Skills() {
		if err := writeGenerated(ocplatform.SkillDir+"/"+s.Name+"/"+s.Rel, s.Content); err != nil {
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
