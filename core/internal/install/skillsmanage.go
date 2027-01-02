package install

// skillsmanage.go 是 `specrune skills` 的管理面：共享根快照与基线、

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"specrune/internal/install/assets"
)

// SkillExtraFilesFor 取某个技能目录的逐文件基线（路径相对技能目录）。
func SkillExtraFilesFor(files []SkillsManifestFile, name string) []SkillsManifestFile {
	prefix := name + "/"
	var out []SkillsManifestFile
	for _, f := range files {
		if rel, ok := strings.CutPrefix(f.Path, prefix); ok {
			out = append(out, SkillsManifestFile{Path: rel, SHA256: f.SHA256})
		}
	}
	return out
}

// skillSnapshotFor 取某个技能目录在共享根快照里的内容（路径相对技能目录）。
func skillSnapshotFor(snapshot SkillSharedSnapshot, name string) SkillSharedSnapshot {
	if len(snapshot) == 0 {
		return nil
	}
	var out SkillSharedSnapshot
	prefix := name + "/"
	for rel, content := range snapshot {
		if sub, ok := strings.CutPrefix(rel, prefix); ok {
			if out == nil {
				out = SkillSharedSnapshot{}
			}
			out[sub] = content
		}
	}
	return out
}

// SnapshotProjectSkillExtras 给项目 scope 额外落点所对应的共享根内容拍快照。
//
// update 只在项目技能清单存在且 scope=project 时才管额外落点；没有落点或
// 不是 project scope 时返回 nil。
func SnapshotProjectSkillExtras(projectRoot string) (SkillSharedSnapshot, error) {
	manifest, exists, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot))
	if err != nil {
		return nil, err
	}
	if !exists || manifest.Scope != SkillsScopeProject || len(manifest.Extras) == 0 {
		return nil, nil
	}
	return SnapshotSkillShared(filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir)))
}

// RefreshProjectSkillExtras 把项目 scope 的额外落点对齐到共享根当前内容，
// 逐文件判定规则与 skills install 相同（req:skills-commands#skills-command-contract）。
//
// update 写完共享根之后调用。snapshot 必须是 update 写共享根之前取到的
// SnapshotProjectSkillExtras 结果：它给没有逐文件基线的旧清单提供「副本没被
// 改过」的一次性证据。pending 是 update 在 dry-run 下还将写出的共享根内容
// （键相对共享根），只在 dryRun 下参与判定，非 dry-run 一律忽略——那时共享
// 根已经落盘。added 是本次在共享根新建了 SKILL.md 的技能名：额外落点里缺失
// 的技能目录只有属于这里才新建。项目清单不存在或不是 project scope 时返回
// nil——global 落点不归 update 管。
//
// 刷新与否看磁盘：清单的 mode 只是上次的汇总，mixed 落点里以复制回退落下的
// 技能同样要刷，链接形态的技能目录跟着共享根走、无事可做。落点根目录已不
// 存在时不重建，只告警。
func RefreshProjectSkillExtras(projectRoot string, snapshot, pending SkillSharedSnapshot, added map[string]bool, dryRun bool) (*SkillsResult, error) {
	manifestPath := ProjectSkillsManifestPath(projectRoot)
	manifest, exists, err := LoadSkillsManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("读取技能清单失败: %w", err)
	}
	if !exists || manifest.Scope != SkillsScopeProject {
		return nil, nil
	}
	t := &SkillsTargets{
		Scope:       SkillsScopeProject,
		ProjectRoot: projectRoot,
		SharedRoot:  filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir)),
	}
	res := &SkillsResult{
		Scope:      SkillsScopeProject,
		SharedRoot: t.SharedRoot,
		Created:    []string{},
		Updated:    []string{},
		Skipped:    []string{},
		Removed:    []string{},
		Refreshed:  []string{},
		Moved:      []string{},
		Kept:       []string{},
		Warnings:   []string{},
	}
	var kept []SkillsExtra
	for _, extra := range manifest.Extras {
		if !WithinPath(extra.Root, projectRoot) {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("额外落点 %s 不在项目 %s 内，拒绝刷新（清单可能已损坏）", extra.Root, projectRoot))
			kept = append(kept, extra)
			continue
		}
		updated, warnings, rerr := installSkillsExtraRoot(t, res, extra, snapshot, SkillsOptions{
			DryRun:             dryRun,
			PendingSkillWrites: pending,
			AddedSkills:        added,
			SkipMissingLanding: true,
		})
		if rerr != nil {
			return nil, rerr
		}
		res.Warnings = append(res.Warnings, warnings...)
		kept = append(kept, updated)
		res.ExtraRoots = append(res.ExtraRoots, updated)
	}
	if dryRun {
		return res, nil
	}
	manifest.Extras = kept
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		return nil, err
	}
	return res, nil
}

