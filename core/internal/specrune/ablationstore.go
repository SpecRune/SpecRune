package specrune

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 本文件实现 `specrune ablate` / `specrune restore` 的外部事务存储。
//
// ablate 的用途是「把本工具在项目里的所有痕迹临时抹掉」——为了做 A/B 对照：
// 同一件事在有规范和没规范的情况下各做一次，比较结果。这决定了三件事：
//
//  1. **必须是精确的**。restore 之后要能逐字节回到原形，否则对照组不成立。
//  2. **状态必须存在项目外**。事务里含有 `.specrune/` 的全部字节（用户的规范、
//     任务 PRD、journal 都可能含敏感文本），把它写进项目里等于把这些内容
//     提交进 git。
//  3. **必须可回滚**。ablate 中途失败要能自动把项目恢复原状，否则一次失败的
//     对照实验就变成了数据丢失。

// AblationSchemaVersion 是事务状态 schema 版本。
const AblationSchemaVersion = 1

// FullAblationCapability 是「全量消融」能力标记。
const FullAblationCapability = "specrune.full"

// AblationStateRootEnv 允许覆盖事务根目录的环境变量。
const AblationStateRootEnv = "SPECRUNE_ABLATION_STATE_ROOT"

// AblationStatus 是事务状态。
type AblationStatus string

const (
	// AblationPreparing 表示备份已就绪、项目尚未改动。
	AblationPreparing AblationStatus = "preparing"
	// AblationApplied 表示消融已应用且已校验。
	AblationApplied AblationStatus = "applied"
	// AblationRestoring 表示还原进行中。
	AblationRestoring AblationStatus = "restoring"
	// AblationStatusConflict 表示还原时发现项目已被改动。
	//
	// 命名带 Status 前缀是因为「冲突」在本文件里还有一个含义：
	// AblationConflict 是描述一处冲突的结构体。两者撞名会让
	// `return &AblationConflictError{...}` 这类代码读起来像在返回状态。
	AblationStatusConflict AblationStatus = "conflict"
)

// =============================================================================
// 指纹
// =============================================================================

// PathFingerprint 是一个路径在某一时刻的精确状态。
//
// 用「指纹」而不是「哈希」是因为四种形态必须能区分：不存在、文件、目录、
// 符号链接。只记哈希会把「不存在」和「空」混在一起，也会在还原时把一个
// 符号链接还原成它指向的普通文件——链接身份本身就是被管理对象的一部分。
type PathFingerprint struct {
	Kind PathKind `json:"kind"`
	// SHA256 仅 file / directory 有效。
	SHA256 string `json:"sha256,omitempty"`
	// Size 仅 file 有效。
	Size int64 `json:"size,omitempty"`
	// Target 仅 symlink 有效。
	Target string `json:"target,omitempty"`
	// Mode 是 POSIX 权限位；Windows 上恒为 0。
	Mode int `json:"mode"`
}

// PathKind 是路径形态。
type PathKind string

const (
	PathAbsent    PathKind = "absent"
	PathFile      PathKind = "file"
	PathDirectory PathKind = "directory"
	PathSymlink   PathKind = "symlink"
)

// FingerprintPath 对一个路径取指纹，不跟随叶子符号链接。
func FingerprintPath(absPath string) (PathFingerprint, error) {
	info, err := lstatIfPresent(absPath)
	if err != nil {
		return PathFingerprint{}, err
	}
	if info == nil {
		return PathFingerprint{Kind: PathAbsent}, nil
	}
	mode := modeBits(info)

	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(absPath)
		if err != nil {
			return PathFingerprint{}, err
		}
		return PathFingerprint{Kind: PathSymlink, Target: target, Mode: mode}, nil
	}
	if info.Mode().IsRegular() {
		raw, err := os.ReadFile(absPath)
		if err != nil {
			return PathFingerprint{}, err
		}
		return PathFingerprint{
			Kind:   PathFile,
			SHA256: sha256Hex(raw),
			Size:   int64(len(raw)),
			Mode:   mode,
		}, nil
	}
	if info.IsDir() {
		hash, err := hashDirectory(absPath)
		if err != nil {
			return PathFingerprint{}, err
		}
		return PathFingerprint{Kind: PathDirectory, SHA256: hash, Mode: mode}, nil
	}
	return PathFingerprint{}, fmt.Errorf("消融范围内出现不支持的文件系统对象: %s", absPath)
}

