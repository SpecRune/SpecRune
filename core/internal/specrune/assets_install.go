package specrune

import (
	"fmt"
	"os"
	"path/filepath"

	"specrune/internal/specrune/assets"
)

// InstallResult 记录核心资产的落盘情况。
type InstallResult struct {
	Created []string `json:"created,omitempty"`
	Updated []string `json:"updated,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// InstallSharedSkills 把平台无关的技能资产落到共享根 `.agents/skills/`。
//
// 技能正文两个平台读的是同一份：Pi 直接读共享根，OpenCode v2 的发现路径也
// 包含 `.agents/skills`（Project compatibility，优先级低于 `.opencode/skills`）。
// 所以只落一份，不再按平台各拷一份副本——副本一旦随版本漂移，症状是「一个
// 平台行为悄悄变了、另一个没有」，而且 OpenCode 会优先加载 `.opencode` 下的
// 旧副本，让共享根里的更新静默失效。
//
// 调用方是 init 脚手架：选了任一真实平台时调用一次；`none`（显式跳过平台
// 适配）不调用——没有宿主会加载它们。
//
// 幂等：文件已存在且非 force 时跳过；只有磁盘内容与本次模板逐字节一致才认领
// 所有权（内容不同说明用户改过它，重记哈希会把改动刷成基线，后续 update 会判成
// auto-update 静默覆盖）。已有的旧基线条目由 InitializeHashes 的 Merge 保留。
func InstallSharedSkills(repoRoot string, force bool, recorder *WriteRecorder) (*InstallResult, error) {
	res := &InstallResult{}

	for _, s := range assets.Skills() {
		rel := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force {
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(s.Content) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
			continue
		}
		if err := WriteFileAtomic(abs, []byte(s.Content), 0o644); err != nil {
			return nil, fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		if existed {
			res.Updated = append(res.Updated, rel)
		} else {
			res.Created = append(res.Created, rel)
		}
	}
	return res, nil
}