// RemoveSkills 移除某个 adapter 在目标 scope 的受管技能。
//
// 共享文件只有在最后一个 adapter 也被摘掉时才删；删之前逐个比对清单哈希，
// 用户改过的文件保留并告警。额外落点按 adapter 单独清理。
func RemoveSkills(opts SkillsOptions) (*SkillsResult, error) {
	t, err := ResolveSkillsTargets(opts)
	if err != nil {
		return nil, err
	}
	if t.Scope == SkillsScopeProject {
		if err := ensureProjectSkillsRoot(t.ProjectRoot); err != nil {
			return nil, err
		}
	}

	manifestPath := skillsManifestPathForTargets(t)
	manifest, exists, err := LoadSkillsManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("读取技能清单失败: %w", err)
	}
	res := newSkillsResult(t)
	if !exists {
		res.Managed = false
		res.Warnings = append(res.Warnings, "没有受管技能清单，未删除任何文件")
		return res, nil
	}
	res.Managed = true
	if manifest.Scope != "" && manifest.Scope != t.Scope {
		return nil, fmt.Errorf("%s 的 scope=%q 与本次 %q 不一致", manifestPath, manifest.Scope, t.Scope)
	}

	hadAdapter := slices.Contains(manifest.Adapters, t.Adapter)
	if !hadAdapter {
		res.Warnings = append(res.Warnings, fmt.Sprintf("清单里没有 adapter %q 的记录", t.Adapter))
	}

	// 删除前先校验该 adapter 的全部额外落点：清单是可以被改写的数据文件，
	// 一条指向项目外或相对路径的 root 不能因为写在清单里就获得删除授权。
	// 预校验放在任何删除动作之前，避免「删了一半才发现清单不安全」。
	for _, extra := range manifest.Extras {
		if extra.Adapter != t.Adapter {
			continue
		}
		if !filepath.IsAbs(extra.Root) {
			return nil, fmt.Errorf("额外落点 %s 不是绝对路径，拒绝移除（清单可能已损坏）", extra.Root)
		}
		if t.Scope == SkillsScopeProject && !WithinPath(extra.Root, t.ProjectRoot) {
			return nil, fmt.Errorf("额外落点 %s 不在项目 %s 内，拒绝移除（清单可能已损坏）", extra.Root, t.ProjectRoot)
		}
	}

	var keptExtras []SkillsExtra
	for _, extra := range manifest.Extras {
		if extra.Adapter != t.Adapter {
			keptExtras = append(keptExtras, extra)
			continue
		}
		removed, kept, warnings, rerr := removeSkillsExtraForTarget(extra.Root, t.SharedRoot, opts.Force, opts.DryRun)
		if rerr != nil {
			return nil, rerr
		}
		res.Removed = append(res.Removed, removed...)
		res.Warnings = append(res.Warnings, warnings...)
		if kept {
			keptExtras = append(keptExtras, extra)
		}
	}
	manifest.Extras = keptExtras
	manifest.Adapters = removeString(manifest.Adapters, t.Adapter)

	if len(manifest.Adapters) == 0 {
		var keptFiles []SkillsManifestFile
		for _, f := range manifest.Files {
			abs, aerr := skillManifestAbs(t, f.Path)
			if aerr != nil {
				res.Warnings = append(res.Warnings, aerr.Error())
				keptFiles = append(keptFiles, f)
				continue
			}
			info, lerr := LstatIfPresent(abs)
			if lerr != nil {
				return nil, lerr
			}
			if info == nil {
				continue
			}
			if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("%s 不是受管技能文件（目录或链接），保留", abs))
				keptFiles = append(keptFiles, f)
				continue
			}
			raw, rerr := os.ReadFile(abs)
			if rerr != nil {
				return nil, rerr
			}
			if !opts.Force && ComputeHash(string(raw)) != f.SHA256 {
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("%s 内容已被改动，保留；--force 才删除", abs))
				res.Skipped = append(res.Skipped, abs)
				keptFiles = append(keptFiles, f)
				continue
			}
			if !opts.DryRun {
				if rerr := os.Remove(abs); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
					return nil, rerr
				}
			}
			res.Removed = append(res.Removed, abs)
		}
		manifest.Files = keptFiles
		if !opts.DryRun {
			cleanupEmptySkillDirs(t)
		}
	}

	if !opts.DryRun {
		if skillsManifestEmpty(manifest) {
			if rerr := os.Remove(manifestPath); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return nil, rerr
			}
		} else if serr := SaveSkillsManifest(manifestPath, manifest); serr != nil {
			return nil, serr
		}
		if t.Scope == SkillsScopeProject {
			CleanupEmptyDirs(t.ProjectRoot, SharedSkillDir)
		} else if entries, rerr := os.ReadDir(t.SharedRoot); rerr == nil && len(entries) == 0 {
			_ = os.Remove(t.SharedRoot)
		}
	}
	return res, nil
}

