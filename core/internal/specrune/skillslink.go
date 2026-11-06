package specrune

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"specrune/internal/specrune/assets"
)

// skillslink.go 负责 Claude / DSH 额外落点的目录链接与复制回退。
//
// 优先建目录链接：真实文件只有共享根一份，额外落点不会随版本漂移。Windows
// 无创建符号链接权限时（普通用户默认如此）回退为真实副本，并把 mode=copy
// 记进清单，doctor 据此报告。
//
// 链接失效（目标已不存在）可以安全重建：悬空链接本身没有数据可丢。指向别处
// 的链接与用户改动过的副本默认保留，--force 才覆盖/删除。

const (
	// SkillsModeSymlink 表示额外落点是指向共享根的目录链接。
	SkillsModeSymlink = "symlink"
	// SkillsModeCopy 表示额外落点是真实副本（链接不可用时的回退）。
	SkillsModeCopy = "copy"
)

// skillSymlink 是 os.Symlink 的测试接缝：Windows 上无法稳定构造「有权限」的
// 环境，回退路径只能靠注入失败来覆盖。
var skillSymlink = os.Symlink

// InstallSkillExtra 把共享技能目录放到额外落点，返回实际 mode 与动作。
//
// action 取值：created / updated / skipped。skipped 不代表失败——已存在的
// 有效链接或未改动副本就是幂等命中。
func InstallSkillExtra(sharedDir, targetDir string, force, dryRun bool) (mode, action string, warnings []string, err error) {
	info, lerr := lstatIfPresent(targetDir)
	if lerr != nil {
		return "", "", nil, lerr
	}
	if info == nil {
		if dryRun {
			return SkillsModeSymlink, "created", nil, nil
		}
		mode, warnings, err = createSkillLinkOrCopy(sharedDir, targetDir)
		if err != nil {
			return "", "", warnings, err
		}
		return mode, "created", warnings, nil
	}

	if info.Mode()&os.ModeSymlink != 0 {
		ok, dangling := symlinkMatches(sharedDir, targetDir)
		if ok {
			return SkillsModeSymlink, "skipped", nil, nil
		}
		if dangling && !force {
			// 悬空链接没有数据可丢，重建是安全的；这满足「链接失效可重建」。
			if dryRun {
				return SkillsModeSymlink, "updated", nil, nil
			}
			if rerr := os.Remove(targetDir); rerr != nil {
				return SkillsModeSymlink, "", nil, rerr
			}
			mode, warnings, err = createSkillLinkOrCopy(sharedDir, targetDir)
			if err != nil {
				return "", "", warnings, err
			}
			return mode, "updated", warnings, nil
		}
		if !force {
			return SkillsModeSymlink, "skipped",
				[]string{fmt.Sprintf("%s 是指向其它位置的链接，保留；--force 才重建", targetDir)}, nil
		}
		if !dryRun {
			if rerr := os.Remove(targetDir); rerr != nil {
				return SkillsModeSymlink, "", nil, rerr
			}
			mode, warnings, err = createSkillLinkOrCopy(sharedDir, targetDir)
			if err != nil {
				return "", "", warnings, err
			}
		}
		if mode == "" {
			mode = SkillsModeSymlink
		}
		return mode, "updated", warnings, nil
	}

	if info.IsDir() {
		valid, diff := compareSkillCopy(sharedDir, targetDir)
		if valid {
			return SkillsModeCopy, "skipped", nil, nil
		}
		if !force {
			return SkillsModeCopy, "skipped",
				[]string{fmt.Sprintf("%s 是已改动的副本（%s），保留；--force 才重建", targetDir, strings.Join(diff, "; "))}, nil
		}
		if dryRun {
			return SkillsModeSymlink, "updated", nil, nil
		}
		if rerr := os.RemoveAll(targetDir); rerr != nil {
			return SkillsModeCopy, "", nil, rerr
		}
		mode, warnings, err = createSkillLinkOrCopy(sharedDir, targetDir)
		if err != nil {
			return "", "", warnings, err
		}
		return mode, "updated", warnings, nil
	}

	if !force {
		return "", "skipped",
			[]string{fmt.Sprintf("%s 不是目录或链接，保留；--force 才覆盖", targetDir)}, nil
	}
	if !dryRun {
		if rerr := os.Remove(targetDir); rerr != nil {
			return "", "", nil, rerr
		}
		mode, warnings, err = createSkillLinkOrCopy(sharedDir, targetDir)
		if err != nil {
			return "", "", warnings, err
		}
	}
	return mode, "updated", warnings, nil
}