// hashDirectory 递归哈希一个目录。
//
// 按名字排序、并把每个子项的完整指纹序列化进哈希——只哈希文件名的实现会把
// 「某个文件被改了」判成「目录没变」。
func hashDirectory(absPath string) (string, error) {
	entries, err := os.ReadDir(absPath)
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(entries))
	byName := map[string]os.DirEntry{}
	for _, e := range entries {
		names = append(names, e.Name())
		byName[e.Name()] = e
	}
	sort.Strings(names)

	h := sha256.New()
	for _, name := range names {
		child, err := FingerprintPath(filepath.Join(absPath, name))
		if err != nil {
			return "", err
		}
		encoded, err := json.Marshal(child)
		if err != nil {
			return "", err
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(encoded)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ExpectedFileFingerprint 从「将要写出的内容」推出期望指纹。
func ExpectedFileFingerprint(content string, mode int) PathFingerprint {
	return PathFingerprint{
		Kind:   PathFile,
		SHA256: sha256Hex([]byte(content)),
		Size:   int64(len(content)),
		Mode:   mode,
	}
}

// FingerprintsEqual 比较两个指纹是否等价。
func FingerprintsEqual(left, right PathFingerprint) bool {
	if left.Kind != right.Kind {
		return false
	}
	switch left.Kind {
	case PathAbsent:
		return true
	case PathSymlink:
		return left.Target == right.Target && left.Mode == right.Mode
	case PathFile:
		return left.SHA256 == right.SHA256 && left.Size == right.Size && left.Mode == right.Mode
	case PathDirectory:
		return left.SHA256 == right.SHA256 && left.Mode == right.Mode
	}
	return false
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// =============================================================================
// 事务状态
// =============================================================================

// AblationEntry 是事务里的一条受管路径。
type AblationEntry struct {
	RelativePath string `json:"relativePath"`
	// Pre 是消融**前**的指纹，还原目标。
	Pre PathFingerprint `json:"pre"`
	// ExpectedAblated 是消融**后**应当呈现的指纹，还原前置校验用。
	ExpectedAblated PathFingerprint `json:"expectedAblated"`
	// BackupPath 是事务内的备份相对路径；Pre 为 absent 时为空。
	BackupPath string `json:"backupPath,omitempty"`
}

// AblationState 是事务状态文件。
type AblationState struct {
	SchemaVersion      int               `json:"schemaVersion"`
	Status             AblationStatus    `json:"status"`
	ProjectRoot        string            `json:"projectRoot"`
	ProjectKey         string            `json:"projectKey"`
	SpecruneVersion    string            `json:"specruneVersion"`
	Capabilities       []string          `json:"capabilities"`
	CreatedAt          string            `json:"createdAt"`
	ConfiguredPlatform []string          `json:"configuredPlatforms"`
	Manifest           map[string]string `json:"manifest"`
	Entries            []AblationEntry   `json:"entries"`
}

// TransactionPaths 是一个事务在磁盘上的位置。
type TransactionPaths struct {
	StateRoot      string
	TransactionDir string
	StateFile      string
	BackupDir      string
	LockFile       string
}

// LoadedAblationTransaction 是已加载的事务。
type LoadedAblationTransaction struct {
	Paths TransactionPaths
	State AblationState
}

// AblationConflict 描述一处「消融期间被改动」的冲突。
type AblationConflict struct {
	RelativePath string
	Expected     PathFingerprint
	Actual       PathFingerprint
}

// AblationConflictError 表示还原被拒绝。
type AblationConflictError struct {
	Conflicts []AblationConflict
}

func (e *AblationConflictError) Error() string {
	return fmt.Sprintf("还原被拒绝：消融期间有 %d 个受管路径发生了变化。", len(e.Conflicts))
}

// =============================================================================
// 位置与闸门
// =============================================================================

// GetAblationStateRoot 返回事务根目录。
func GetAblationStateRoot() string {
	if v := strings.TrimSpace(os.Getenv(AblationStateRootEnv)); v != "" {
		abs, err := filepath.Abs(v)
		if err == nil {
			return abs
		}
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		// 拿不到家目录时退回临时目录：事务仍然落在项目外，只是不再跨重启持久。
		return filepath.Join(os.TempDir(), "specrune-ablations", "v1")
	}
	return filepath.Join(home, ".specrune", "ablations", "v1")
}

// CanonicalProjectRoot 规范化项目根（解析符号链接）。
func CanonicalProjectRoot(cwd string) string {
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		return resolved
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return cwd
	}
	return abs
}

// ProjectKey 从项目根算出事务键。
func ProjectKey(projectRoot string) string {
	return sha256Hex([]byte(CanonicalProjectRoot(projectRoot)))
}

// GetTransactionPaths 计算一个项目的事务路径。
func GetTransactionPaths(projectRoot, stateRoot string) (TransactionPaths, error) {
	if stateRoot == "" {
		stateRoot = GetAblationStateRoot()
	}
	canonical := CanonicalProjectRoot(projectRoot)
	if err := AssertExternalStateRoot(canonical, stateRoot); err != nil {
		return TransactionPaths{}, err
	}
	key := ProjectKey(canonical)
	dir := filepath.Join(stateRoot, key)
	return TransactionPaths{
		StateRoot:      stateRoot,
		TransactionDir: dir,
		StateFile:      filepath.Join(dir, "state.json"),
		BackupDir:      filepath.Join(dir, "backup"),
		LockFile:       filepath.Join(stateRoot, key+".lock"),
	}, nil
}

// AssertExternalStateRoot 要求事务根目录落在项目之外。
//
// 这条闸门看着多余，实际是核心安全属性：事务里有一份 `.specrune/` 的完整副本。
// 若它落在项目内，ablate 就会把「准备用来恢复的备份」和「要被删掉的正本」
// 放在同一棵树里，恢复逻辑与删除逻辑互相踩。
func AssertExternalStateRoot(projectRoot, stateRoot string) error {
	// 两侧同基准再比较：projectRoot 的字面前缀含符号链接时（如 macOS
	// 的 /var）会与解析后的 stateRoot 分家，项目内的位置被误判成外部
	// 而放行，闸门被绕过。
	projected := projectCanonicalPath(stateRoot)
	if !withinPath(projected, projectCanonicalPath(projectRoot)) {
		return nil
	}
	return fmt.Errorf("%s 必须指向被消融项目之外的位置。", AblationStateRootEnv)
}

// projectCanonicalPath 解析一个可能还不存在的路径。
//
// 逐段向上找到最近的已存在祖先，解析它，再把缺失的段拼回去。事务根目录在
// 首次 ablate 时还不存在，`EvalSymlinks` 会直接报错——而「不存在」正是常态。
func projectCanonicalPath(absPath string) string {
	cursor := absPath
	var missing []string
	for {
		if _, err := os.Lstat(cursor); err == nil {
			break
		}
		parent := filepath.Dir(cursor)
		if parent == cursor {
			break
		}
		missing = append([]string{filepath.Base(cursor)}, missing...)
		cursor = parent
	}
	resolved, err := filepath.EvalSymlinks(cursor)
	if err != nil {
		resolved = cursor
	}
	return filepath.Join(append([]string{resolved}, missing...)...)
}

func ensurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if !IsWindows() {
		_ = os.Chmod(dir, 0o700)
	}
	return nil
}

func writeAblationState(paths TransactionPaths, state AblationState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := WriteFileAtomic(paths.StateFile, data, 0o600); err != nil {
		return err
	}
	if !IsWindows() {
		_ = os.Chmod(paths.StateFile, 0o600)
	}
	return nil
}

// =============================================================================
// 校验
// =============================================================================

func validateAblationState(state AblationState) error {
	if state.SchemaVersion != AblationSchemaVersion {
		return fmt.Errorf("不支持的消融事务 schema 版本 %d", state.SchemaVersion)
	}
	if state.ProjectRoot == "" || state.SpecruneVersion == "" {
		return fmt.Errorf("消融事务缺少必要字段")
	}
	if len(state.Entries) == 0 {
		return fmt.Errorf("消融事务没有任何条目")
	}
	for k := range state.Manifest {
		if err := ValidateManagedRelativePath(k); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, entry := range state.Entries {
		if err := ValidateManagedRelativePath(entry.RelativePath); err != nil {
			return err
		}
		if seen[entry.RelativePath] {
			return fmt.Errorf("重复的消融条目: %s", entry.RelativePath)
		}
		seen[entry.RelativePath] = true

		absent := entry.Pre.Kind == PathAbsent
		if absent && entry.BackupPath != "" {
			return fmt.Errorf("不存在的条目却有备份: %s", entry.RelativePath)
		}
		if !absent && entry.BackupPath == "" {
			return fmt.Errorf("消融条目缺少备份路径: %s", entry.RelativePath)
		}
		if !absent && entry.BackupPath != "backup/"+entry.RelativePath {
			return fmt.Errorf("备份路径与项目路径不匹配: %s", entry.RelativePath)
		}
	}
	return nil
}

// ParseAblationState 解析并校验一份状态。未知 schema 一律失败关闭。
//
// 只认新名：只带旧版本键的存量记录因缺 specruneVersion 被 validateAblationState
// 拒绝——硬切是预期行为，不猜、不静默迁移。
func ParseAblationState(raw []byte) (AblationState, error) {
	var state AblationState
	if err := json.Unmarshal(raw, &state); err != nil {
		return state, fmt.Errorf("消融状态无法解析：%w", err)
	}
	if err := validateAblationState(state); err != nil {
		return state, err
	}
	return state, nil
}

// =============================================================================
// 暂存
// =============================================================================

// StageAblationInput 是暂存输入。
type StageAblationInput struct {
	ProjectRoot         string
	ConfiguredPlatforms []string
	Manifest            TemplateHashes
	Entries             []AblationEntry
}

// StageAblationOptions 是暂存选项。
type StageAblationOptions struct {
	// LockHeld 表示调用方已持有项目锁。
	LockHeld bool
	// Version 写入状态文件的工具版本。
	Version string
}

// StageAblationTransaction 建立并校验完整备份，然后原子发布一个 preparing 事务。
//
// 顺序很重要：先备份、再校验、最后 rename 发布。任何一步失败，事务目录都还
// 叫临时名字，ablate 的中途失败就退化成「什么都没发生」，而不需要回滚。
func StageAblationTransaction(input StageAblationInput, options StageAblationOptions) (*LoadedAblationTransaction, error) {
	projectRoot := CanonicalProjectRoot(input.ProjectRoot)
	stateRoot := GetAblationStateRoot()
	paths, err := GetTransactionPaths(projectRoot, stateRoot)
	if err != nil {
		return nil, err
	}
	configPlatforms := append([]string(nil), input.ConfiguredPlatforms...)
	if configPlatforms == nil {
		configPlatforms = []string{}
	}
	manifest := map[string]string{}
	maps.Copy(manifest, input.Manifest)

	entries := append([]AblationEntry(nil), input.Entries...)
	// 浅路径在前：还原与回滚都按这个顺序，父目录必须先于子项就位。
	sort.SliceStable(entries, func(i, j int) bool {
		return strings.Count(entries[i].RelativePath, "/") < strings.Count(entries[j].RelativePath, "/")
	})

	state := AblationState{
		SchemaVersion:      AblationSchemaVersion,
		Status:             AblationPreparing,
		ProjectRoot:        projectRoot,
		ProjectKey:         ProjectKey(projectRoot),
		SpecruneVersion:    options.Version,
		Capabilities:       []string{FullAblationCapability},
		CreatedAt:          time.Now().UTC().Format(time.RFC3339Nano),
		ConfiguredPlatform: configPlatforms,
		Manifest:           manifest,
		Entries:            entries,
	}
	if err := validateAblationState(state); err != nil {
		return nil, err
	}

	run := func() (*LoadedAblationTransaction, error) {
		if info, err := lstatIfPresent(paths.TransactionDir); err != nil {
			return nil, err
		} else if info != nil {
			return nil, fmt.Errorf("该项目已有一个消融事务。请先运行 `specrune restore`。")
		}
		if err := ensurePrivateDir(paths.StateRoot); err != nil {
			return nil, err
		}
		if err := AssertExternalStateRoot(projectRoot, paths.StateRoot); err != nil {
			return nil, err
		}

		tempDir := filepath.Join(paths.StateRoot,
			fmt.Sprintf(".%s.%d.%d.tmp", ProjectKey(projectRoot), os.Getpid(), time.Now().UnixNano()))
		tempPaths := TransactionPaths{
			StateRoot:      paths.StateRoot,
			TransactionDir: tempDir,
			StateFile:      filepath.Join(tempDir, "state.json"),
			BackupDir:      filepath.Join(tempDir, "backup"),
			LockFile:       paths.LockFile,
		}
		if err := ensurePrivateDir(tempPaths.TransactionDir); err != nil {
			return nil, err
		}
		if err := ensurePrivateDir(tempPaths.BackupDir); err != nil {
			return nil, err
		}

		for _, entry := range state.Entries {
			source, err := AssertSafeManagedPath(projectRoot, entry.RelativePath)
			if err != nil {
				_ = removeAblationDir(tempPaths.TransactionDir)
				return nil, err
			}
			actualPre, err := FingerprintPath(source)
			if err != nil {
				_ = removeAblationDir(tempPaths.TransactionDir)
				return nil, err
			}
			// 预检：备份期间项目发生了变化就不能继续，否则事务里存的是一份
			// 既不是前也不是后的中间态，还原出来两边都不对。
			if !FingerprintsEqual(actualPre, entry.Pre) {
				_ = removeAblationDir(tempPaths.TransactionDir)
				return nil, fmt.Errorf("消融预检期间路径发生了变化: %s", entry.RelativePath)
			}
			if entry.BackupPath == "" {
				continue
			}
			dest := filepath.Join(append([]string{tempPaths.TransactionDir},
				splitPosix(entry.BackupPath)...)...)
			if info, err := lstatIfPresent(dest); err != nil {
				_ = removeAblationDir(tempPaths.TransactionDir)
				return nil, err
			} else if info == nil {
				if err := copyAblationPath(source, dest, true); err != nil {
					_ = removeAblationDir(tempPaths.TransactionDir)
					return nil, err
				}
			}
			if err := verifyBackupEntry(tempPaths.TransactionDir, entry); err != nil {
				_ = removeAblationDir(tempPaths.TransactionDir)
				return nil, err
			}
		}

		if err := writeAblationState(tempPaths, state); err != nil {
			_ = removeAblationDir(tempPaths.TransactionDir)
			return nil, err
		}
		if err := os.Rename(tempPaths.TransactionDir, paths.TransactionDir); err != nil {
			_ = removeAblationDir(tempPaths.TransactionDir)
			return nil, err
		}
		return &LoadedAblationTransaction{Paths: paths, State: state}, nil
	}

	if options.LockHeld {
		return run()
	}
	return WithAblationProjectLock(paths, run)
}

func splitPosix(p string) []string {
	return strings.Split(p, "/")
}

func verifyBackupEntry(transactionDir string, entry AblationEntry) error {
	if entry.BackupPath == "" {
		return nil
	}
	backupAbs := filepath.Join(append([]string{transactionDir}, splitPosix(entry.BackupPath)...)...)
	actual, err := FingerprintPath(backupAbs)
	if err != nil {
		return err
	}
	if !FingerprintsEqual(actual, entry.Pre) {
		return fmt.Errorf("备份校验失败: %s", entry.RelativePath)
	}
	return nil
}

// copyAblationPath 复制一个路径（跟随目录、保留叶子符号链接本身）。
func copyAblationPath(source, destination string, privateParents bool) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if privateParents {
		if err := ensurePrivateDir(filepath.Dir(destination)); err != nil {
			return err
		}
	} else if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}

	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(source)
		if err != nil {
			return err
		}
		return os.Symlink(target, destination)
	case info.Mode().IsRegular():
		raw, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		// O_EXCL：目标已存在说明这个事务被复用过，覆盖会静默改变已校验的备份。
		f, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := f.Write(raw); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		if !IsWindows() {
			_ = os.Chmod(destination, os.FileMode(modeBits(info)))
		}
		return nil
	case info.IsDir():
		if err := os.MkdirAll(destination, 0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyAblationPath(filepath.Join(source, e.Name()), filepath.Join(destination, e.Name()), privateParents); err != nil {
				return err
			}
		}
		if !IsWindows() {
			_ = os.Chmod(destination, os.FileMode(modeBits(info)))
		}
		return nil
	}
	return fmt.Errorf("消融范围内出现不支持的文件系统对象: %s", source)
}