func removeSkillsExtraForTarget(extraRoot, sharedRoot string, force, dryRun bool) (removed []string, kept bool, warnings []string, err error) {
	seen := map[string]bool{}
	for _, skill := range assets.Skills() {
		if skill.Rel != "SKILL.md" || seen[skill.Name] {
			continue
		}
		seen[skill.Name] = true
		r, k, w, rerr := RemoveSkillExtra(
			filepath.Join(sharedRoot, skill.Name),
			filepath.Join(extraRoot, skill.Name),
			force, dryRun)
		if rerr != nil {
			return removed, kept, warnings, rerr
		}
		removed = append(removed, r...)
		warnings = append(warnings, w...)
		kept = kept || k
	}
	if !dryRun && !kept {
		removeEmptyTree(extraRoot)
	}
	return removed, kept, warnings, nil
}

// skillManifestAbs 把清单键解析成绝对路径，并拒绝跳出 scope 基准的路径。
func skillManifestAbs(t *SkillsTargets, key string) (string, error) {
	base := skillsManifestBaseForTargets(t)
	if err := ValidateManagedRelativePath(key); err != nil {
		return "", err
	}
	// 项目清单的键必须落在项目共享技能根下；否则一条 .specrune/.state 里的
	// 数据文件就能把删除/读取面指向项目根上的任意文件。
	if t.Scope == SkillsScopeProject && !strings.HasPrefix(key, SharedSkillDir+"/") {
		return "", fmt.Errorf("技能清单键不在 %s/ 下: %s", SharedSkillDir, key)
	}
	abs := filepath.Join(base, filepath.FromSlash(key))
	if !WithinPath(abs, base) {
		return "", fmt.Errorf("技能清单路径逃出了 %s: %s", base, key)
	}
	return abs, nil
}

func cleanupEmptySkillDirs(t *SkillsTargets) {
	root := t.SharedRoot
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		removeEmptyTree(filepath.Join(root, e.Name()))
	}
}

