package install

// migrationapply.go 是 `specrune update` 的迁移面：迁移分类、安全删除判定、

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// ClassifiedMigrations 是迁移分类。
type ClassifiedMigrations struct {
	// Auto 可以安全自动执行。
	Auto []MigrationItem
	// Confirm 需要用户确认（文件被改过）。
	Confirm []MigrationItem
	// DropSource 目标已存在且源是可安全丢弃的旧副本：只删源，不碰目标。
	DropSource []MigrationItem
	// Conflict 源与目标都存在且目标含用户内容。
	Conflict []MigrationItem
	// Skip 找不到、受保护、或不是本工具创建的。
	Skip []MigrationItem
}

// MigrationAction 是用户对单条确认迁移的选择。
type MigrationAction string

const (
	// MigrationActionBackupRename 先留一份 .backup 再执行（默认、最安全）。
	MigrationActionBackupRename MigrationAction = "backup-rename"
	// MigrationActionProceed 直接执行。
	MigrationActionProceed MigrationAction = "proceed"
	// MigrationActionSkip 跳过。
	MigrationActionSkip MigrationAction = "skip"
)

// MigrationResult 是迁移执行计数。
type MigrationResult struct {
	Renamed   int
	Deleted   int
	Dropped   int
	Skipped   int
	Conflicts int
}

// ClassifyMigrations 按磁盘状态给迁移分类。
func ClassifyMigrations(migrations []MigrationItem, cwd string, hashes TemplateHashes, templates map[string]string) *ClassifiedMigrations {
	result := &ClassifiedMigrations{}
	for _, item := range migrations {
		if item.Type == MigrationSafeFileDelete {
			continue // 单独处理
		}
		// 永不从受保护路径迁出——那是用户数据。
		if IsProtectedPath(item.From) {
			result.Skip = append(result.Skip, item)
			continue
		}
		// rename / rename-dir 允许迁入受保护路径（历史上确有重命名到
		// workspace 的迁移），其它类型不允许。
		if item.To != "" && IsProtectedPath(item.To) &&
			item.Type != MigrationRename && item.Type != MigrationRenameDir {
			result.Skip = append(result.Skip, item)
			continue
		}

		oldAbs := filepath.Join(cwd, filepath.FromSlash(item.From))
		oldInfo, err := LstatIfPresent(oldAbs)
		if err != nil || oldInfo == nil {
			result.Skip = append(result.Skip, item)
			continue
		}

		switch item.Type {
		case MigrationRename:
			newInfo, _ := LstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.To)))
			if newInfo != nil {
				// 文件级迁移的源必须是普通文件。目录会让 IsTemplateModified 的
				// ReadFile 失败并被当成「未改动」，随后 DropSource 的 RemoveAll
				// 会连目录里的用户内容一起删掉。特殊文件同样没有可验证的内容。
				if !oldInfo.Mode().IsRegular() {
					result.Conflict = append(result.Conflict, item)
					continue
				}
				// 目标存在时不再搬源覆盖目标：源是未改动的旧副本就只清掉源。
				// 受管目标（.agents / .specrune）要求内容等于当前模板，防止把
				// 用户改过的目标当成模板升级；历史宿主根（.opencode / .pi）的命令与
				// agent 文件已不由 CLI 分发，模板集合里没有
				// 它们，无法判定「改没改」——DropSource 本来就不碰目标，按外部
				// 文件保留即可。
				targetSafe := !IsManagedPath(item.To) || fileSafeToReplace(cwd, item.To, templates)
				if targetSafe && fileSourceSafeToDrop(cwd, item.From, hashes) {
					result.DropSource = append(result.DropSource, item)
				} else {
					result.Conflict = append(result.Conflict, item)
				}
				continue
			}
			if IsTemplateModified(cwd, item.From, hashes) {
				result.Confirm = append(result.Confirm, item)
			} else {
				result.Auto = append(result.Auto, item)
			}

		case MigrationRenameDir:
			newInfo, _ := LstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.To)))
			if newInfo != nil {
				// DropSource 只删源、不碰目标，所以源必须证明可安全丢弃；目标侧
				// 只要不是受管路径（.pi 等历史宿主根），本工具本就无权
				// 判定其内容，保留即可。受管目标（.agents/skills）要求内容等于
				// 当前模板或清单记过且未改动，否则留给用户合并。
				targetSafe := !IsManagedPath(item.To) ||
					dirMatchesCurrentTemplates(cwd, item.To, templates) ||
					dirSafeToReplace(cwd, item.To, hashes, templates)
				if targetSafe && dirSafeToReplace(cwd, item.From, hashes, templates) {
					result.DropSource = append(result.DropSource, item)
				} else {
					result.Conflict = append(result.Conflict, item)
				}
				continue
			}
			// 目标不存在时，只有清单里记过这个目录下的文件，才说明目录是我们建的；
			// 否则它可能是用户自己的同名目录，搬走等于从编辑器底下抽走配置。
			if dirHasManifestEntries(item.From, hashes) {
				result.Auto = append(result.Auto, item)
			} else {
				result.Skip = append(result.Skip, item)
			}

		case MigrationDelete:
			if IsTemplateModified(cwd, item.From, hashes) {
				result.Confirm = append(result.Confirm, item)
			} else {
				result.Auto = append(result.Auto, item)
			}
		}
	}
	return result
}

