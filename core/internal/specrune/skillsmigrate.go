package specrune

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// skillsmigrate.go 实现 `specrune skills migrate`：把受管技能从一个 scope
// 整体搬到另一个 scope。
//
// 迁移是**整机切换**：源清单里的 adapter（宿主适配器）记录、共享文件与额外
// 落点一起搬；不存在只搬某一个 adapter 的语义。顺序必须是「先写目标、后删
// 源」——任何一步失败时源仍在，重跑收敛，不需要备份事务。
//
// 用户改过的文件默认保留并告警；`--force` 才删除。目标 scope 已存在的文件
// 走 install 的认领规则：内容不同不覆盖，用户可再跑 install --force 收敛。

// ManagedSkillsScopes 报告项目与全局两处是否各有受管技能。
//
// init / update 只据此提示迁移，不自动搬：两处同时存在是宿主重复加载的
// 风险，但搬哪一边是用户的选择。
func ManagedSkillsScopes(projectRoot string) (projectManaged, globalManaged bool) {
	if manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot)); err == nil &&
		ok && manifest.Scope == SkillsScopeProject && len(manifest.Files) > 0 {
		projectManaged = true
	}
	for _, adapter := range SkillsAdapters {
		if root, err := skillsGlobalRootForAdapter(adapter); err == nil {
			if manifest, ok, err := LoadSkillsManifest(filepath.Join(root, GlobalSkillsManifestName)); err == nil &&
				ok && manifest.Scope == SkillsScopeGlobal && len(manifest.Files) > 0 {
				globalManaged = true
				break
			}
		}
	}
	return projectManaged, globalManaged
}

// MigrateSkills 把源 scope 的受管技能搬到 opts.Scope 指定的目标 scope。
//
// opts.Scope 是**目标** scope（默认 global，与 install 一致）；源 scope 是
// 另一侧。没有源清单时返回「没有可迁移的受管技能」，不做任何写入。
// removeSourceSkillsForMigration 删除源清单里哈希匹配的文件与额外落点。
//
// 返回的 moved / kept 是源侧绝对路径：moved 表示已（或在 dry-run 下将）删除，
// kept 表示因用户改动或不是普通文件而保留。保留的条目继续留在源清单里，
// 以便后续 `remove --force` 收敛。
func removeSourceSkillsForMigration(scope, projectRoot, manifestPath string, manifest *SkillsManifest, force, dryRun bool) (moved, kept, warnings []string, err error) {
	sourceSharedRoot := projectRoot
	manifestPrefix := SharedSkillDir
	if scope == SkillsScopeGlobal {
		sourceSharedRoot, err = skillsGlobalRoot()
		if err != nil {
			return nil, nil, nil, err
		}
		manifestPrefix = ""
	}
	skillRoot := filepath.Join(sourceSharedRoot, filepath.FromSlash(SharedSkillDir))
	if scope == SkillsScopeGlobal {
		skillRoot = sourceSharedRoot
	}

	// 额外落点必须先删：它们可能是指向共享根的链接，也可能是共享根的副本；
	// 共享文件先没了，RemoveSkillExtra 会把每个副本误判成「多」而全部保留。
	names := manifestSkillNames(manifest, manifestPrefix)
	var keptExtras []SkillsExtra
	for _, extra := range manifest.Extras {
		if !filepath.IsAbs(extra.Root) {
			warnings = append(warnings, fmt.Sprintf("额外落点 %s 不是绝对路径，保留（清单可能已损坏）", extra.Root))
			keptExtras = append(keptExtras, extra)
			continue
		}
		if scope == SkillsScopeProject && !withinPath(extra.Root, projectRoot) {
			warnings = append(warnings, fmt.Sprintf("额外落点 %s 不在项目 %s 内，保留（清单可能已损坏）", extra.Root, projectRoot))
			keptExtras = append(keptExtras, extra)
			continue
		}
		extraKept := false
		extraRemoved := false
		for _, name := range names {
			removed, k, extraWarnings, rerr := RemoveSkillExtra(
				filepath.Join(skillRoot, name),
				filepath.Join(extra.Root, name),
				force, dryRun)
			if rerr != nil {
				return moved, kept, warnings, rerr
			}
			moved = append(moved, removed...)
			warnings = append(warnings, extraWarnings...)
			extraKept = extraKept || k
			extraRemoved = extraRemoved || len(removed) > 0
		}
		if extraKept {
			keptExtras = append(keptExtras, extra)
			kept = append(kept, extra.Root)
			continue
		}
		if !dryRun && extraRemoved {
			removeEmptyTree(extra.Root)
		}
	}

	var keptFiles []SkillsManifestFile
	for _, f := range manifest.Files {
		abs, aerr := skillManifestAbs(&SkillsTargets{Scope: scope, ProjectRoot: projectRoot}, f.Path)
		if aerr != nil {
			warnings = append(warnings, aerr.Error())
			keptFiles = append(keptFiles, f)
			continue
		}
		info, lerr := lstatIfPresent(abs)
		if lerr != nil {
			return moved, kept, warnings, lerr
		}
		if info == nil {
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			warnings = append(warnings, fmt.Sprintf("%s 不是受管技能文件（目录或链接），保留", abs))
			keptFiles = append(keptFiles, f)
			continue
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return moved, kept, warnings, rerr
		}
		if !force && ComputeHash(string(raw)) != f.SHA256 {
			warnings = append(warnings, fmt.Sprintf("%s 内容已被改动，保留在源 scope；--force 才删除", abs))
			kept = append(kept, abs)
			keptFiles = append(keptFiles, f)
			continue
		}
		if !dryRun {
			if rerr := os.Remove(abs); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return moved, kept, warnings, rerr
			}
		}
		moved = append(moved, abs)
	}

	manifest.Files = keptFiles
	manifest.Extras = keptExtras
	if len(keptFiles) == 0 && len(keptExtras) == 0 {
		manifest.Adapters = nil
	}

	if !dryRun {
		if skillsManifestEmpty(manifest) {
			if rerr := os.Remove(manifestPath); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return moved, kept, warnings, rerr
			}
		} else if serr := SaveSkillsManifest(manifestPath, manifest); serr != nil {
			return moved, kept, warnings, serr
		}
		sourceTargets := &SkillsTargets{Scope: scope, ProjectRoot: projectRoot, SharedRoot: skillRoot}
		cleanupEmptySkillDirs(sourceTargets)
		if scope == SkillsScopeProject {
			CleanupEmptyDirs(projectRoot, SharedSkillDir)
		} else if entries, rerr := os.ReadDir(skillRoot); rerr == nil && len(entries) == 0 {
			_ = os.Remove(skillRoot)
		}
	}
	return moved, kept, warnings, nil
}