// StatusSkills 报告某个 adapter / scope 的安装状态。
//
// 没有清单时只报告落点矩阵，不制造错误；清单存在时检查缺失文件、哈希漂移、
// 额外落点的链接失效与副本漂移，并报告同名技能同时出现在两个 scope 的情况。
func StatusSkills(opts SkillsOptions) (*SkillsResult, error) {
	t, err := ResolveSkillsTargets(opts)
	if err != nil {
		return nil, err
	}
	manifestPath := skillsManifestPathForTargets(t)
	manifest, exists, err := LoadSkillsManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("读取技能清单失败: %w", err)
	}
	res := newSkillsResult(t)
	res.Managed = exists
	if !exists {
		fillDetectedSkillModes(res, t)
		res.Warnings = append(res.Warnings, DuplicateSkillsWarning(t.ProjectRoot)...)
		return res, nil
	}
	if manifest.Scope != "" && manifest.Scope != t.Scope {
		return nil, fmt.Errorf("%s 的 scope=%q 与本次 %q 不一致", manifestPath, manifest.Scope, t.Scope)
	}
	res.Files = len(manifest.Files)
	if !slices.Contains(manifest.Adapters, t.Adapter) {
		res.Warnings = append(res.Warnings, fmt.Sprintf("清单里没有 adapter %q 的记录", t.Adapter))
	}

	for _, f := range manifest.Files {
		abs, aerr := skillManifestAbs(t, f.Path)
		if aerr != nil {
			res.Warnings = append(res.Warnings, aerr.Error())
			continue
		}
		info, lerr := LstatIfPresent(abs)
		if lerr != nil {
			return nil, lerr
		}
		if info == nil {
			res.Missing = append(res.Missing, abs)
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			res.Drifted = append(res.Drifted, abs)
			continue
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil, rerr
		}
		if ComputeHash(string(raw)) != f.SHA256 {
			res.Drifted = append(res.Drifted, abs)
		}
	}
	for _, extra := range manifest.Extras {
		if extra.Adapter != t.Adapter {
			continue
		}
		mode, warns := inspectSkillsExtra(extra, t.SharedRoot, manifest)
		if mode != "" {
			extra.Mode = mode
		}
		res.Warnings = append(res.Warnings, warns...)
		found := false
		for i := range res.ExtraRoots {
			if sameSkillsPath(res.ExtraRoots[i].Root, extra.Root) {
				res.ExtraRoots[i].Mode = extra.Mode
				found = true
			}
		}
		if !found {
			res.ExtraRoots = append(res.ExtraRoots, extra)
		}
	}
	fillDetectedSkillModes(res, t)
	res.Warnings = append(res.Warnings, DuplicateSkillsWarning(t.ProjectRoot)...)
	return res, nil
}

func fillDetectedSkillModes(res *SkillsResult, t *SkillsTargets) {
	for i := range res.ExtraRoots {
		if res.ExtraRoots[i].Mode != "" {
			continue
		}
		var modes []string
		for _, skill := range assets.Skills() {
			if skill.Rel != "SKILL.md" {
				continue
			}
			mode, _, _ := InspectSkillInstall(filepath.Join(t.SharedRoot, skill.Name), filepath.Join(res.ExtraRoots[i].Root, skill.Name))
			if mode != "" && !slices.Contains(modes, mode) {
				modes = append(modes, mode)
			}
		}
		switch len(modes) {
		case 0:
			res.ExtraRoots[i].Mode = ""
		case 1:
			res.ExtraRoots[i].Mode = modes[0]
		default:
			res.ExtraRoots[i].Mode = "mixed"
		}
	}
}

func inspectSkillsExtra(extra SkillsExtra, sharedRoot string, manifest *SkillsManifest) (string, []string) {
	var warnings []string
	modes := map[string]bool{}
	for _, name := range ManifestSkillNames(manifest, "") {
		mode, valid, _, detail := InspectSkillInstallWithBaseline(
			filepath.Join(sharedRoot, name), filepath.Join(extra.Root, name),
			SkillExtraFilesFor(extra.Files, name))
		if mode != "" {
			modes[mode] = true
		}
		if valid {
			continue
		}
		warnings = append(warnings, fmt.Sprintf("%s: %s", filepath.Join(extra.Root, name), detail))
	}
	return dominantSkillsMode(modes), warnings
}

