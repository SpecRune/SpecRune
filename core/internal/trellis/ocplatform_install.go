package trellis

import (
	"fmt"
	"path/filepath"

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
// 只落一样东西：`.opencode/plugins/specrune.ts` 插件本体。OpenCode v2 启动时
// 自动加载该目录，没有任何需要合并的用户配置——这与 Pi 的「生成物 + 混合
// 所有权 settings.json」两段式不同，安装因此是原子的：要么写出插件，要么
// 什么都不动。
func InstallOpencodePlatform(repoRoot string, force bool, recorder *WriteRecorder) (*PlatformInstallResult, error) {
	res := &PlatformInstallResult{}

	rel := ocplatform.PluginRelPath
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	existed := fileExists(abs)
	if existed && !force {
		// 跳过的也要认领：那份文件是我们上一次写出去的模板。
		recorder.Record(rel)
		res.Skipped = append(res.Skipped, rel)
		return res, nil
	}
	if err := WriteFileAtomic(abs, []byte(ocplatform.PluginSource()), 0o644); err != nil {
		return nil, fmt.Errorf("写入 %s 失败: %w", rel, err)
	}
	recorder.Record(rel)
	if existed {
		res.Updated = append(res.Updated, rel)
	} else {
		res.Created = append(res.Created, rel)
	}
	return res, nil
}