func dirHasManifestEntries(dirRelativePath string, hashes TemplateHashes) bool {
	prefix := strings.TrimSuffix(dirRelativePath, "/") + "/"
	for key := range hashes {
		if key == dirRelativePath || strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// fileSourceSafeToDrop 判断文件级迁移的源是否可安全丢弃：内容必须读得到，且清单
// 记过同一份内容。不能直接用 IsTemplateModified：它在 ReadFile 失败时返回 false
// （不是「已改动」），而这里的结论会被 os.RemoveAll 消费——一个读不到内容的
// 用户文件（权限、占用）会被当成未改动的旧副本删掉。
func fileSourceSafeToDrop(cwd, relativePath string, hashes TemplateHashes) bool {
	abs := filepath.Join(cwd, filepath.FromSlash(relativePath))
	raw, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	posixKey := toPosixPath(relativePath)
	stored := hashes[posixKey]
	if stored == "" {
		stored = hashes[relativePath]
	}
	return stored != "" && ComputeHash(string(raw)) == stored
}

func fileSafeToReplace(cwd, relativePath string, templates map[string]string) bool {
	abs := filepath.Join(cwd, filepath.FromSlash(relativePath))
	if info, err := LstatIfPresent(abs); err != nil || info == nil {
		return true
	}
	template, ok := templates[relativePath]
	if !ok {
		return false
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	return string(raw) == template
}

// dirSafeToReplace 判断一个目录里是否只有未改动的模板文件。
//
// 这个结论会被 os.RemoveAll 直接消费，所以判据不能套用备份排除清单：备份可以跳过
// `.backup-` / node_modules 这类目录与符号链接，删除不会——跳过审计的条目同样会被
// 一并删掉。有这类条目时一律按「不安全」处理。
func dirSafeToReplace(cwd, dirRelativePath string, hashes TemplateHashes, templates map[string]string) bool {
	abs := filepath.Join(cwd, filepath.FromSlash(dirRelativePath))
	info, err := LstatIfPresent(abs)
	if err != nil || info == nil {
		return true
	}
	if info.IsDir() && dirHasUnscannedEntries(abs, cwd) {
		return false
	}
	for _, full := range collectBackupFiles(abs, cwd) {
		rel, err := filepath.Rel(cwd, full)
		if err != nil {
			return false
		}
		posix := toPosixPath(rel)
		if template, ok := templates[posix]; ok {
			raw, err := os.ReadFile(full)
			if err == nil && string(raw) == template {
				continue
			}
		}
		if fileSourceSafeToDrop(cwd, posix, hashes) {
			continue
		}
		return false
	}
	return true
}

// dirHasUnscannedEntries 报告目录里是否存在备份扫描会静默跳过、而 RemoveAll 会一并
// 带走的条目：符号链接 / 特殊文件，以及命中 BackupExcludePatterns 的子目录。
func dirHasUnscannedEntries(root, cwd string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return true
	}
	for _, e := range entries {
		full := filepath.Join(root, e.Name())
		if e.IsDir() {
			rel, rerr := filepath.Rel(cwd, full)
			if rerr != nil || ShouldExcludeFromBackup(rel) {
				return true
			}
			if dirHasUnscannedEntries(full, cwd) {
				return true
			}
			continue
		}
		if !e.Type().IsRegular() {
			return true
		}
	}
	return false
}

// SortMigrationsForExecution 排执行顺序：rename-dir 深的先，且整体先于文件级。
// 顺序错了会静默丢东西：先做文件级 rename 再搬目录，那个文件已经不在源目录里了。
func SortMigrationsForExecution(migrations []MigrationItem) []MigrationItem {
	out := append([]MigrationItem(nil), migrations...)
	depth := func(m MigrationItem) int { return strings.Count(m.From, "/") }
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		aDir := a.Type == MigrationRenameDir
		bDir := b.Type == MigrationRenameDir
		switch {
		case aDir && bDir:
			// 深的先：先搬子目录，父目录才可能变空、才能被搬。
			return depth(a) > depth(b)
		case aDir:
			// 目录级先于文件级。
			return true
		default:
			return false
		}
	})
	return out
}