// LoadAblationTransaction 加载一个已存在的事务；无事务返回 (nil, nil)。
func LoadAblationTransaction(projectRoot string) (*LoadedAblationTransaction, error) {
	stateRoot := GetAblationStateRoot()
	canonical := CanonicalProjectRoot(projectRoot)
	paths, err := GetTransactionPaths(canonical, stateRoot)
	if err != nil {
		return nil, err
	}
	info, err := lstatIfPresent(paths.StateFile)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, nil
	}
	raw, err := os.ReadFile(paths.StateFile)
	if err != nil {
		return nil, fmt.Errorf("消融状态无法读取，拒绝改动项目：%w", err)
	}
	state, err := ParseAblationState(raw)
	if err != nil {
		return nil, err
	}
	if state.ProjectRoot != canonical || state.ProjectKey != ProjectKey(canonical) {
		return nil, fmt.Errorf("消融状态不属于这个项目。")
	}
	for _, entry := range state.Entries {
		if err := verifyBackupEntry(paths.TransactionDir, entry); err != nil {
			return nil, err
		}
	}
	return &LoadedAblationTransaction{Paths: paths, State: state}, nil
}

// TransitionAblationState 切换事务状态并落盘。
func TransitionAblationState(tx *LoadedAblationTransaction, status AblationStatus) error {
	tx.State.Status = status
	return writeAblationState(tx.Paths, tx.State)
}