// projectGuardRoot 返回固化基线时要做的落点范围校验的基准：项目清单只认项目
// 内的落点，全局清单不限制（落点本来就在项目外）。
func projectGuardRoot(t *SkillsTargets) string {
	if t.Scope == SkillsScopeProject {
		return t.ProjectRoot
	}
	return ""
}

// BootstrapProjectSkillExtraBaselines 给项目清单里还没有逐文件基线的落点固化
// 基线，必须在 update 覆盖共享根之前调用。
//
// 没有基线的旧清单只能凭「覆盖前的共享根内容」证明副本没被改过，而这份内容
// 只在覆盖之前读得到。把「副本当前内容等于它」的文件先记进清单，首次刷新
// 中断后重跑才拿得到证据。snapshot 是 SnapshotProjectSkillExtras 的结果，为
// nil 时不记任何东西。返回告警；保存失败才返回错误，此时调用方退回一次性
// 证据并告警。
func BootstrapProjectSkillExtraBaselines(projectRoot string, snapshot SkillSharedSnapshot) ([]string, error) {
	manifestPath := ProjectSkillsManifestPath(projectRoot)
	manifest, exists, err := LoadSkillsManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("读取技能清单失败: %w", err)
	}
	if !exists || manifest.Scope != SkillsScopeProject || len(manifest.Extras) == 0 {
		return nil, nil
	}
	return bootstrapExtraBaselines(manifestPath, manifest, projectRoot, snapshot)
}

// bootstrapExtraBaselines 对清单里没有逐文件基线的落点固化基线并保存清单；
// projectRoot 非空时只处理项目内的落点。某个落点读不了只告警、不中断——
// 固化是给旧清单补证据，拿不到就退回一次性证据。
func bootstrapExtraBaselines(manifestPath string, manifest *SkillsManifest, projectRoot string, snapshot SkillSharedSnapshot) ([]string, error) {
	var warnings []string
	changed := false
	for i := range manifest.Extras {
		extra := &manifest.Extras[i]
		if len(extra.Files) > 0 || len(snapshot) == 0 {
			continue
		}
		if projectRoot != "" && !WithinPath(extra.Root, projectRoot) {
			warnings = append(warnings, fmt.Sprintf("额外落点 %s 不在项目 %s 内，不为它记录副本基线", extra.Root, projectRoot))
			continue
		}
		files, err := copyBaselineFromSnapshot(extra.Root, snapshot)
		if err != nil {
			warnings = append(warnings,
				fmt.Sprintf("额外落点 %s 的副本基线没有固化，本次只能凭覆盖前的共享根内容刷新: %v", extra.Root, err))
			continue
		}
		if len(files) == 0 {
			continue
		}
		extra.Files = files
		changed = true
	}
	if !changed {
		return warnings, nil
	}
	return warnings, SaveSkillsManifest(manifestPath, manifest)
}