// SafeFileDelete 是一项 safe-file-delete 的分类结果。
type SafeFileDelete struct {
	Item   MigrationItem
	Action string // delete | skip-missing | skip-modified | skip-protected | skip-update-skip
}

// ClassifySafeFileDeletes 给 safe-file-delete 分类。
//
// 安全性完全由哈希白名单保证：内容必须逐字节命中某个已知的历史模板值，才允许
// 删除。用户改过的文件哈希必然不同，于是自动留下。它的安全也因此不依赖任何
// 开关——靠「记得加开关」来保证安全，等于没有保证。
func ClassifySafeFileDeletes(migrations []MigrationItem, cwd string, skipPaths []string, currentTemplatePaths map[string]bool, bypassUpdateSkip bool) []SafeFileDelete {
	var out []SafeFileDelete
	for _, item := range migrations {
		if item.Type != MigrationSafeFileDelete {
			continue
		}
		// 当前模板仍然拥有这个路径时不删：历史迁移是永久加载的，而某个后续
		// 版本可能有意恢复了这条路径。
		if currentTemplatePaths[item.From] {
			continue
		}
		abs := filepath.Join(cwd, filepath.FromSlash(item.From))

		info, err := LstatIfPresent(abs)
		if err != nil || info == nil {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-missing"})
			continue
		}
		if IsProtectedPath(item.From) {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-protected"})
			continue
		}
		if !bypassUpdateSkip && pathSkipped(item.From, skipPaths) {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-update-skip"})
			continue
		}
		if len(item.AllowedHashes) == 0 {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-modified"})
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-missing"})
			continue
		}
		hash := ComputeHash(string(raw))
		matched := slices.Contains(item.AllowedHashes, hash)
		if matched {
			out = append(out, SafeFileDelete{Item: item, Action: "delete"})
		} else {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-modified"})
		}
	}
	return out
}

// ExecuteSafeFileDeletes 执行安全删除，返回删除数量。
func ExecuteSafeFileDeletes(classified []SafeFileDelete, cwd string) int {
	deleted := 0
	for _, c := range classified {
		if c.Action != "delete" {
			continue
		}
		abs := filepath.Join(cwd, filepath.FromSlash(c.Item.From))
		if err := os.Remove(abs); err != nil {
			// 分类与执行之间文件可能已经被删掉；不因此中断整条 update。
			continue
		}
		_ = RemoveHash(cwd, c.Item.From)
		CleanupEmptyDirs(cwd, path.Dir(c.Item.From))
		deleted++
	}
	return deleted
}

// renameDirRewrite 记录一次已执行的 rename-dir 搬迁，供后续迁移项重写路径。
// from / to 都是带结尾 `/` 的目录前缀。
type renameDirRewrite struct {
	from string
	to   string
}

func dirPrefix(relativeDir string) string {
	return strings.TrimSuffix(relativeDir, "/") + "/"
}

// rewriteMigrationPath 按已执行的 rename-dir 依次重写路径前缀。
//
// 必须**依次**应用而不是取第一条命中：A→B→C 的链式搬迁里，原本位于 A 下的项先被
// 改写成 B/...，再被改写成 C/...；只应用一条会把它指向一个已经被搬走的中间路径。
func rewriteMigrationPath(p string, rewrites []renameDirRewrite) string {
	for _, rw := range rewrites {
		if after, ok := strings.CutPrefix(p, rw.from); ok {
			p = rw.to + after
		}
	}
	return p
}

