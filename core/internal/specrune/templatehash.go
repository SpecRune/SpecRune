package specrune

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 本文件实现 `.specrune/.template-hashes.json`——「哪些文件是本工具写的」的唯一
// 权威记录。
//
// 它不是缓存，而是**所有权边界**：`uninstall` 按清单逐条 unlink，`update` 按
// 清单判断「这份文件是被用户改过、还是只是模板升级了」。清单一旦污染（把用户
// 自己的文件记成模板），uninstall 就会删掉用户数据——上游真出过这个事故
// （早期版本盲扫 `.codex/` / `.claude/`，把会话 JSONL 收进了清单），所以这里
// 的三条规则都是硬约束：
//
//  1. 键恒为 POSIX 风格（`/`），任何平台都不出现 `\`。
//  2. 哈希对 **LF 归一化后**的内容计算，CRLF 与 LF 同一份逻辑内容同哈希。
//  3. 落盘 schema 是 `{ "__version": 2, "hashes": {...} }`；没有 `__version`
//     的旧扁平格式一律丢弃（静默），下次 init/update 重建。

// FileHashes 是哈希清单文件的名字。
const FileHashes = ".template-hashes.json"

// hashesSchemaVersion 是当前清单 schema 版本。
//
// 老格式（无 `__version`）在 Windows 上同时踩了两个坑：反斜杠键、以及按 CRLF
// 算出的哈希。两者都与 v2 契约不符，因此不做迁移、直接丢弃——迁移需要猜用户
// 意图，而猜错的代价是删掉用户文件。
const hashesSchemaVersion = 2

// TemplateHashes 是「POSIX 相对路径 → SHA256」的映射。
type TemplateHashes map[string]string

// ComputeHash 计算内容的清单哈希。
//
// 先把 `\r\n` 归一成 `\n` 再哈希：同一份逻辑内容在 Windows 上被写成 CRLF、
// 在 Linux 上是 LF，若不归一化，两个平台算出的哈希不同，于是「文件没变」会被
// 判成「用户改过」，每次 update 都弹出一堆假冲突。
func ComputeHash(content string) string {
	sum := sha256.Sum256([]byte(strings.ReplaceAll(content, "\r\n", "\n")))
	return hex.EncodeToString(sum[:])
}

// HashesPath 返回清单文件的绝对路径。
func HashesPath(cwd string) string {
	return filepath.Join(cwd, DirWorkflow, FileHashes)
}

// ManifestState 是清单的读取状态。
//
// 「不可用」必须与「空」分开：空清单对 uninstall 是安全信号（没有 unlink 授权），
// 对 update 却是危险信号（会被读成「本工具没装任何东西」）。压成同一个空表，
// 等于让危险的方向假扮成安全的方向（req:backend/storage-guidelines#manifest-read-states）。
type ManifestState int

const (
	// ManifestOK 表示清单读到了、schema 也对。
	ManifestOK ManifestState = iota
	// ManifestAbsent 表示清单文件不存在：首次 init 之前，或用户删了它。
	ManifestAbsent
	// ManifestCorrupt 表示文件存在但不合 v2 schema：JSON 非法、形状不符、
	// 或是没有 `__version` 的旧扁平格式。「存在但读不懂」不是「不存在」。
	ManifestCorrupt
)