// =============================================================================
// 还原 / 回滚
// =============================================================================

// mayAlreadyBeRestored 判断事务是否可能处于「已还原」状态。
//
// preparing 与 restoring 都意味着「项目可能已经是原样」：前者是 ablate 刚备份
// 完、还没删除；后者是还原写到一半崩了。这两种情形下，看到 pre 指纹不能算
// 冲突——那正是我们期望的样子。
func mayAlreadyBeRestored(state AblationState) bool {
	return state.Status == AblationPreparing || state.Status == AblationRestoring
}

// CollectRestoreConflicts 在还原写入任何东西之前，先做全量预检。
func CollectRestoreConflicts(tx *LoadedAblationTransaction) ([]AblationConflict, error) {
	var conflicts []AblationConflict
	for _, entry := range tx.State.Entries {
		abs, err := AssertSafeManagedPath(tx.State.ProjectRoot, entry.RelativePath)
		if err != nil {
			return nil, err
		}
		current, err := FingerprintPath(abs)
		if err != nil {
			return nil, err
		}
		if FingerprintsEqual(current, entry.ExpectedAblated) {
			continue
		}
		if mayAlreadyBeRestored(tx.State) && FingerprintsEqual(current, entry.Pre) {
			continue
		}
		conflicts = append(conflicts, AblationConflict{
			RelativePath: entry.RelativePath,
			Expected:     entry.ExpectedAblated,
			Actual:       current,
		})
	}
	return conflicts, nil
}