// remapMigrationItem 对迁移项的 From / To 应用已执行的 rename-dir 前缀重写。
// 重写只对后续项生效，已执行项保持原样。
func remapMigrationItem(item MigrationItem, rewrites []renameDirRewrite) MigrationItem {
	if len(rewrites) == 0 {
		return item
	}
	item.From = rewriteMigrationPath(item.From, rewrites)
	if item.To != "" {
		item.To = rewriteMigrationPath(item.To, rewrites)
	}
	return item
}

// 执行前的存在性检查不是可有可无的防御：同一批里祖先 rename-dir 先把源目录搬走，
// 后代项再按旧路径执行就会 ENOENT 并中断整条 update；「删源保目标」分支也会让
// 后代项失效。两种情况都必须按跳过处理。
func migrationSourceExists(cwd, relativePath string) (bool, error) {
	info, err := LstatIfPresent(filepath.Join(cwd, filepath.FromSlash(relativePath)))
	if err != nil {
		return false, err
	}
	return info != nil, nil
}

// ExecuteMigrations 执行已分类的迁移。confirm 项由 resolve 决定；resolve 为 nil 时一律
// 跳过（引擎本身不做交互）。
//
// rename-dir 成功后把「旧前缀 → 新前缀」记进重写列表：同一批里祖先目录先搬走，
// 后代项仍按旧路径执行会 ENOENT 中断 update，按执行顺序重写后指向新根。
func ExecuteMigrations(classified *ClassifiedMigrations, cwd string, templates map[string]string,
	resolve func(MigrationItem) MigrationAction) (MigrationResult, error) {

	result := MigrationResult{Conflicts: len(classified.Conflict)}

	var rewrites []renameDirRewrite

	// DropSource 先处理：只删源（文件或目录）与源前缀下的清单键，目标内容一个字不动。
	// 放在 rename-dir 之前，源仍在原路径上，不需要参与后续的前缀重写。
	for _, item := range classified.DropSource {
		exists, err := migrationSourceExists(cwd, item.From)
		if err != nil {
			return result, err
		}
		if !exists {
			result.Skipped++
			continue
		}
		if err := dropMigrationSource(cwd, item); err != nil {
			return result, err
		}
		result.Dropped++
	}

	for _, item := range SortMigrationsForExecution(classified.Auto) {
		item = remapMigrationItem(item, rewrites)
		exists, err := migrationSourceExists(cwd, item.From)
		if err != nil {
			return result, err
		}
		if !exists {
			result.Skipped++
			continue
		}
		switch item.Type {
		case MigrationRename:
			if err := applyRename(cwd, item, MigrationActionProceed); err != nil {
				return result, err
			}
			result.Renamed++
		case MigrationRenameDir:
			moved, err := applyRenameDir(cwd, item, templates)
			if err != nil {
				return result, err
			}
			if moved {
				rewrites = append(rewrites, renameDirRewrite{
					from: dirPrefix(item.From),
					to:   dirPrefix(item.To),
				})
			}
			result.Renamed++
		case MigrationDelete:
			if err := applyDelete(cwd, item, MigrationActionProceed); err != nil {
				return result, err
			}
			result.Deleted++
		}
	}

	for _, item := range classified.Confirm {
		item = remapMigrationItem(item, rewrites)
		exists, err := migrationSourceExists(cwd, item.From)
		if err != nil {
			return result, err
		}
		if !exists {
			result.Skipped++
			continue
		}
		action := MigrationActionSkip
		if resolve != nil {
			action = resolve(item)
		}
		if action == MigrationActionSkip {
			result.Skipped++
			continue
		}
		switch item.Type {
		case MigrationRename:
			if err := applyRename(cwd, item, action); err != nil {
				return result, err
			}
			result.Renamed++
		case MigrationDelete:
			if err := applyDelete(cwd, item, action); err != nil {
				return result, err
			}
			result.Deleted++
		}
	}

	result.Skipped += len(classified.Skip)
	return result, nil
}

