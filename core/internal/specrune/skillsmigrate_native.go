package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"specrune/internal/disk"
)

func MigrateSkills(opts SkillsOptions) (*SkillsResult, error) {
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
	projectRoot = disk.NormalizeRepoRoot(projectRoot)

	if targetScope == SkillsScopeGlobal {
		return migrateProjectToGlobal(opts, projectRoot)
	}
	return migrateGlobalToProject(opts, projectRoot)
}

func migrateProjectToGlobal(opts SkillsOptions, projectRoot string) (*SkillsResult, error) {
	sourceManifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot))
	if err != nil {
		return nil, fmt.Errorf("读取源技能清单失败: %w", err)
	}
	if !ok || len(sourceManifest.Files) == 0 {
		return idempotentMigrateResult(opts, SkillsScopeProject, SkillsScopeGlobal, projectRoot)
	}
	adapters := append([]string(nil), sourceManifest.Adapters...)
	if len(adapters) == 0 {
		for _, extra := range sourceManifest.Extras {
			adapters = append(adapters, extra.Adapter)
		}
		adapters = sortedUniqueStrings(nil, adapters...)
	}
	if len(adapters) == 0 {
		return nil, fmt.Errorf("源技能清单没有 adapter 记录，无法确定目标落点：%s", ProjectSkillsManifestPath(projectRoot))
	}
	res := &SkillsResult{
		Adapter: "all", Scope: SkillsScopeGlobal,
		ExtraRoots: []SkillsExtra{},
		Created:    []string{}, Updated: []string{}, Skipped: []string{},
		Removed: []string{}, Moved: []string{}, Kept: []string{}, Warnings: []string{},
		DryRun: opts.DryRun,
	}
	var roots []string
	for _, adapter := range adapters {
		installed, ierr := InstallSkills(SkillsOptions{
			Adapter: adapter, Scope: SkillsScopeGlobal, Dir: projectRoot,
			SkillsDir: opts.SkillsDir, DryRun: opts.DryRun, Force: opts.Force,
			AllowScopeOverlap: true,
		})
		if ierr != nil {
			return nil, fmt.Errorf("写入目标 scope 失败（源技能未删除）: %w", ierr)
		}
		roots = append(roots, installed.SharedRoot)
		mergeSkillsResult(res, installed)
	}
	if len(roots) > 0 {
		res.SharedRoot = roots[0]
	}
	if len(roots) > 1 {
		res.Warnings = append(res.Warnings, "global 落点按宿主分开："+strings.Join(roots, "、"))
	}
	moved, kept, warnings, rerr := removeSourceSkillsForMigration(
		SkillsScopeProject, projectRoot, ProjectSkillsManifestPath(projectRoot),
		sourceManifest, opts.Force, opts.DryRun)
	if rerr != nil {
		return nil, rerr
	}
	res.Moved = append(res.Moved, moved...)
	res.Kept = append(res.Kept, kept...)
	res.Warnings = append(res.Warnings, warnings...)
	return res, nil
}

