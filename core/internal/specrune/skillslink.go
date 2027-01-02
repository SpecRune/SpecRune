package specrune

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/specrune/assets"
)

// skillslink.go 负责 DSH 额外落点的目录链接与复制回退。
//
// 优先建目录链接：真实文件只有共享根一份，额外落点不会随版本漂移。Windows
// 无创建符号链接权限时（普通用户默认如此）回退为真实副本，并把 mode=copy
// 记进清单，doctor 据此报告。
//
// 链接失效（目标已不存在）可以安全重建：悬空链接本身没有数据可丢。指向别处
// 的链接默认保留，--force 才重建。
//
// 复制回退的副本会随共享根升级而落后，所以按文件逐个判定（见 refreshSkillCopy）：
// 仍等于清单逐文件基线的文件刷新到共享根当前内容，被用户改过的保留并点名，
// --force 才整目录重建。

const (
	// SkillsModeSymlink 表示额外落点是指向共享根的目录链接。
	SkillsModeSymlink = "symlink"
	// SkillsModeCopy 表示额外落点是真实副本（链接不可用时的回退）。
	SkillsModeCopy = "copy"
)

// skillSymlink 是 os.Symlink 的测试接缝：Windows 上无法稳定构造「有权限」的
// 环境，回退路径只能靠注入失败来覆盖。
var skillSymlink = os.Symlink

// skillExtraWriteFile 是副本文件写入的测试接缝，用来模拟「刷新到一半中断」。
var skillExtraWriteFile = disk.WriteFileAtomic

// SkillSharedSnapshot 是某个时点共享根的内容快照：键是相对共享根的 POSIX
// 路径，值是文件内容。
type SkillSharedSnapshot map[string]string

// SkillExtraResult 是一次额外落点安装的结果。
//
// Action 取值 created / updated / skipped。skipped 不代表失败——已存在的有效
// 链接、逐文件判定后无需写入的副本都是幂等命中。
type SkillExtraResult struct {
	Mode   string
	Action string
	// Files 是复制形态落点结束时的逐文件基线（路径相对技能目录）；链接形态
	// 为 nil。
	Files []SkillsManifestFile
	// Refreshed 是被刷新或补进副本的文件绝对路径；dry-run 下是计划。
	Refreshed []string
	// Kept 表示有文件因用户改动、删除或非普通文件而被保留。
	Kept bool
	// Warnings 是落点级的告警，自带完整路径。FileWarnings 是逐文件判定的
	// 说明，路径形如「技能名/文件」，由调用方加上落点前缀。
	Warnings     []string
	FileWarnings []string
}

// InstallSkillExtra 把共享技能目录放到额外落点。
//
// baseline 是该副本的清单逐文件基线（路径相对技能目录）。没有基线时（旧版
// CLI 写的清单）只认 snapshot——覆盖共享根之前读到的共享根内容——作一次性
// 证据：副本等于它才说明没被改过。snapshot 的键同样相对技能目录。
//
// 目标目录不存在就新建。被删的技能目录要不要重建不在这里判断：那是落点级
// 的事，见 installSkillsExtraRoot。
//
// pending 是本次还将写进共享根的内容（键相对技能目录），只在 dryRun 下
// 生效：计划要按写出后的共享根判定，否则「共享根和副本一起落后」会被读成
// 无事可做。
func InstallSkillExtra(sharedDir, targetDir string, baseline []SkillsManifestFile, snapshot, pending SkillSharedSnapshot, force, dryRun bool) (SkillExtraResult, error) {
	info, lerr := lstatIfPresent(targetDir)
	if lerr != nil {
		return SkillExtraResult{}, lerr
	}
	if info == nil {
		if dryRun {
			return SkillExtraResult{Mode: SkillsModeSymlink, Action: "created"}, nil
		}
		out, err := createSkillExtra(sharedDir, targetDir)
		out.Action = "created"
		return out, err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		ok, dangling := symlinkMatches(sharedDir, targetDir)
		if ok {
			return SkillExtraResult{Mode: SkillsModeSymlink, Action: "skipped"}, nil
		}
		// 悬空链接没有数据可丢，重建是安全的；这满足「链接失效可重建」。
		rebuild := dangling || force
		if !rebuild {
			return SkillExtraResult{Mode: SkillsModeSymlink, Action: "skipped",
				Warnings: []string{fmt.Sprintf("%s 是指向其它位置的链接，保留；--force 才重建", targetDir)}}, nil
		}
		if dryRun {
			return SkillExtraResult{Mode: SkillsModeSymlink, Action: "updated"}, nil
		}
		if rerr := os.Remove(targetDir); rerr != nil {
			return SkillExtraResult{Mode: SkillsModeSymlink}, rerr
		}
		out, err := createSkillExtra(sharedDir, targetDir)
		out.Action = "updated"
		return out, err
	}

	if info.IsDir() {
		if force {
			if dryRun {
				return SkillExtraResult{Mode: SkillsModeSymlink, Action: "updated"}, nil
			}
			if rerr := os.RemoveAll(targetDir); rerr != nil {
				return SkillExtraResult{Mode: SkillsModeCopy}, rerr
			}
			out, err := createSkillExtra(sharedDir, targetDir)
			out.Action = "updated"
			return out, err
		}
		return refreshSkillCopy(sharedDir, targetDir, baseline, snapshot, pending, dryRun)
	}

	if !force {
		return SkillExtraResult{Action: "skipped",
			Warnings: []string{fmt.Sprintf("%s 不是目录或链接，保留；--force 才覆盖", targetDir)}}, nil
	}
	if !dryRun {
		if rerr := os.Remove(targetDir); rerr != nil {
			return SkillExtraResult{}, rerr
		}
		out, err := createSkillExtra(sharedDir, targetDir)
		out.Action = "updated"
		return out, err
	}
	return SkillExtraResult{Mode: SkillsModeSymlink, Action: "updated"}, nil
}