func applyRename(cwd string, item MigrationItem, action MigrationAction) error {
	oldPath := filepath.Join(cwd, filepath.FromSlash(item.From))
	newPath := filepath.Join(cwd, filepath.FromSlash(item.To))
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return err
	}
	if action == MigrationActionBackupRename {
		raw, err := os.ReadFile(oldPath)
		if err != nil {
			return err
		}
		// 就地留一份 .backup：用户要拿自己改过的地方和模板对照时，比翻 .specrune/.backup-*/ 方便。
		if err := os.WriteFile(newPath+".backup", raw, 0o644); err != nil {
			return err
		}
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	if err := RenameHash(cwd, item.From, item.To); err != nil {
		return err
	}
	if strings.HasSuffix(item.To, ".sh") || strings.HasSuffix(item.To, ".py") {
		_ = os.Chmod(newPath, 0o755)
	}
	CleanupEmptyDirs(cwd, path.Dir(item.From))
	return nil
}

// applyRenameDir 搬整个目录，返回 moved 表示源是否真的被搬到了目标。
//
// 「目标已持有当前模板 → 删源保目标」分支返回 false：源已删除，没有新的根可供
// 后续项重映射；走搬目录分支返回 true，调用方据此追加前缀重写。
func applyRenameDir(cwd string, item MigrationItem, templates map[string]string) (bool, error) {
	oldPath := filepath.Join(cwd, filepath.FromSlash(item.From))
	newPath := filepath.Join(cwd, filepath.FromSlash(item.To))
	oldPrefix := dirPrefix(item.From)
	newPrefix := dirPrefix(item.To)

	if info, _ := LstatIfPresent(newPath); info != nil {
		// 目标已持有当前版本的规范内容时，把源搬进去是覆盖好内容。删源必须再加一道闸：
		// 只有源可安全丢弃（每个文件逐字节等于模板、或在清单里记过且未被改动）时才删。
		// 分类阶段只检查了目标（dirSafeToReplace(To)），够不着源这一侧。
		//
		// 清单里一条源条目都没有时（清单丢失、极旧安装）不删：无从证明源是未改动的旧
		// 渲染副本，静默删除可能丢用户内容。退回保守路径把源搬进目标，后续 update 会以
		// Conflict 显式提示。目标已存在时分类不要求源有清单条目，该分支可达。
		hashes := LoadHashes(cwd)
		if dirMatchesCurrentTemplates(cwd, item.To, templates) &&
			dirSafeToReplace(cwd, item.From, hashes, templates) {
			if err := os.RemoveAll(oldPath); err != nil {
				return false, err
			}
			for k := range hashes {
				if strings.HasPrefix(k, oldPrefix) {
					delete(hashes, k)
				}
			}
			return false, SaveHashes(cwd, hashes)
		}
		if err := os.RemoveAll(newPath); err != nil {
			return false, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return false, err
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return false, err
	}

	hashes := LoadHashes(cwd)
	updated := TemplateHashes{}
	for k, v := range hashes {
		switch {
		case strings.HasPrefix(k, oldPrefix):
			updated[newPrefix+strings.TrimPrefix(k, oldPrefix)] = v
		case strings.HasPrefix(k, newPrefix):
			// 被覆盖掉的目标的旧条目不要留，它会被源的重命名条目取代。
			continue
		default:
			updated[k] = v
		}
	}
	return true, SaveHashes(cwd, updated)
}

// templates 为 nil 时表示「没有可用模板集」，返回 false 走保守路径（搬目录）。
func dirMatchesCurrentTemplates(cwd, dirRelativePath string, templates map[string]string) bool {
	if templates == nil {
		return false
	}
	abs := filepath.Join(cwd, filepath.FromSlash(dirRelativePath))
	if info, err := LstatIfPresent(abs); err != nil || info == nil {
		return false
	}
	files := collectBackupFiles(abs, cwd)
	if len(files) == 0 {
		return false
	}
	for _, full := range files {
		rel, err := filepath.Rel(cwd, full)
		if err != nil {
			return false
		}
		posix := toPosixPath(rel)
		template, ok := templates[posix]
		if !ok {
			return false
		}
		raw, err := os.ReadFile(full)
		if err != nil || string(raw) != template {
			return false
		}
	}
	return true
}

func applyDelete(cwd string, item MigrationItem, action MigrationAction) error {
	target := filepath.Join(cwd, filepath.FromSlash(item.From))
	if action == MigrationActionBackupRename {
		raw, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target+".backup", raw, 0o644); err != nil {
			return err
		}
	}
	if err := os.Remove(target); err != nil {
		return err
	}
	if err := RemoveHash(cwd, item.From); err != nil {
		return err
	}
	CleanupEmptyDirs(cwd, path.Dir(item.From))
	return nil
}