// LoadManifest 读取清单并返回三态。
//
// 所有需要区分失效语义的调用方用它；只有「空表就够」的调用方继续用 LoadHashes
// （见该函数的注释——它把三态压成空表，仅供不需要区分的场景）。
func LoadManifest(cwd string) (TemplateHashes, ManifestState) {
	raw, err := os.ReadFile(HashesPath(cwd))
	if err != nil {
		if os.IsNotExist(err) {
			return TemplateHashes{}, ManifestAbsent
		}
		// 读不了（权限等）与读不懂同等对待：都不足以支撑「清单登记过」这个结论。
		return TemplateHashes{}, ManifestCorrupt
	}
	var parsed struct {
		Version float64        `json:"__version"`
		Hashes  TemplateHashes `json:"hashes"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return TemplateHashes{}, ManifestCorrupt
	}
	if int(parsed.Version) != hashesSchemaVersion || parsed.Hashes == nil {
		return TemplateHashes{}, ManifestCorrupt
	}
	// 防御：即便某个写入方漏了归一化，这里再强制一次。
	out := TemplateHashes{}
	for k, v := range parsed.Hashes {
		out[toPosixPath(k)] = v
	}
	return out, ManifestOK
}

// LoadHashes 读取清单。
//
// 返回空表（而非错误）的情形：文件不存在、JSON 非法、旧扁平格式、形状不符。
// 「读不到」与「清单是空的」对**部分**调用方是同一件事：uninstall / ablate 拿到空表
// 就拒绝执行，workflowModified 拿到空表就认为「没有基线、不算改动」。这两类调用
// 的直接后果都是「更保守」，不会误删也不会误覆盖。
//
// 需要区分失效语义的调用方（update 的三向合并、平台装配判定）必须改用
// LoadManifest——对它们来说空表意味着「什么都能补」，那是反向的失效。
func LoadHashes(cwd string) TemplateHashes {
	hashes, _ := LoadManifest(cwd)
	return hashes
}

// SaveHashes 原子写入清单（恒为 v2 schema、POSIX 键）。
func SaveHashes(cwd string, hashes TemplateHashes) error {
	payload := struct {
		Version int            `json:"__version"`
		Hashes  TemplateHashes `json:"hashes"`
	}{
		Version: hashesSchemaVersion,
		Hashes:  normalizeHashKeys(hashes),
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return WriteFileAtomic(HashesPath(cwd), data, 0o644)
}

func normalizeHashKeys(hashes TemplateHashes) TemplateHashes {
	out := TemplateHashes{}
	for k, v := range hashes {
		out[toPosixPath(k)] = v
	}
	return out
}

func toPosixPath(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(p, "\\", "/")
	}
	return p
}

// UpdateHashes 把一批「路径 → 内容」并入清单并落盘。
func UpdateHashes(cwd string, files map[string]string) error {
	hashes := LoadHashes(cwd)
	for rel, content := range files {
		hashes[toPosixPath(rel)] = ComputeHash(content)
	}
	return SaveHashes(cwd, hashes)
}

// UpdateHashFromFile 读取磁盘上的当前内容，登记该路径的哈希。
func UpdateHashFromFile(cwd, relativePath string) error {
	abs := filepath.Join(cwd, filepath.FromSlash(relativePath))
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil
	}
	hashes := LoadHashes(cwd)
	hashes[toPosixPath(relativePath)] = ComputeHash(string(raw))
	return SaveHashes(cwd, hashes)
}

// RemoveHash 删除一个清单条目（文件被删之后必须同步做，否则清单里会留下一条
// 指向不存在文件的「删除项」，让 update 永远以为用户删了它）。
func RemoveHash(cwd, relativePath string) error {
	hashes := LoadHashes(cwd)
	delete(hashes, toPosixPath(relativePath))
	return SaveHashes(cwd, hashes)
}

// RenameHash 重命名一个清单条目。旧键不存在时不做任何事——调用方只在
// 「路径确实改了」时调它，静默 no-op 比抛错更符合迁移场景。
func RenameHash(cwd, oldPath, newPath string) error {
	hashes := LoadHashes(cwd)
	oldKey, newKey := toPosixPath(oldPath), toPosixPath(newPath)
	v, ok := hashes[oldKey]
	if !ok {
		return nil
	}
	delete(hashes, oldKey)
	hashes[newKey] = v
	return SaveHashes(cwd, hashes)
}

// IsTemplateModified 判断文件是否已被用户改动。
//
// 关键在「没有存过哈希」这一支：返回 true（保守）。清单是所有权记录，没有记录
// 意味着我们不知道这份文件的原始内容，把它判成「用户改过」会进入需要确认的
// 冲突队列；判成「没改过」则会被模板静默覆盖——后者才是不可逆的错误。
func IsTemplateModified(cwd, relativePath string, hashes TemplateHashes) bool {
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
	if stored == "" {
		return true
	}
	return ComputeHash(string(raw)) != stored
}

// hashExcludePatterns 是不进清单的路径片段。
//
// 每一条都对应一类「本工具写得出、但**不是**模板，因而绝不该持有 uninstall
// 删除授权」的文件：
//   - `.template-hashes.json` / `.version`：清单自身与版本戳，哈希自身是自指。
//   - `workspace/` `tasks/` `sessions/`：用户写的规范、任务 PRD、journal、逐会话
//     记录——这些是产品存在的理由，绝不能因为「匹配了模板」被覆盖。`sessions/`
//     尤其如此：它是会话记忆的权威存储，进了清单就会在 update 的「不再分发」差集
//     里被误报为孤儿（req:sessions-memory#sessions-protection-manifest-exclusion）。
//   - `.specrune/spec/`：init 铺的是骨架，之后由用户定制。
//   - `tasks/` 里的 `.current-task`：运行时指针，每次切换任务都在变。
//   - `.state/` / `.runtime/`：本工具写的**运行时状态**——注入快照与索引，
//     宿主会话与 shell 票据的本地镜像。两者都在 `.specrune/.gitignore` 里被标成
//     机器本地、丢了可重建。它们必须排除，理由与 `.current-task` 同源而不是与
//     `workspace/` 同源：`InitializeHashes` 对 `.specrune/` 是无差别递归扫描，
//     实测一次 init 就能把它们扫进来（实测 7 条里 3 条）。而 update 的三向合并
//     只对模板集合的 key 求值，对它们一个都求不到——于是清单凭空多出上百条
//     归属不可追溯的条目，剪枝时逐条报告能把真正的孤儿一起盖掉。
var hashExcludePatterns = []string{
	".template-hashes.json",
	".version",
	".gitignore",
	".developer",
	"workspace/",
	"tasks/",
	"sessions/",
	".current-task",
	".specrune/spec/",
	".backup-",
	".state/",
	".runtime/",
}

// ShouldExcludeFromHash 判断路径是否不进清单。
func ShouldExcludeFromHash(relativePath string) bool {
	normalized := toPosixPath(relativePath)
	for _, pattern := range hashExcludePatterns {
		if strings.Contains(normalized, pattern) {
			return true
		}
	}
	return false
}

// InitializeHashesOptions 是 initializeHashes 的选项。
type InitializeHashesOptions struct {
	// TrackedPaths 是本次运行**真正写出**的 POSIX 相对路径集合。
	// 平台目录与根级文件的清单覆盖只来自它；集合外的路径哪怕存在也不收。
	// nil 或空集表示「本次没有平台/根级覆盖」，历史条目通过 Merge 保留。
	TrackedPaths map[string]bool
	// Merge 为真时把 TrackedPaths 派生的哈希并入已有清单，而不是替换。
	// init 的「补装平台」流程用它，避免只记录新平台写入时把其它平台的
	// 条目抹掉。递归扫描同样只刷新 TrackedPaths 命中的 `.specrune/` 条目，
	// 未被认领的文件（用户改过）保持历史基线。默认 false（替换）。
	Merge bool
}

// InitializeHashes 在 init 之后建立清单，返回最终条目数。
//
// 两段式的理由很重要：
//
//   - **平台/根级**只哈希 TrackedPaths。历史上这里是盲扫 `.codex/` / `.claude/`
//     递归目录，结果把 `.codex/sessions/*`、`.claude/projects/*.jsonl` 这类
//     平台运行时数据收进清单，uninstall 逐条 unlink 就删掉了聊天记录。
//     改成「只记本次写出的」之后，用户放在同一目录里的文件永远不会被记。
//
//   - **`.specrune/`** 仍然递归扫描，而它不是冗余：上面那一段显式跳过 `.specrune/`，
//     所以 workflow.md / config.yaml 的清单条目**只可能**从这里来。这两条正是
//     update 三向合并的基线（条目没了，用户改过的 workflow.md 只能落 Conflict
//     而非 AutoUpdate），收窄扫描源等于删掉基线。
//
//     Merge（重跑 init）时扫描收窄到本次真正认领的路径：未被认领的文件要么被
//     用户改过、要么不是我们的模板，重读磁盘写哈希只会把前者的改动刷成基线，
//     update 随即判成「模板升级」静默覆盖。历史条目已由 LoadHashes 保留。
//
//     但要说准「保住的是什么」：保住的是**这两个条目的来源**，不是「盲扫整体是
//     合并基线」。`AnalyzeChanges` 的分类循环只遍历 templates 的 key，
//     `.specrune/` 下不在模板集合里的键对三向合并一个值都求不出来——那类键的归属
//     由剪枝判据（`PruneOrphanManifestKeys`）回答，与本扫描无关。
//
//     扫描进来的其余条目靠归属判据收口：uninstall 对整个 `.specrune/` 整树删除，
//     清单准不准不影响数据丢失，但会影响**对外措辞是否诚实**——把用户自己的文件
//     列成「本工具生成的受管条目」就是这条链上的产物。
func InitializeHashes(cwd string, options InitializeHashesOptions) (int, error) {
	hashes := TemplateHashes{}
	if options.Merge {
		hashes = LoadHashes(cwd)
	}

	if options.TrackedPaths != nil {
		for rel := range options.TrackedPaths {
			// `.specrune/` 由下面的递归扫描负责，不要重复计入。
			if rel == DirWorkflow || strings.HasPrefix(rel, DirWorkflow+"/") {
				continue
			}
			if ShouldExcludeFromHash(rel) {
				continue
			}
			abs := filepath.Join(cwd, filepath.FromSlash(rel))
			raw, err := os.ReadFile(abs)
			if err != nil {
				// 读不到（被删了、权限、二进制）就跳过，不记一条空哈希。
				continue
			}
			hashes[toPosixPath(rel)] = ComputeHash(string(raw))
		}
	}

	for _, rel := range collectHashableFiles(cwd, DirWorkflow) {
		// Merge（重跑 init）时只刷新本次真正认领的条目：集合外的路径要么
		// 被用户改过（write 的认领门禁已拒收），要么根本不是我们的模板。
		// 重读磁盘写哈希会把前者的改动刷成基线——update 随即判成「模板升级」
		// 静默覆盖。历史条目已由 LoadHashes 保留，不因不认领而丢失。
		if options.Merge && !options.TrackedPaths[rel] {
			continue
		}
		abs := filepath.Join(cwd, filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		hashes[rel] = ComputeHash(string(raw))
	}

	if err := SaveHashes(cwd, hashes); err != nil {
		return 0, err
	}
	return len(hashes), nil
}

// collectHashableFiles 递归收集目录下应进清单的文件（POSIX 相对路径）。
func collectHashableFiles(cwd, dir string) []string {
	fullDir := filepath.Join(cwd, filepath.FromSlash(dir))
	entries, err := os.ReadDir(fullDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		rel := dir + "/" + entry.Name()
		if ShouldExcludeFromHash(rel) {
			continue
		}
		if entry.IsDir() {
			out = append(out, collectHashableFiles(cwd, rel)...)
			continue
		}
		if entry.Type().IsRegular() {
			out = append(out, rel)
		}
	}
	return out
}

// =============================================================================
// 写入记录
// =============================================================================

// WriteRecorder 记录一次 init / update 真正写出的路径。
//
// 它存在的唯一理由是给 InitializeHashes 提供 TrackedPaths。没有它就得盲扫
// 平台目录，而盲扫会把用户运行时数据收进清单——那是 uninstall 删用户数据的
// 直接原因。
//
// 记录的是两种情形：**真正写出**（created / updated），以及**跳过但磁盘内容
// 已与本次目标一致**（逐字节等于模板，或混合所有权文件按当前磁盘合并后无需
// 改动）。内容不同说明用户改过它，重记哈希等于把那份改动刷成基线，后续 update
// 会判成「模板升级」静默覆盖——已有旧条目由 InitializeHashes 的 Merge 保留，
// 不因不认领而丢失。
type WriteRecorder struct {
	tracked map[string]bool
}

// NewWriteRecorder 建立一份空的写入记录。
func NewWriteRecorder() *WriteRecorder {
	return &WriteRecorder{tracked: map[string]bool{}}
}

// Record 记录一次写出。relativePath 是仓库内 POSIX 相对路径。
func (r *WriteRecorder) Record(relativePath string) {
	if r == nil || relativePath == "" {
		return
	}
	r.tracked[toPosixPath(relativePath)] = true
}

// RecordAll 批量记录。
func (r *WriteRecorder) RecordAll(paths []string) {
	for _, p := range paths {
		r.Record(p)
	}
}

// Tracked 返回记录到的路径集合（副本）。
func (r *WriteRecorder) Tracked() map[string]bool {
	out := map[string]bool{}
	if r == nil {
		return out
	}
	maps.Copy(out, r.tracked)
	return out
}

// =============================================================================
// 文件系统小工具
// =============================================================================

// lstatIfPresent 区分「路径不存在」与「其它文件系统错误」。
//
// 这两个必须分开：ENOENT 在规划里是合法状态（清单里有一条、磁盘上已经没了），
// 而 EACCES 是必须往上抛的真错误——把它当成「没了」会让后续步骤在一个无法
// 访问的路径上继续操作。
func lstatIfPresent(absPath string) (fs.FileInfo, error) {
	info, err := os.Lstat(absPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return info, nil
}

// LstatIfPresent 是 lstatIfPresent 的导出版本。
//
// CLI 层需要区分「不存在」和「真错误」——清单里的一条可能指向一个被权限挡住
// 的路径，把 EACCES 当成 ENOENT 会让后续步骤在一条不可访问的路径上继续操作。
func LstatIfPresent(absPath string) (fs.FileInfo, error) { return lstatIfPresent(absPath) }