// createSkillExtra 建链接或复制整棵技能目录，并为复制形态带回逐文件基线。
func createSkillExtra(sharedDir, targetDir string) (SkillExtraResult, error) {
	mode, warnings, err := createSkillLinkOrCopy(sharedDir, targetDir)
	if err != nil {
		return SkillExtraResult{Warnings: warnings}, err
	}
	out := SkillExtraResult{Mode: mode, Warnings: warnings}
	if mode == SkillsModeCopy {
		if out.Files, err = skillCopyBaseline(sharedDir); err != nil {
			return out, err
		}
	}
	return out, nil
}

// skillCopyBaseline 把共享技能目录的当前内容记成复制形态的逐文件基线。
func skillCopyBaseline(sharedDir string) ([]SkillsManifestFile, error) {
	tree, err := readSkillTree(sharedDir)
	if err != nil {
		return nil, err
	}
	files := make([]SkillsManifestFile, 0, len(tree))
	for _, rel := range slices.Sorted(maps.Keys(tree)) {
		files = append(files, SkillsManifestFile{Path: rel, SHA256: tree[rel].hash})
	}
	return files, nil
}

type skillFile struct {
	content string
	hash    string
}

// readSkillTree 读取一个技能目录下的全部普通文件。目录不存在按空处理；
// 符号链接不跟随，记为非普通文件条目（content 为空）。
func readSkillTree(dir string) (map[string]skillFile, error) {
	tree := map[string]skillFile{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir && errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			tree[rel] = skillFile{}
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		tree[rel] = skillFile{content: string(raw), hash: ComputeHash(string(raw))}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tree, nil
}

// SnapshotSkillShared 给共享根里受管技能目录的当前内容拍快照。
//
// 共享根被覆盖之前读到的内容是旧清单（没有逐文件基线）判断「副本没被改
// 过」的唯一证据，所以 update / install 都必须在写共享根之前调用它。
func SnapshotSkillShared(sharedRoot string) (SkillSharedSnapshot, error) {
	out := SkillSharedSnapshot{}
	for _, name := range assetSkillNames() {
		tree, err := readSkillTree(filepath.Join(sharedRoot, name))
		if err != nil {
			return nil, err
		}
		for rel, f := range tree {
			if f.hash == "" {
				continue
			}
			out[name+"/"+rel] = f.content
		}
	}
	return out, nil
}

func assetSkillNames() []string {
	var names []string
	seen := map[string]bool{}
	for _, s := range assets.Skills() {
		if !seen[s.Name] {
			seen[s.Name] = true
			names = append(names, s.Name)
		}
	}
	return names
}

// refreshSkillCopy 按文件逐个把复制形态的副本对齐到共享根当前内容。
//
// 判定表（req:skills-commands#skills-command-contract）：
//
//   - 副本 == 共享根当前内容：已对齐，只补基线；
//   - 副本 == 逐文件基线（或没有基线时等于覆盖前的共享根内容）：没被改
//     过，只是落后，刷新；
//   - 不存在，共享根有、基线里没有：本次新增，补进；
//   - 不存在，基线里有：用户删的，不补回；
//   - 基线里有、共享根已不含：上游停分发，不删，保留并告警；
//   - 共享根与基线都没有：用户新增，不动（循环不遍历它）；
//   - 其它：用户改动、非普通文件或拿不到证据，保留并点名，--force 才重建。
//
// 每个文件原子写入，不整目录重建：中断后重跑时已刷新的文件落进第一行，
// 没刷新的仍在第二行，结果收敛。
//
// pending 覆盖掉 sharedDir 里本次还将写出的文件（只在 dryRun 下传入，见
// InstallSkillExtra）。
func refreshSkillCopy(sharedDir, targetDir string, baseline []SkillsManifestFile, snapshot, pending SkillSharedSnapshot, dryRun bool) (SkillExtraResult, error) {
	shared, err := readSkillTree(sharedDir)
	if err != nil {
		return SkillExtraResult{}, err
	}
	// pending 只在 dryRun 下生效：非 dry-run 时共享根已经落盘，读磁盘就是最新。
	if dryRun {
		for rel, content := range pending {
			shared[rel] = skillFile{content: content, hash: ComputeHash(content)}
		}
	}
	base := map[string]string{}
	for _, f := range baseline {
		base[toPosixPath(f.Path)] = f.SHA256
	}
	hasBaseline := len(base) > 0
	name := filepath.Base(targetDir)

	out := SkillExtraResult{Mode: SkillsModeCopy, Action: "skipped"}
	recorded := func(rel, hash string) {
		out.Files = append(out.Files, SkillsManifestFile{Path: rel, SHA256: hash})
	}
	note := func(rel, what string) {
		out.Kept = true
		out.FileWarnings = append(out.FileWarnings, name+"/"+rel+" "+what)
	}
	// keep 用于文件没被写成的情形：基线保持原样，下次仍认得出它只是落后。
	keep := func(rel string) {
		switch {
		case base[rel] != "":
			recorded(rel, base[rel])
		case snapshotHas(snapshot, rel):
			recorded(rel, ComputeHash(snapshot[rel]))
		}
	}
	refresh := func(rel, abs, cur string, want skillFile) error {
		if cur != want.hash {
			link, err := symlinkInSkillCopy(targetDir, rel)
			if err != nil {
				return err
			}
			if link != "" {
				note(rel, "的上级目录 "+filepath.Base(link)+" 是符号链接，不写入；skills install --force 才重建")
				keep(rel)
				return nil
			}
			if dryRun {
				out.Refreshed = append(out.Refreshed, abs)
			} else {
				if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
					return err
				}
				if err := skillExtraWriteFile(abs, []byte(want.content), 0o644); err != nil {
					return err
				}
				out.Refreshed = append(out.Refreshed, abs)
			}
		}
		recorded(rel, want.hash)
		return nil
	}

	for _, rel := range slices.Sorted(maps.Keys(shared)) {
		want := shared[rel]
		abs := filepath.Join(targetDir, filepath.FromSlash(rel))
		cur, state, err := skillCopyFileState(abs)
		if err != nil {
			return out, err
		}
		switch {
		case want.hash == "":
			note(rel, "在共享根里不是普通文件，未同步；skills install --force 才重建")
			if base[rel] != "" {
				recorded(rel, base[rel])
			}
		case state == skillFileMissing && hasBaseline && base[rel] != "":
			note(rel, "已被删除，未补回；skills install --force 才重建")
			recorded(rel, base[rel])
		case state == skillFileRegular && cur == want.hash:
			if err := refresh(rel, abs, cur, want); err != nil {
				return out, err
			}
		case state == skillFileMissing:
			if err := refresh(rel, abs, "", want); err != nil {
				return out, err
			}
		case state != skillFileRegular:
			note(rel, "不是普通文件，保留；skills install --force 才覆盖")
			if base[rel] != "" {
				recorded(rel, base[rel])
			}
		case base[rel] != "" && cur == base[rel]:
			if err := refresh(rel, abs, cur, want); err != nil {
				return out, err
			}
		case !hasBaseline && snapshotHas(snapshot, rel) && cur == ComputeHash(snapshot[rel]):
			if err := refresh(rel, abs, cur, want); err != nil {
				return out, err
			}
		case !hasBaseline && !snapshotHas(snapshot, rel):
			note(rel, "无法确认是否被改动（清单没有逐文件基线，也拿不到覆盖前的共享根内容），保留；skills install --force 才重建")
		default:
			note(rel, "已被改动，保留；skills install --force 才重建")
			keep(rel)
		}
	}

	// 共享根已不再包含的文件不删：那是用户可见的内容，删不删由用户决定。
	gone := map[string]string{}
	maps.Copy(gone, base)
	if !hasBaseline {
		for rel, content := range snapshot {
			gone[rel] = ComputeHash(content)
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(gone)) {
		if _, ok := shared[rel]; ok {
			continue
		}
		abs := filepath.Join(targetDir, filepath.FromSlash(rel))
		_, state, err := skillCopyFileState(abs)
		if err != nil {
			return out, err
		}
		if state == skillFileMissing {
			continue
		}
		recorded(rel, gone[rel])
		note(rel, "在共享根里已不存在，副本保留；确认不再需要后可手工删除")
	}

	if len(out.Refreshed) > 0 {
		out.Action = "updated"
	}
	return out, nil
}

// snapshotHas 报告快照里有没有这个文件。按存在性而不是内容判断：
// 空文件的内容是空串，也是「覆盖前共享根里就有它」的证据。
func snapshotHas(snapshot SkillSharedSnapshot, rel string) bool {
	_, ok := snapshot[rel]
	return ok
}

type skillFileState int

const (
	skillFileMissing skillFileState = iota
	skillFileRegular
	skillFileOther
)

// skillCopyFileState 返回副本文件的内容哈希与形态。
func skillCopyFileState(abs string) (string, skillFileState, error) {
	info, err := lstatIfPresent(abs)
	if err != nil {
		return "", skillFileMissing, err
	}
	if info == nil {
		return "", skillFileMissing, nil
	}
	if !info.Mode().IsRegular() {
		return "", skillFileOther, nil
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return "", skillFileRegular, err
	}
	return ComputeHash(string(raw)), skillFileRegular, nil
}

// symlinkInSkillCopy 返回副本里 rel 的各级上级目录中第一个符号链接的路径，
// 没有则返回空串。写入不穿过符号链接：链接另一头不归本工具管。
func symlinkInSkillCopy(targetDir, rel string) (string, error) {
	current := targetDir
	segments := strings.Split(rel, "/")
	for _, seg := range segments[:len(segments)-1] {
		current = filepath.Join(current, seg)
		info, err := lstatIfPresent(current)
		if err != nil {
			return "", err
		}
		if info != nil && info.Mode()&os.ModeSymlink != 0 {
			return current, nil
		}
	}
	return "", nil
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

// InspectSkillInstallWithBaseline 在 InspectSkillInstall 之上区分复制形态副本
// 的两种不一致。behind 为 true 表示差异全部是刷新得动的落后：文件仍等于
// 清单逐文件基线、只是共享根升级了，或共享根新增了基线里没有的文件；此时
// 给出刷新出路。其余是对不上基线的漂移——没有基线时一律按漂移，证明不了
// 没被改过，就不能说它只是落后。两者并存时 behind 为 false，detail 分开点名。
func InspectSkillInstallWithBaseline(sharedDir, targetDir string, baseline []SkillsManifestFile) (mode string, valid, behind bool, detail string) {
	mode, valid, detail = InspectSkillInstall(sharedDir, targetDir)
	if valid || mode != SkillsModeCopy {
		return mode, valid, false, detail
	}
	base := map[string]string{}
	for _, f := range baseline {
		base[toPosixPath(f.Path)] = f.SHA256
	}
	_, diff := compareSkillCopy(sharedDir, targetDir)
	var lagging, drifting []string
	for _, d := range diff {
		if rel, ok := strings.CutPrefix(d, "改 "); ok && base[rel] != "" {
			cur, state, err := skillCopyFileState(filepath.Join(targetDir, filepath.FromSlash(rel)))
			if err == nil && state == skillFileRegular && cur == base[rel] {
				lagging = append(lagging, d)
				continue
			}
		} else if rel, ok := strings.CutPrefix(d, "缺 "); ok && base[rel] == "" {
			// 共享根新增、基线里没有的文件：补进就是了，副本本身没被改。
			lagging = append(lagging, d)
			continue
		}
		drifting = append(drifting, d)
	}
	switch {
	case len(lagging) == 0:
		return mode, false, false, detail
	case len(drifting) == 0:
		return mode, false, true, fmt.Sprintf("落后于共享根（%s；运行 specrune update 或 specrune skills install 刷新）",
			strings.Join(lagging, "; "))
	}
	return mode, false, false, fmt.Sprintf("副本漂移: %s；另有落后于共享根的文件（%s），update 只刷新落后部分",
		strings.Join(drifting, "; "), strings.Join(lagging, "; "))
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
		return disk.WriteFileAtomic(dst, raw, 0o644)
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