// copyBaselineFromSnapshot 把落点里「副本文件当前内容等于覆盖前共享根内容」
// 的文件记成基线。只看磁盘上是真实目录的技能——链接形态没有副本；与共享根
// 不等的文件不记，那是改动，留给刷新时保留并点名。
func copyBaselineFromSnapshot(extraRoot string, snapshot SkillSharedSnapshot) ([]SkillsManifestFile, error) {
	skills := map[string]bool{}
	for key := range snapshot {
		if name, _, ok := strings.Cut(key, "/"); ok {
			skills[name] = true
		}
	}
	var files []SkillsManifestFile
	for name := range skills {
		target := filepath.Join(extraRoot, name)
		info, err := LstatIfPresent(target)
		if err != nil {
			return nil, err
		}
		if info == nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		for key, content := range snapshot {
			rel, ok := strings.CutPrefix(key, name+"/")
			if !ok {
				continue
			}
			cur, state, err := skillCopyFileState(filepath.Join(target, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			if state == skillFileRegular && cur == ComputeHash(content) {
				files = append(files, SkillsManifestFile{Path: key, SHA256: cur})
			}
		}
	}
	slices.SortFunc(files, func(a, b SkillsManifestFile) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

// ManifestSkillNames 返回清单里的技能名。projectPrefix 为空时按传入 scope 的
// 清单键推导；调用方也可显式传 SharedSkillDir 前缀。
func ManifestSkillNames(m *SkillsManifest, projectPrefix string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range m.Files {
		key := f.Path
		if projectPrefix != "" {
			prefix := strings.TrimSuffix(toPosixPath(projectPrefix), "/") + "/"
			if !strings.HasPrefix(key, prefix) {
				continue
			}
			key = strings.TrimPrefix(key, prefix)
		} else if after, ok := strings.CutPrefix(key, SharedSkillDir+"/"); ok {
			key = after
		}
		name, _, ok := strings.Cut(key, "/")
		if !ok || name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func DuplicateSkillsWarning(projectRoot string) []string {
	projectManifest, projectOK, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot))
	if err != nil || !projectOK || projectManifest.Scope != SkillsScopeProject {
		return nil
	}
	projectNames := ManifestSkillNames(projectManifest, SharedSkillDir)
	var warnings []string
	for _, adapter := range SkillsAdapters {
		globalRoot, gerr := SkillsGlobalRootForAdapter(adapter)
		if gerr != nil {
			continue
		}
		globalManifest, globalOK, gerr := LoadSkillsManifest(filepath.Join(globalRoot, GlobalSkillsManifestName))
		if gerr != nil || !globalOK {
			continue
		}
		globalNames := ManifestSkillNames(globalManifest, "")
		var dup []string
		for _, name := range projectNames {
			if slices.Contains(globalNames, name) {
				dup = append(dup, name)
			}
		}
		if len(dup) > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"adapter %s 的同一技能同时装在 global（%s）与 project 两处：%s（宿主可能看到重复技能；用 skills migrate 统一切换）",
				adapter, globalRoot, strings.Join(dup, ", ")))
		}
	}
	return warnings
}

// ProjectSkillsRemoval 描述 uninstall / ablate 要处理的项目受管技能路径。
//
// Files 的键是相对项目根的 POSIX 路径；symlink 条目的哈希为空。Dirs 是删除
// 后可以按「空则清理」处理的目录（相对项目根）。
type ProjectSkillsRemoval struct {
	Files    map[string]string
	Dirs     []string
	Warnings []string
}

// BuildProjectSkillsRemoval 汇总项目 scope 的受管技能删除面。
//
// 只认项目清单与项目内的额外落点；全局清单与全局落点永远不进这里。
func BuildProjectSkillsRemoval(projectRoot string) (*ProjectSkillsRemoval, error) {
	out := &ProjectSkillsRemoval{Files: map[string]string{}}
	manifest, exists, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot))
	if err != nil {
		return nil, err
	}
	if !exists || manifest.Scope != SkillsScopeProject {
		return out, nil
	}

	for _, f := range manifest.Files {
		abs, aerr := skillManifestAbs(&SkillsTargets{Scope: SkillsScopeProject, ProjectRoot: projectRoot}, f.Path)
		if aerr != nil {
			out.Warnings = append(out.Warnings, aerr.Error())
			continue
		}
		rel, rerr := filepath.Rel(projectRoot, abs)
		if rerr != nil || !WithinPath(abs, projectRoot) {
			continue
		}
		if _, aerr := AssertSafeManagedPath(projectRoot, filepath.ToSlash(rel)); aerr != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %v，保留", abs, aerr))
			continue
		}
		info, lerr := LstatIfPresent(abs)
		if lerr != nil {
			return nil, lerr
		}
		if info == nil {
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s 不是普通受管文件，保留", abs))
			continue
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil, rerr
		}
		if ComputeHash(string(raw)) != f.SHA256 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s 内容已被改动，保留", abs))
			continue
		}
		out.Files[filepath.ToSlash(rel)] = f.SHA256
	}

	for _, extra := range manifest.Extras {
		if !WithinPath(extra.Root, projectRoot) {
			continue
		}
		rootRel, rerr := filepath.Rel(projectRoot, extra.Root)
		if rerr != nil {
			continue
		}
		out.Dirs = append(out.Dirs, filepath.ToSlash(rootRel))
		for _, name := range ManifestSkillNames(manifest, SharedSkillDir) {
			target := filepath.Join(extra.Root, name)
			info, lerr := LstatIfPresent(target)
			if lerr != nil {
				return nil, lerr
			}
			if info == nil {
				continue
			}
			shared := filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir), name)
			mode, valid, detail := InspectSkillInstall(shared, target)
			if mode == SkillsModeSymlink {
				matches, dangling := symlinkMatches(shared, target)
				if !matches && !dangling {
					out.Warnings = append(out.Warnings,
						fmt.Sprintf("%s 是指向其它位置的链接，保留", target))
					continue
				}
				rel, rerr := filepath.Rel(projectRoot, target)
				if rerr == nil && WithinPath(target, projectRoot) {
					if _, aerr := AssertSafeManagedPath(projectRoot, filepath.ToSlash(rel)); aerr != nil {
						out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %v，保留", target, aerr))
						continue
					}
					out.Files[filepath.ToSlash(rel)] = ""
				}
				if !valid {
					out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %s", target, detail))
				}
				continue
			}
			if mode == SkillsModeCopy {
				skillDirRel, _ := filepath.Rel(projectRoot, target)
				out.Dirs = append(out.Dirs, filepath.ToSlash(skillDirRel))
				for _, skill := range assets.Skills() {
					if skill.Name != name {
						continue
					}
					abs := filepath.Join(target, filepath.FromSlash(skill.Rel))
					fi, ferr := LstatIfPresent(abs)
					if ferr != nil {
						return nil, ferr
					}
					if fi == nil || fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
						continue
					}
					raw, ferr := os.ReadFile(abs)
					if ferr != nil {
						return nil, ferr
					}
					if ComputeHash(string(raw)) != ComputeHash(skill.Content) {
						out.Warnings = append(out.Warnings, fmt.Sprintf("%s 内容已被改动，保留", abs))
						continue
					}
					rel, rerr := filepath.Rel(projectRoot, abs)
					if rerr == nil && WithinPath(abs, projectRoot) {
						if _, aerr := AssertSafeManagedPath(projectRoot, filepath.ToSlash(rel)); aerr != nil {
							out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %v，保留", abs, aerr))
							continue
						}
						out.Files[filepath.ToSlash(rel)] = ComputeHash(skill.Content)
					}
				}
				if !valid {
					out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %s", target, detail))
				}
				continue
			}
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s 不是目录或链接，保留", target))
		}
	}
	out.Dirs = sortedUniqueStrings(nil, out.Dirs...)
	return out, nil
}

