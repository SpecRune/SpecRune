package specrune

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
func migrateSkillsLegacy(opts SkillsOptions) (*SkillsResult, error) {
	targetScope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if targetScope == "" {
		targetScope = SkillsScopeGlobal
	}
	if targetScope != SkillsScopeGlobal && targetScope != SkillsScopeProject {
		return nil, fmt.Errorf("未知的 --scope %q（可选：%s / %s）", opts.Scope, SkillsScopeGlobal, SkillsScopeProject)
	}

	projectRoot := strings.TrimSpace(opts.Dir)
	if projectRoot == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		projectRoot = cwd
	}
	projectRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	projectRoot = NormalizeRepoRoot(projectRoot)

	sourceScope := SkillsScopeProject
	if targetScope == SkillsScopeProject {
		sourceScope = SkillsScopeGlobal
	}

	sourceManifestPath, err := SkillsManifestPath(sourceScope, projectRoot)
	if err != nil {
		return nil, err
	}
	source, exists, err := LoadSkillsManifest(sourceManifestPath)
	if err != nil {
		return nil, fmt.Errorf("读取源技能清单失败: %w", err)
	}
	if !exists || len(source.Files) == 0 {
		// 二次执行幂等：同方向重跑时源清单已被上一次迁移清空，目标已经受管。
		// 这不是错误——报告「无需迁移」并保持成功退出，脚本可以安全重试；
		// 只有两侧都没有受管技能时才说明用户没有可搬的东西。
		targetManifestPath, terr := SkillsManifestPath(targetScope, projectRoot)
		if terr != nil {
			return nil, terr
		}
		targetManifest, targetOK, merr := LoadSkillsManifest(targetManifestPath)
		if merr != nil {
			return nil, fmt.Errorf("读取目标技能清单失败: %w", merr)
		}
		if targetOK && len(targetManifest.Files) > 0 &&
			(targetManifest.Scope == "" || targetManifest.Scope == targetScope) {
			var sharedRoot string
			if targetScope == SkillsScopeGlobal {
				root, rerr := skillsGlobalRoot()
				if rerr != nil {
					return nil, rerr
				}
				sharedRoot = root
			} else {
				sharedRoot = filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir))
			}
			return &SkillsResult{
				Adapter:    "all",
				Scope:      targetScope,
				SharedRoot: sharedRoot,
				ExtraRoots: append([]SkillsExtra{}, targetManifest.Extras...),
				Created:    []string{},
				Updated:    []string{},
				Skipped:    []string{},
				Removed:    []string{},
				Moved:      []string{},
				Kept:       []string{},
				Warnings: []string{fmt.Sprintf(
					"没有可迁移的受管技能：%s scope 的清单不存在或不含技能；目标 %s scope 已受管（%d 个文件），无需迁移。",
					sourceScope, targetScope, len(targetManifest.Files))},
				DryRun: opts.DryRun,
			}, nil
		}
		return nil, fmt.Errorf("没有可迁移的受管技能：%s scope 的清单不存在或不含技能（%s）。",
			sourceScope, sourceManifestPath)
	}
	if source.Scope != "" && source.Scope != sourceScope {
		return nil, fmt.Errorf("%s 的 scope=%q 与源 scope %q 不一致", sourceManifestPath, source.Scope, sourceScope)
	}

	// 目标落点由源清单里的 adapter 决定。migrate 没有 --adapter，搬的是整份
	// 清单；只搬某一个 adapter 用 install/remove。
	adapters := append([]string(nil), source.Adapters...)
	if len(adapters) == 0 {
		for _, extra := range source.Extras {
			adapters = append(adapters, extra.Adapter)
		}
		adapters = sortedUniqueStrings(nil, adapters...)
	}
	if len(adapters) == 0 {
		return nil, fmt.Errorf("源技能清单没有 adapter 记录，无法确定目标落点：%s。"+
			"先运行 `specrune skills install --adapter <adapter> --scope %s` 重新登记。",
			sourceManifestPath, sourceScope)
	}

	targetSharedRoot := ""
	var targetExtras []SkillsExtra
	for _, adapter := range adapters {
		targets, terr := ResolveSkillsTargets(SkillsOptions{
			Adapter:   adapter,
			Scope:     targetScope,
			Dir:       projectRoot,
			SkillsDir: opts.SkillsDir,
		})
		if terr != nil {
			return nil, terr
		}
		if targets.Scope != targetScope {
			return nil, fmt.Errorf("adapter %s 不支持 %s scope（会纠正为 %s），无法整机迁移。"+
				"先运行 `specrune skills remove --adapter %s --scope %s`，再迁移其余宿主。",
				adapter, targetScope, targets.Scope, adapter, sourceScope)
		}
		if targetSharedRoot == "" {
			targetSharedRoot = targets.SharedRoot
		} else if !sameSkillsPath(targetSharedRoot, targets.SharedRoot) {
			return nil, fmt.Errorf("adapter %s 的目标共享根 %s 与其它 adapter 的 %s 不一致",
				adapter, targets.SharedRoot, targetSharedRoot)
		}
		for _, extra := range targets.ExtraRoots {
			dup := false
			for _, existing := range targetExtras {
				if sameSkillsPath(existing.Root, extra.Root) {
					dup = true
					break
				}
			}
			if !dup {
				targetExtras = append(targetExtras, extra)
			}
		}
	}

	if targetScope == SkillsScopeProject {
		if err := ensureProjectSkillsRoot(projectRoot); err != nil {
			return nil, err
		}
	}

	res := &SkillsResult{
		Adapter:    "all",
		Scope:      targetScope,
		SharedRoot: targetSharedRoot,
		ExtraRoots: append([]SkillsExtra{}, targetExtras...),
		Created:    []string{},
		Updated:    []string{},
		Skipped:    []string{},
		Removed:    []string{},
		Moved:      []string{},
		Kept:       []string{},
		Warnings:   []string{},
		DryRun:     opts.DryRun,
	}

	// 先写目标：源清单在目标写入成功之前绝不动。
	for _, adapter := range adapters {
		installed, ierr := InstallSkills(SkillsOptions{
			Adapter:   adapter,
			Scope:     targetScope,
			Dir:       projectRoot,
			SkillsDir: opts.SkillsDir,
			DryRun:    opts.DryRun,
			Force:     opts.Force,
		})
		if ierr != nil {
			return nil, fmt.Errorf("写入目标 scope 失败（源技能未删除）: %w", ierr)
		}
		res.Created = append(res.Created, installed.Created...)
		res.Updated = append(res.Updated, installed.Updated...)
		res.Skipped = append(res.Skipped, installed.Skipped...)
		for _, warning := range installed.Warnings {
			// 迁移时项目清单尚未建立，install 会提示「全局受管技能已存在」；
			// 那正是本次要搬走的源，重复告警只会让用户以为迁移失败了。
			if targetScope == SkillsScopeProject && strings.Contains(warning, "全局受管技能已存在") {
				continue
			}
			res.Warnings = append(res.Warnings, warning)
		}
		for _, installedExtra := range installed.ExtraRoots {
			for i := range res.ExtraRoots {
				if sameSkillsPath(res.ExtraRoots[i].Root, installedExtra.Root) {
					res.ExtraRoots[i].Mode = installedExtra.Mode
				}
			}
		}
	}

	moved, kept, warnings, err := removeSourceSkillsForMigration(sourceScope, projectRoot, sourceManifestPath, source, opts.Force, opts.DryRun)
	if err != nil {
		return nil, err
	}
	res.Moved = append(res.Moved, moved...)
	res.Kept = append(res.Kept, kept...)
	res.Warnings = append(res.Warnings, warnings...)
	return res, nil
}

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