func restoreEntry(tx *LoadedAblationTransaction, entry AblationEntry, verifyExpected bool) error {
	destination, err := AssertSafeManagedPath(tx.State.ProjectRoot, entry.RelativePath)
	if err != nil {
		return err
	}
	current, err := FingerprintPath(destination)
	if err != nil {
		return err
	}
	if FingerprintsEqual(current, entry.Pre) {
		return nil
	}
	if verifyExpected && !FingerprintsEqual(current, entry.ExpectedAblated) {
		return &AblationConflictError{Conflicts: []AblationConflict{{
			RelativePath: entry.RelativePath,
			Expected:     entry.ExpectedAblated,
			Actual:       current,
		}}}
	}

	if entry.Pre.Kind == PathAbsent {
		if verifyExpected {
			before, err := FingerprintPath(destination)
			if err != nil {
				return err
			}
			if !FingerprintsEqual(before, entry.ExpectedAblated) {
				return &AblationConflictError{Conflicts: []AblationConflict{{
					RelativePath: entry.RelativePath,
					Expected:     entry.ExpectedAblated,
					Actual:       before,
				}}}
			}
		}
		return removeAblationPath(destination)
	}

	if entry.BackupPath == "" {
		return fmt.Errorf("缺少备份路径: %s", entry.RelativePath)
	}
	source := filepath.Join(append([]string{tx.Paths.TransactionDir}, splitPosix(entry.BackupPath)...)...)

	if entry.Pre.Kind == PathFile {
		raw, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		tmp := filepath.Join(filepath.Dir(destination),
			fmt.Sprintf(".%s.%d.restore.tmp", filepath.Base(destination), os.Getpid()))
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			return err
		}
		if !IsWindows() {
			_ = os.Chmod(tmp, os.FileMode(entry.Pre.Mode))
		}
		// 写入前再校验一次：备份阶段到这里的窗口里，用户可能又动了文件。
		if verifyExpected {
			before, err := FingerprintPath(destination)
			if err != nil {
				_ = os.Remove(tmp)
				return err
			}
			if !FingerprintsEqual(before, entry.ExpectedAblated) {
				_ = os.Remove(tmp)
				return &AblationConflictError{Conflicts: []AblationConflict{{
					RelativePath: entry.RelativePath,
					Expected:     entry.ExpectedAblated,
					Actual:       before,
				}}}
			}
		}
		if err := os.Rename(tmp, destination); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		return nil
	}

	if entry.Pre.Kind == PathSymlink {
		if !verifyExpected {
			_ = removeAblationPath(destination)
		} else {
			before, err := FingerprintPath(destination)
			if err != nil {
				return err
			}
			if !FingerprintsEqual(before, entry.ExpectedAblated) {
				return &AblationConflictError{Conflicts: []AblationConflict{{
					RelativePath: entry.RelativePath,
					Expected:     entry.ExpectedAblated,
					Actual:       before,
				}}}
			}
		}
		if err := os.Symlink(entry.Pre.Target, destination); err != nil {
			if os.IsExist(err) {
				actual, _ := FingerprintPath(destination)
				return &AblationConflictError{Conflicts: []AblationConflict{{
					RelativePath: entry.RelativePath,
					Expected:     entry.ExpectedAblated,
					Actual:       actual,
				}}}
			}
			return err
		}
		return nil
	}

	// 目录
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(destination),
		fmt.Sprintf(".%s.%d.restore.tmp", filepath.Base(destination), os.Getpid()))
	if err := copyAblationPath(source, tmp, false); err != nil {
		_ = removeAblationPath(tmp)
		return err
	}
	_ = removeAblationPath(destination)
	if err := os.Rename(tmp, destination); err != nil {
		_ = removeAblationPath(tmp)
		return err
	}
	return nil
}

// RestoreTransactionFiles 按路径深度顺序还原全部条目。
func RestoreTransactionFiles(tx *LoadedAblationTransaction, verifyExpectedState bool) error {
	ordered := append([]AblationEntry(nil), tx.State.Entries...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return strings.Count(ordered[i].RelativePath, "/") < strings.Count(ordered[j].RelativePath, "/")
	})
	for _, entry := range ordered {
		if err := restoreEntry(tx, entry, verifyExpectedState); err != nil {
			return err
		}
	}
	return nil
}