// CleanupEmptyProjectDirs 删除列表中变空的项目内目录（从深到浅）。
func CleanupEmptyProjectDirs(projectRoot string, dirs []string) {
	sorted := append([]string(nil), dirs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return strings.Count(sorted[i], "/") > strings.Count(sorted[j], "/")
	})
	for _, rel := range sorted {
		rel = toPosixPath(strings.TrimSpace(rel))
		if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
			continue
		}
		abs := filepath.Join(projectRoot, filepath.FromSlash(rel))
		if !WithinPath(abs, projectRoot) || sameSkillsPath(abs, projectRoot) {
			continue
		}
		entries, err := os.ReadDir(abs)
		if err != nil || len(entries) != 0 {
			continue
		}
		_ = os.Remove(abs)
	}
}

// SyncProjectSkillManifestHashes 在 update 写出技能文件后刷新项目清单的哈希。
//
// 技能清单是 update 的三向合并基线（MergeProjectSkillHashes）。只更新
// `.template-hashes.json` 而不更新它，下一轮 update 会把刚写出的新内容当成
// 「基线没变、磁盘被改过」的冲突，doctor 也会一直报告副本漂移；uninstall 还会
// 因为哈希不匹配而把本工具刚写的技能当成用户改动保留下来。written 是本次
// update 真正写出（或修复基线）的「路径 → 内容」，因此只覆盖这些路径，用户
// 跳过或保留改动的文件仍保持旧基线。
func SyncProjectSkillManifestHashes(projectRoot string, written map[string]string) error {
	if len(written) == 0 {
		return nil
	}
	manifestPath := ProjectSkillsManifestPath(projectRoot)
	manifest, exists, err := LoadSkillsManifest(manifestPath)
	if err != nil {
		return fmt.Errorf("读取技能清单失败: %w", err)
	}
	if !exists || manifest.Scope != SkillsScopeProject {
		return nil
	}

	current := make(map[string]bool, len(assets.Skills()))
	for _, s := range assets.Skills() {
		current[SharedSkillDir+"/"+s.Name+"/"+s.Rel] = true
	}
	index := make(map[string]int, len(manifest.Files))
	for i, f := range manifest.Files {
		index[f.Path] = i
	}
	changed := false
	for rel, content := range written {
		rel = toPosixPath(rel)
		if !current[rel] {
			continue
		}
		hash := ComputeHash(content)
		if i, ok := index[rel]; ok {
			if manifest.Files[i].SHA256 != hash {
				manifest.Files[i].SHA256 = hash
				changed = true
			}
			continue
		}
		manifest.Files = append(manifest.Files, SkillsManifestFile{Path: rel, SHA256: hash})
		index[rel] = len(manifest.Files) - 1
		changed = true
	}
	if !changed {
		return nil
	}
	return SaveSkillsManifest(manifestPath, manifest)
}