func migrateGlobalToProject(opts SkillsOptions, projectRoot string) (*SkillsResult, error) {
	type source struct {
		adapter string
		legacy  bool
	}
	var sources []source
	seen := map[string]bool{}
	for _, adapter := range SkillsAdapters {
		root, rerr := skillsGlobalRootForAdapterWithDir(adapter, opts.SkillsDir)
		if rerr != nil {
			continue
		}
		manifest, ok, merr := LoadSkillsManifest(filepath.Join(root, GlobalSkillsManifestName))
		if merr != nil {
			return nil, fmt.Errorf("读取全局技能清单失败: %w", merr)
		}
		if ok && len(manifest.Files) > 0 && slices.Contains(manifest.Adapters, adapter) {
			sources = append(sources, source{adapter: adapter})
			seen[adapter] = true
		}
	}
	if legacyRoot, lerr := skillsGlobalRoot(); lerr == nil {
		legacyManifest, ok, merr := LoadSkillsManifest(filepath.Join(legacyRoot, GlobalSkillsManifestName))
		if merr != nil {
			return nil, fmt.Errorf("读取旧全局技能清单失败: %w", merr)
		}
		if ok && len(legacyManifest.Files) > 0 {
			for _, adapter := range legacyManifest.Adapters {
				if adapter == "codex" || seen[adapter] {
					continue
				}
				if _, nerr := NormalizeSkillsAdapter(adapter); nerr != nil {
					continue
				}
				sources = append(sources, source{adapter: adapter, legacy: true})
				seen[adapter] = true
			}
		}
	}
	if len(sources) == 0 {
		return idempotentMigrateResult(opts, SkillsScopeGlobal, SkillsScopeProject, projectRoot)
	}
	if err := ensureProjectSkillsRoot(projectRoot); err != nil {
		return nil, err
	}
	res := &SkillsResult{
		Adapter: "all", Scope: SkillsScopeProject,
		SharedRoot: filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir)),
		ExtraRoots: []SkillsExtra{},
		Created:    []string{}, Updated: []string{}, Skipped: []string{},
		Removed: []string{}, Moved: []string{}, Kept: []string{}, Warnings: []string{},
		DryRun: opts.DryRun,
	}
	for _, src := range sources {
		installed, ierr := InstallSkills(SkillsOptions{
			Adapter: src.adapter, Scope: SkillsScopeProject, Dir: projectRoot,
			SkillsDir: opts.SkillsDir, DryRun: opts.DryRun, Force: opts.Force,
			AllowScopeOverlap: true,
		})
		if ierr != nil {
			return nil, fmt.Errorf("写入目标 scope 失败（源技能未删除）: %w", ierr)
		}
		mergeSkillsResult(res, installed)
	}
	for _, src := range sources {
		if src.legacy {
			targets, terr := ResolveSkillsTargets(SkillsOptions{
				Adapter: src.adapter, Scope: SkillsScopeGlobal, Dir: projectRoot, SkillsDir: opts.SkillsDir,
			})
			if terr != nil {
				return nil, terr
			}
			temp := newSkillsResult(targets)
			temp.DryRun = opts.DryRun
			if err := prepareLegacyGlobalExtra(targets, opts, temp); err != nil {
				return nil, err
			}
			if err := cleanupLegacyGlobalAdapter(targets, opts, temp); err != nil {
				return nil, err
			}
			res.Moved = append(res.Moved, temp.Removed...)
			res.Warnings = append(res.Warnings, temp.Warnings...)
			continue
		}
		removed, rerr := RemoveSkills(SkillsOptions{
			Adapter: src.adapter, Scope: SkillsScopeGlobal, Dir: projectRoot,
			SkillsDir: opts.SkillsDir, DryRun: opts.DryRun, Force: opts.Force,
		})
		if rerr != nil {
			return nil, rerr
		}
		res.Moved = append(res.Moved, removed.Removed...)
		res.Moved = append(res.Moved, removed.Moved...)
		res.Kept = append(res.Kept, removed.Kept...)
		res.Warnings = append(res.Warnings, removed.Warnings...)
	}
	return res, nil
}

func mergeSkillsResult(dst, src *SkillsResult) {
	dst.Created = append(dst.Created, src.Created...)
	dst.Updated = append(dst.Updated, src.Updated...)
	dst.Skipped = append(dst.Skipped, src.Skipped...)
	dst.Removed = append(dst.Removed, src.Removed...)
	dst.Moved = append(dst.Moved, src.Moved...)
	dst.Kept = append(dst.Kept, src.Kept...)
	dst.Warnings = append(dst.Warnings, src.Warnings...)
	dst.ExtraRoots = append(dst.ExtraRoots, src.ExtraRoots...)
}

func idempotentMigrateResult(opts SkillsOptions, sourceScope, targetScope, projectRoot string) (*SkillsResult, error) {
	if targetScope == SkillsScopeProject {
		if manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot)); err == nil &&
			ok && len(manifest.Files) > 0 {
			return &SkillsResult{
				Adapter: "all", Scope: targetScope,
				SharedRoot: filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir)),
				ExtraRoots: []SkillsExtra{},
				Created:    []string{}, Updated: []string{}, Skipped: []string{},
				Removed: []string{}, Moved: []string{}, Kept: []string{},
				Warnings: []string{fmt.Sprintf("没有可迁移的受管技能：%s scope 没有全局清单；目标 project 已受管，无需迁移。", sourceScope)},
				DryRun:   opts.DryRun,
			}, nil
		}
	} else {
		for _, adapter := range SkillsAdapters {
			root, err := skillsGlobalRootForAdapterWithDir(adapter, opts.SkillsDir)
			if err != nil {
				continue
			}
			if manifest, ok, err := LoadSkillsManifest(filepath.Join(root, GlobalSkillsManifestName)); err == nil &&
				ok && len(manifest.Files) > 0 {
				return &SkillsResult{
					Adapter: "all", Scope: targetScope, SharedRoot: root,
					ExtraRoots: []SkillsExtra{},
					Created:    []string{}, Updated: []string{}, Skipped: []string{},
					Removed: []string{}, Moved: []string{}, Kept: []string{},
					Warnings: []string{fmt.Sprintf("没有可迁移的受管技能：%s scope 没有项目清单；目标 global 已受管，无需迁移。", sourceScope)},
					DryRun:   opts.DryRun,
				}, nil
			}
		}
	}
	return nil, fmt.Errorf("没有可迁移的受管技能：%s scope 的清单不存在或不含技能。", sourceScope)
}
