package specrune

import (
	"fmt"
	"os"
	"path/filepath"

	"specrune/internal/disk"
	"specrune/internal/specrune/assets"
)

// InstallResult 记录核心资产的落盘情况。
type InstallResult struct {
	Created []string `json:"created,omitempty"`
	Updated []string `json:"updated,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// InstallSharedSkills 把平台无关的技能资产落到指定根目录（repoRoot 下的
// `.agents/skills/`）。它是底层写入函数：`skills install --scope project` 与
// import 的资产装配复用它；init 已不再调用它。
//
// 技能正文共享一份：Pi / OpenCode / Codex 按各自发现路径读 `.agents/skills`。
// 不再按平台各拷一份副本——副本一旦随版本漂移，症状是「一个平台行为悄悄变了、
// 另一个没有」，而且 OpenCode 会优先加载旧副本，让共享根里的更新静默失效。
//
// 幂等：文件已存在且非 force 时跳过；只有磁盘内容与本次模板逐字节一致才认领
// 所有权（内容不同说明用户改过它，重记哈希会把改动刷成基线，后续 update 会判成
// auto-update 静默覆盖）。已有的旧基线条目由 InitializeHashes 的 Merge 保留。
func InstallSharedSkills(repoRoot string, force bool, recorder *WriteRecorder) (*InstallResult, error) {
	res := &InstallResult{}

	for _, s := range assets.Skills() {
		rel := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := disk.FileExists(abs)
		if existed && !force {
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(s.Content) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
			continue
		}
		if err := disk.WriteFileAtomic(abs, []byte(s.Content), 0o644); err != nil {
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