// VerifyRestoredState 校验还原结果。
func VerifyRestoredState(tx *LoadedAblationTransaction) error {
	for _, entry := range tx.State.Entries {
		abs, err := AssertSafeManagedPath(tx.State.ProjectRoot, entry.RelativePath)
		if err != nil {
			return err
		}
		actual, err := FingerprintPath(abs)
		if err != nil {
			return err
		}
		if !FingerprintsEqual(actual, entry.Pre) {
			return fmt.Errorf("还原校验失败: %s", entry.RelativePath)
		}
	}
	return nil
}

// VerifyAblatedState 校验消融结果。
func VerifyAblatedState(tx *LoadedAblationTransaction) error {
	for _, entry := range tx.State.Entries {
		abs, err := AssertSafeManagedPath(tx.State.ProjectRoot, entry.RelativePath)
		if err != nil {
			return err
		}
		actual, err := FingerprintPath(abs)
		if err != nil {
			return err
		}
		if !FingerprintsEqual(actual, entry.ExpectedAblated) {
			return fmt.Errorf("消融校验失败: %s", entry.RelativePath)
		}
	}
	return nil
}

// RestoreAblationOptions 是还原选项。
type RestoreAblationOptions struct {
	// DryRun 只做预检，不改状态也不改文件。
	DryRun bool
	// DeleteAfterRestore 在校验通过后删除事务。
	DeleteAfterRestore bool
}

// RestoreAblationTransaction 冲突安全的精确还原。
//
// 任何冲突都导致**零次项目写入**。半途写入再失败比什么都不做糟得多：用户会
// 得到一个既不是消融态也不是还原态的项目。
func RestoreAblationTransaction(tx *LoadedAblationTransaction, options RestoreAblationOptions) error {
	projectRoot := CanonicalProjectRoot(tx.State.ProjectRoot)
	paths, err := GetTransactionPaths(projectRoot, tx.Paths.StateRoot)
	if err != nil {
		return err
	}
	_, err = WithAblationProjectLock(paths, func() (struct{}, error) {
		reloaded, err := LoadAblationTransaction(projectRoot)
		if err != nil {
			return struct{}{}, err
		}
		if reloaded == nil {
			return struct{}{}, fmt.Errorf("还原开始前消融事务消失了。")
		}
		tx.Paths = reloaded.Paths
		tx.State = reloaded.State

		conflicts, err := CollectRestoreConflicts(tx)
		if err != nil {
			return struct{}{}, err
		}
		if len(conflicts) > 0 {
			if !options.DryRun && !mayAlreadyBeRestored(tx.State) {
				_ = TransitionAblationState(tx, AblationStatusConflict)
			}
			return struct{}{}, &AblationConflictError{Conflicts: conflicts}
		}
		if options.DryRun {
			return struct{}{}, nil
		}
		if err := TransitionAblationState(tx, AblationRestoring); err != nil {
			return struct{}{}, err
		}
		if err := RestoreTransactionFiles(tx, true); err != nil {
			return struct{}{}, err
		}
		if err := VerifyRestoredState(tx); err != nil {
			return struct{}{}, err
		}
		if options.DeleteAfterRestore {
			return struct{}{}, DeleteAblationTransaction(tx)
		}
		return struct{}{}, nil
	})
	return err
}

// RollbackAblationTransaction 回滚本进程未完成的消融。
//
// 与正常还原的差别是**不做冲突预检**：正在回滚的这棵树里，父目录可能暂时既不
// 等于前也不等于后（子项已删、父目录还在）。用还原的预检规则去卡回滚，会让
// 回滚在自己制造的中间态上失败。
func RollbackAblationTransaction(tx *LoadedAblationTransaction, lockHeld bool) error {
	projectRoot := CanonicalProjectRoot(tx.State.ProjectRoot)
	paths, err := GetTransactionPaths(projectRoot, tx.Paths.StateRoot)
	if err != nil {
		return err
	}
	rollback := func() (struct{}, error) {
		reloaded, err := LoadAblationTransaction(projectRoot)
		if err != nil {
			return struct{}{}, err
		}
		if reloaded == nil {
			return struct{}{}, fmt.Errorf("回滚开始前消融事务消失了。")
		}
		tx.Paths = reloaded.Paths
		tx.State = reloaded.State
		if err := RestoreTransactionFiles(tx, false); err != nil {
			return struct{}{}, err
		}
		if err := VerifyRestoredState(tx); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, DeleteAblationTransaction(tx)
	}
	if lockHeld {
		_, err := rollback()
		return err
	}
	_, err = WithAblationProjectLock(paths, rollback)
	return err
}

// DeleteAblationTransaction 删除事务目录。
func DeleteAblationTransaction(tx *LoadedAblationTransaction) error {
	return removeAblationDir(tx.Paths.TransactionDir)
}

// removeAblationDir 删除项目外的目录树。
//
// 先放宽权限再删：备份目录是 0700、文件是 0600，只读位挡着的话连自己的目录都
// 删不掉。
func removeAblationDir(dir string) error {
	makeTreeRemovable(dir)
	return os.RemoveAll(dir)
}

func makeTreeRemovable(absPath string) {
	info, err := lstatIfPresent(absPath)
	if err != nil || info == nil || info.Mode()&os.ModeSymlink != 0 {
		return
	}
	if info.IsDir() {
		if !IsWindows() {
			_ = os.Chmod(absPath, 0o700)
		}
		entries, err := os.ReadDir(absPath)
		if err != nil {
			return
		}
		for _, e := range entries {
			makeTreeRemovable(filepath.Join(absPath, e.Name()))
		}
		return
	}
	if !IsWindows() {
		_ = os.Chmod(absPath, 0o600)
	}
}