// InspectSkillInstall 检查额外落点的实际形态。
//
// mode 为 symlink / copy / ""；valid 为 false 时 detail 说明原因（链接失效、
// 指向别处、副本漂移、不是目录或链接）。
func InspectSkillInstall(sharedDir, targetDir string) (mode string, valid bool, detail string) {
	info, err := lstatIfPresent(targetDir)
	if err != nil {
		return "", false, err.Error()
	}
	if info == nil {
		return "", false, "不存在"
	}
	if info.Mode()&os.ModeSymlink != 0 {
		ok, dangling := symlinkMatches(sharedDir, targetDir)
		if ok {
			return SkillsModeSymlink, true, ""
		}
		if dangling {
			return SkillsModeSymlink, false, "链接目标已失效"
		}
		return SkillsModeSymlink, false, "链接指向其它位置"
	}
	if info.IsDir() {
		valid, diff := compareSkillCopy(sharedDir, targetDir)
		if valid {
			return SkillsModeCopy, true, ""
		}
		return SkillsModeCopy, false, "副本漂移: " + strings.Join(diff, "; ")
	}
	return "", false, "不是目录或链接"
}

// RemoveSkillExtra 删除额外落点里的技能目录。
//
// 返回 removed（实际/计划删除的路径）、kept（有内容被保留，清单条目应保留）
// 与告警。
func RemoveSkillExtra(sharedDir, targetDir string, force, dryRun bool) (removed []string, kept bool, warnings []string, err error) {
	info, lerr := lstatIfPresent(targetDir)
	if lerr != nil {
		return nil, false, nil, lerr
	}
	if info == nil {
		return nil, false, nil, nil
	}

	if info.Mode()&os.ModeSymlink != 0 {
		ok, dangling := symlinkMatches(sharedDir, targetDir)
		if ok || dangling || force {
			if !dryRun {
				if rerr := os.Remove(targetDir); rerr != nil {
					return nil, false, nil, rerr
				}
			}
			return []string{targetDir}, false, nil, nil
		}
		return nil, true, []string{fmt.Sprintf("%s 是指向其它位置的链接，保留", targetDir)}, nil
	}

	if info.IsDir() {
		valid, diff := compareSkillCopy(sharedDir, targetDir)
		if valid || force {
			if !dryRun {
				if rerr := os.RemoveAll(targetDir); rerr != nil {
					return nil, false, nil, rerr
				}
			}
			return []string{targetDir}, false, nil, nil
		}

		// 副本漂移：只删与资产逐字节一致的文件，用户改过的保留。
		var removed []string
		var warnings []string
		for _, skill := range skillAssetFiles(filepath.Base(targetDir)) {
			abs := filepath.Join(targetDir, filepath.FromSlash(skill.Rel))
			fi, ferr := lstatIfPresent(abs)
			if ferr != nil {
				return nil, false, nil, ferr
			}
			if fi == nil || fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
				continue
			}
			raw, ferr := os.ReadFile(abs)
			if ferr != nil {
				return nil, false, nil, ferr
			}
			if ComputeHash(string(raw)) != ComputeHash(skill.Content) {
				warnings = append(warnings, fmt.Sprintf("%s 内容已被改动，保留", abs))
				continue
			}
			if !dryRun {
				if rerr := os.Remove(abs); rerr != nil {
					return removed, true, warnings, rerr
				}
			}
			removed = append(removed, abs)
		}
		if len(diff) > 0 {
			warnings = append(warnings, fmt.Sprintf("%s 副本与当前资产不一致（%s），改动过的文件已保留", targetDir, strings.Join(diff, "; ")))
		}
		if !dryRun {
			removeEmptyTree(targetDir)
		}
		kept = len(warnings) > 0
		return removed, kept, warnings, nil
	}

	if !force {
		return nil, true, []string{fmt.Sprintf("%s 不是目录或链接，保留；--force 才删除", targetDir)}, nil
	}
	if !dryRun {
		if rerr := os.Remove(targetDir); rerr != nil {
			return nil, false, nil, rerr
		}
	}
	return []string{targetDir}, false, nil, nil
}