// MergeProjectSkillHashes 把项目技能清单的哈希并入 update 的三向合并基线。
//
// 技能由 skills install 单独维护，不写 `.template-hashes.json`；update 只有在
// 项目清单存在且 scope=project 时才把技能纳入模板集合，因此也必须把同一份
// 清单哈希当作 base，否则每个技能都会因「没有基线」被判成冲突。
func MergeProjectSkillHashes(projectRoot string, hashes TemplateHashes) TemplateHashes {
	manifest, exists, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot))
	if err != nil || !exists || manifest.Scope != SkillsScopeProject {
		return hashes
	}
	out := hashes
	if out == nil {
		out = TemplateHashes{}
	}
	for _, f := range manifest.Files {
		out[f.Path] = f.SHA256
	}
	return out
}

// init 不再写技能，但旧项目的 `.agents/skills/specrune-*` 仍有效；这里只用来
// 给出迁移提示，不决定是否删除任何文件。
func HasLegacyProjectSkills(projectRoot string) bool {
	entries, err := os.ReadDir(filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir)))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "specrune-") {
			return true
		}
	}
	return false
}

// sameSkillsPath 比较两个绝对路径；Windows 盘符与大小写不敏感。
func sameSkillsPath(a, b string) bool {
	aa, aerr := filepath.Abs(a)
	bb, berr := filepath.Abs(b)
	if aerr != nil {
		aa = a
	}
	if berr != nil {
		bb = b
	}
	aa, bb = filepath.Clean(aa), filepath.Clean(bb)
	// 与 WithinPath 同理：macOS 的 /var 指向 /private/var，不解析会把同一个
	// 目录判成两个。
	aa, bb = resolveExistingPrefix(aa), resolveExistingPrefix(bb)
	if IsWindows() {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}