func removeAblationPath(absPath string) error {
	info, err := lstatIfPresent(absPath)
	if err != nil {
		return err
	}
	if info == nil {
		return nil
	}
	return os.RemoveAll(absPath)
}

// =============================================================================
// 项目锁
// =============================================================================

// WithAblationProjectLock 序列化同一项目的 ablate / restore 操作。
//
// 泛型而不是只收 func() error：暂存事务既要持锁又要返回一个事务对象，
// 用 error-only 的签名就得把结果塞进闭包外的变量，那样「持锁」和「用到结果」
// 在代码里就分家了。
func WithAblationProjectLock[T any](paths TransactionPaths, operation func() (T, error)) (T, error) {
	var zero T
	if err := acquireAblationLock(paths); err != nil {
		return zero, err
	}
	defer releaseAblationLock(paths)
	return operation()
}

// parseLockHolder 解析锁文件里的持锁者（pid + 身份令牌）。
//
// 格式是「pid\n令牌\n」，旧格式只有 pid——解析必须容忍两者，否则一次升级
// 就会把所有在用锁读成「读不出 pid」，锁虽仍被挡住，但会被误报成崩溃残留。
// 令牌可空可缺：空 = 不可得，holderAlive 按「不确定」处理。
func parseLockHolder(raw string) (pid int, token string) {
	lines := strings.Split(strings.TrimRight(raw, "\r\n"), "\n")
	if len(lines) == 0 {
		return 0, ""
	}
	_, _ = fmt.Sscanf(strings.TrimSpace(lines[0]), "%d", &pid)
	if len(lines) > 1 {
		token = strings.TrimSpace(lines[1])
	}
	return pid, token
}

// holderAlive 判定锁文件记录的持锁进程是否还在。
//
// 只按 pid 判存活会被 pid 复用骗过：持锁者崩溃后系统把 pid 回收给一个
// 无关进程，锁就被永久判成在用（规范点名的「最坏失败方向」，见
// storage-guidelines.md {#ablation-lock}）。所以再加一道身份令牌——
// 进程的启动时刻指纹（processStartToken 按平台分文件）。
//
// 令牌不可得时（旧格式的锁、不支持令牌的平台、拿不到当前指纹）一律返回
// true，即「不确定 → 挡住」：消融是本工具唯一批量移动/删除用户文件的操作，
// 误放并发的代价远高于误挡。
func holderAlive(pid int, token string) bool {
	if !pidAlive(pid) {
		return false
	}
	if token == "" {
		return true
	}
	current := processStartToken(pid)
	if current == "" {
		return true
	}
	return current == token
}

func acquireAblationLock(paths TransactionPaths) error {
	if err := ensurePrivateDir(paths.StateRoot); err != nil {
		return err
	}
	return acquireLockFile(paths.LockFile, "消融操作", ablationLockStaleAge)
}

// acquireLockFile 是消融项目锁纪律的共享实现：O_EXCL 建锁 + pid/令牌身份校验
// + 年龄闸门兜底（见 storage-guidelines.md {#ablation-lock}）。
//
// 快照索引锁复用同一套判据，不另造更弱的协议。what 只影响文案，staleAge 决定
// 「锁多老之后才允许按残留回收」这一道闸门——获取/回收的判据结构（存活探测
// 优先、年龄只挡不触发）一字不改，各调用方按自己操作的正常时长给阈值。
//
// 返回值的两种哨兵错误供调用方区分处置：
//   - errLockBusy：锁被一个存活进程持有——串行调用方据此等待重试；
//   - errLockYoung：锁存在但年龄不足残留阈值——可能是刚建好尚未写完 pid 的
//     在用锁（空文件竞态），短暂重试即可见分晓。
func acquireLockFile(lockFile, what string, staleAge time.Duration) error {
	for range 2 {
		f, err := os.OpenFile(lockFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			// pid + 进程身份令牌（启动时刻指纹）：崩溃后 pid 被回收给无关
			// 进程时，令牌能把它和真正的持锁者区分开（见 holderAlive）。
			// 令牌不可得的平台写空行，解析侧按「不确定」处理。
			_, _ = fmt.Fprintf(f, "%d\n%s\n", os.Getpid(), processStartToken(os.Getpid()))
			_ = f.Close()
			return nil
		}
		if !os.IsExist(err) {
			return err
		}
		raw, rerr := os.ReadFile(lockFile)
		if rerr != nil {
			continue
		}
		holderPid, holderToken := parseLockHolder(string(raw))
		if holderPid > 0 && holderAlive(holderPid, holderToken) {
			return &lockError{sentinel: errLockBusy,
				msg: fmt.Sprintf("该项目已有另一个%s在进行中（pid %d）。", what, holderPid)}
		}
		// 存活探测说持锁者没了，但年龄还不够老——不回收（见 staleAge 的论证）。
		// 这道闸门只为「探测再次失效」兜底，所以它只能挡住回收，
		// 永远不会自己触发回收：一次运行中的长操作因此不可能被年龄误判成 stale。
		//
		// 两种「不回收」给两种措辞：年龄读不出来（stat 失败）和年龄不够老是
		// 不同的事实，混成一句话就会对用户谎报「才 0s 前创建」。
		holder := fmt.Sprintf("持锁进程 pid %d 看起来已不在", holderPid)
		if holderPid <= 0 {
			holder = "锁里读不出持锁进程 pid"
		}
		age, aged := lockFileAge(lockFile)
		switch {
		case !aged:
			return fmt.Errorf("项目锁 %s 已存在（%s，且读不出锁文件的年龄，无法判断它是不是崩溃残留）。"+
				"为避免与仍在运行的%s并发，本次不回收它；请确认没有%s在跑之后手动删除该文件。",
				lockFile, holder, what, what)
		case age < staleAge:
			return &lockError{sentinel: errLockYoung,
				msg: fmt.Sprintf("项目锁 %s 已存在（%s，但锁文件才 %s 前创建，不足 %s 的残留阈值）。"+
					"为避免与仍在运行的%s并发，本次不回收它；请确认没有%s在跑之后手动删除该文件。",
					lockFile, holder, age.Round(time.Second), staleAge, what, what)}
		}
		// 持锁进程确认已死且锁文件已老：删掉 stale 锁，再试一次原子创建。
		_ = os.Remove(lockFile)
	}
	return fmt.Errorf("无法获取%s锁，请重试。", what)
}