// createSkillLinkOrCopy 优先建相对目录链接，失败回退复制。
func createSkillLinkOrCopy(sharedDir, targetDir string) (string, []string, error) {
	if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
		return "", nil, err
	}
	rel, rerr := filepath.Rel(filepath.Dir(targetDir), sharedDir)
	if rerr != nil {
		rel = sharedDir
	}
	symlinkErr := skillSymlink(rel, targetDir)
	if symlinkErr == nil {
		return SkillsModeSymlink, nil, nil
	}
	if err := copySkillTree(sharedDir, targetDir); err != nil {
		// 复制可能已经写了一半；留下半副本会让下一次 install 把它当成
		// 「已改动的副本」跳过，只有 --force 才能收敛。失败时清掉自己刚建的
		// 目录，下一次重跑仍走正常创建路径。
		_ = os.RemoveAll(targetDir)
		return "", nil, fmt.Errorf("创建目录链接失败（%v），复制回退也失败: %w", symlinkErr, err)
	}
	return SkillsModeCopy,
		[]string{fmt.Sprintf("%s: 创建目录链接失败，已回退复制（%v）", targetDir, symlinkErr)}, nil
}

// symlinkMatches 判断 target 是否指向 shared，同时报告链接是否悬空。
func symlinkMatches(sharedDir, targetDir string) (matches, dangling bool) {
	linked, err := os.Readlink(targetDir)
	if err != nil {
		return false, false
	}
	if !filepath.IsAbs(linked) {
		linked = filepath.Join(filepath.Dir(targetDir), linked)
	}
	if sameSkillsPath(linked, sharedDir) {
		// 路径相等还不够：共享目录本身可能已被删除，这时链接是悬空的。
		if _, serr := os.Stat(sharedDir); serr != nil {
			return false, true
		}
		return true, false
	}
	if resolved, rerr := filepath.EvalSymlinks(targetDir); rerr == nil {
		sharedResolved := sharedDir
		if s, serr := filepath.EvalSymlinks(sharedDir); serr == nil {
			sharedResolved = s
		}
		return sameSkillsPath(resolved, sharedResolved), false
	}
	// 链接解析失败：只有目标本身不存在才算悬空；其它错误保守按「指向别处」处理。
	if _, serr := os.Stat(targetDir); os.IsNotExist(serr) {
		return false, true
	}
	return false, false
}

func copySkillTree(sharedDir, targetDir string) error {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(sharedDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(sharedDir, p)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		dst := filepath.Join(targetDir, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		return WriteFileAtomic(dst, raw, 0o644)
	})
}

// compareSkillCopy 比对副本与权威资产；返回是否完全一致和差异列表。
func compareSkillCopy(sharedDir, targetDir string) (bool, []string) {
	var diff []string
	expected := map[string]bool{}
	err := filepath.WalkDir(sharedDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(sharedDir, p)
		if rerr != nil {
			return rerr
		}
		if rel == "." || d.IsDir() {
			return nil
		}
		rel = filepath.ToSlash(rel)
		expected[rel] = true
		dst := filepath.Join(targetDir, filepath.FromSlash(rel))
		info, lerr := lstatIfPresent(dst)
		if lerr != nil {
			return lerr
		}
		if info == nil {
			diff = append(diff, "缺 "+rel)
			return nil
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			diff = append(diff, rel+" 不是普通文件")
			return nil
		}
		srcRaw, serr := os.ReadFile(p)
		if serr != nil {
			return serr
		}
		dstRaw, derr := os.ReadFile(dst)
		if derr != nil {
			return derr
		}
		if ComputeHash(string(srcRaw)) != ComputeHash(string(dstRaw)) {
			diff = append(diff, "改 "+rel)
		}
		return nil
	})
	if err != nil {
		return false, []string{err.Error()}
	}
	_ = filepath.WalkDir(targetDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(targetDir, p)
		if rerr != nil || rel == "." || d.IsDir() {
			return nil
		}
		if !expected[filepath.ToSlash(rel)] {
			diff = append(diff, "多 "+filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(diff)
	return len(diff) == 0, diff
}

// removeEmptyTree 自下而上删除空目录，但不删 targetDir 之外的东西。
func removeEmptyTree(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			removeEmptyTree(filepath.Join(dir, e.Name()))
		}
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
		_ = os.Remove(dir)
	}
}

func skillAssetFiles(name string) []assets.SkillFile {
	var out []assets.SkillFile
	for _, s := range assets.Skills() {
		if s.Name == name {
			out = append(out, s)
		}
	}
	return out
}