// dropMigrationSource 清理「目标已存在」时留下的旧副本：源文件或目录连同清单里
// 源前缀下的键一起移除，目标内容不碰。安全前提已由分类阶段证明——只有源未改动
// 才会进入 DropSource。
func dropMigrationSource(cwd string, item MigrationItem) error {
	abs := filepath.Join(cwd, filepath.FromSlash(item.From))
	if err := os.RemoveAll(abs); err != nil {
		return err
	}
	if err := removeManifestKeysUnder(cwd, item.From); err != nil {
		return err
	}
	CleanupEmptyDirs(cwd, path.Dir(item.From))
	return nil
}

// 目录按前缀匹配（与 pendingMigrationManifestRoots 同一放宽尺度），文件走精确匹配。
func removeManifestKeysUnder(cwd, relativePath string) error {
	hashes := LoadHashes(cwd)
	prefix := dirPrefix(relativePath)
	changed := false
	for key := range hashes {
		if key == relativePath || strings.HasPrefix(key, prefix) {
			delete(hashes, key)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return SaveHashes(cwd, hashes)
}

// MigrationsForVersion 取出「从 from 升到 to」之间引入的迁移。
//
// 判据是迁移自身的 Version 落在 (from, to] 区间内：一条已执行过的迁移再次执行会失败
// （源已经不在了），而失败会中断整条 update。
func MigrationsForVersion(from, to string) []MigrationItem {
	if from == "unknown" {
		return nil
	}
	var out []MigrationItem
	for _, item := range AllMigrations() {
		// safe-file-delete 刻意排除在版本区间之外（req:cli-commands#delete-contract）：它由
		// ClassifySafeFileDeletes 直接读 AllMigrations() 全量判定——幂等、哈希受控、不参与
		// 版本区间迁移，「升到哪个版本才生效」对它没有意义，ClassifyMigrations 也不处理它。
		//
		// 混进来会让空升级打印「分析迁移」的噪声，也会让「这个区间有没有迁移」的判断
		// 把纯清理升级误读成需要迁移的升级。
		if item.Type == MigrationSafeFileDelete {
			continue
		}
		if CompareVersions(item.Version, from) <= 0 {
			continue
		}
		if CompareVersions(item.Version, to) > 0 {
			continue
		}
		out = append(out, item)
	}
	return out
}

// CollectOrphanedMigrations 找出「源还在」的历史迁移：版本号已更新（或版本未知）而迁移
// 没跑完的项目，按版本算已不需要这条迁移，可磁盘上还留着旧路径。漏掉它项目会永远新旧
// 路径并存。
//
// 刻意不再要求「目标不存在」：目标可能已被模板或插件写出，源却仍是上一轮被跳过/冲突留下
// 的副本。分类阶段会把它判成 DropSource（源可安全丢弃）或 Conflict（用户改过），而不是
// 永久跳过。
func CollectOrphanedMigrations(cwd string, pending []MigrationItem) []MigrationItem {
	var out []MigrationItem
	for _, item := range AllMigrations() {
		switch item.Type {
		case MigrationRename, MigrationRenameDir:
			if item.From == "" || item.To == "" {
				continue
			}
		case MigrationDelete:
			if item.From == "" {
				continue
			}
		default:
			// safe-file-delete 由 ClassifySafeFileDeletes 每次全量判定，不进版本区间。
			continue
		}
		oldInfo, err := LstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.From)))
		if err != nil || oldInfo == nil {
			continue
		}
		already := false
		for _, p := range pending {
			if p.From == item.From && p.To == item.To {
				already = true
				break
			}
		}
		if already {
			continue
		}
		out = append(out, item)
	}
	return out
}