// errLockBusy / errLockYoung 是 acquireLockFile 的两种哨兵错误。
var (
	errLockBusy  = errors.New("lock busy")
	errLockYoung = errors.New("lock young")
)

// lockError 把「哨兵身份」与「用户可见文案」分开：Error() 只回业务消息，
// Is() 让 errors.Is 仍能识别 errLockBusy / errLockYoung。
//
// 不能拿 fmt.Errorf("%w：…", sentinel) 包：那会把内部的英文标识
// （lock busy / lock young）拼进用户读到的错误里。
type lockError struct {
	sentinel error
	msg      string
}

func (e *lockError) Error() string        { return e.msg }
func (e *lockError) Is(target error) bool { return target == e.sentinel }

// ablationLockStaleAge 是「一把锁有多老之后才允许按残留回收」。
//
// 它只可能**挡住**回收，永远不会自己触发回收（回收仍要求存活探测先说
// 「持锁者已死」），所以「一次运行中的长消融被年龄误判成 stale」这条误伤
// 在结构上就不可能发生——这条约束是选这个量级的唯一理由。
//
// 存在的意义是纯兜底：pidAlive 万一再次失效（Windows 上就曾恒为 false），
// 每个在用锁都会被当成残留删掉，两个消融并发进入、后者覆盖前者的暂存区。
// 消融是本工具唯一会批量移动/删除用户文件的操作，并发的代价远高于多等一会儿，
// 所以宁可挡错、不可放错。
//
// 量级取 1 小时：一次消融要哈希并搬走整个 `.specrune/`，正常在秒级到分钟级
// 收敛，1 小时有十倍以上的余量，即使磁盘极慢或仓库极大也远不到；而崩溃之后
// 最坏也只多挡一个小时，不会把项目永久锁死。
const ablationLockStaleAge = time.Hour

// lockFileAge 返回锁文件的年龄。取不到（文件已被删、stat 失败）时返回 false，
// 调用方按「不可信」处理——与存活探测同一个默认值方向：拿不准就不删。
func lockFileAge(lockFile string) (time.Duration, bool) {
	info, err := os.Stat(lockFile)
	if err != nil {
		return 0, false
	}
	age := time.Since(info.ModTime())
	if age < 0 {
		// 文件时间戳落在未来（时钟回拨、跨时区拷贝）。负年龄不是「很老」，
		// 归零让它落到「不够老」那一侧。
		return 0, true
	}
	return age, true
}

func releaseAblationLock(paths TransactionPaths) {
	releaseLockFile(paths.LockFile)
}

// releaseLockFile 释放一把锁：只删自己持有的那把。
//
// 只按 pid 判归属：能走到释放说明本进程持有这把锁，令牌在这里不提供额外
// 判据（对照「拿别人的锁来释放」这个真正的风险，pid 足够）。
//
// **删除要重试**：Windows 上 os.Remove 会因另一个进程正在读这把锁而失败——
// Go 的 os.ReadFile 打开的句柄不带 FILE_SHARE_DELETE，而等待方在锁被占用时会
// 反复读它做存活探测（acquireLockFile）。共享冲突是瞬时的（读只有微秒级），
// 短暂重试即可；不重试则锁文件残留，且它的 pid 指向仍在运行的持锁者**本人**，
// 该进程的下一次 acquire 会读到「自己还活着」而永远拿不回锁——实测在并发快照
// 索引写入（高频、紧循环）上必然踩到，在低频的消融上则几乎不显现。
func releaseLockFile(lockFile string) {
	raw, err := os.ReadFile(lockFile)
	if err != nil {
		return
	}
	holderPid, _ := parseLockHolder(string(raw))
	if holderPid != os.Getpid() {
		return
	}
	for range releaseLockRetries {
		err := os.Remove(lockFile)
		if err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(releaseLockRetryDelay)
	}
}

// releaseLockRetries / releaseLockRetryDelay 界定释放锁时对 os.Remove 的重试预算。
//
// 冲突窗口是「另一个进程读锁文件的微秒级时刻」，2ms×50 有极大余量；预算有界，
// 避免文件被真正占死时无限自旋。
const (
	releaseLockRetries    = 50
	releaseLockRetryDelay = 2 * time.Millisecond
)

// pidAlive 判断进程是否还活着。
//
// 之所以需要它：锁文件里记的是 pid，而一个崩掉的进程不会回来删自己的锁。
// 没有存活判定时，一次 ablate 崩溃会让这个项目永久无法再消融——用户看到的
// 是「已有另一个操作在进行中」，而那个操作早就不存在了。
// 探测本身按平台分文件（processalive_windows.go / processalive_unix.go），
// 因为两者的信号语义不可通约：Windows 上 os.Process.Signal 只实现 Kill，
// 「Signal(0) 探存活」在那里恒失败，实现放在同一文件里就只能靠 IsWindows()
// 分支把同一个错探针写两遍。
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return processAlive(pid)
}
