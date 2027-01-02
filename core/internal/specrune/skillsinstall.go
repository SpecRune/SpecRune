package specrune

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/specrune/assets"
)

// skillsinstall.go 是 `specrune skills` 的数据层：scope 解析、落点矩阵、
// 受管清单与幂等的 install / remove / status。
//
// 技能正文只有一份权威来源（assets/skills）；各目标根写入真实文件，
// 旧 DSH 额外落点只按链接/副本规则迁移清理。
// 两种 scope 各有一份清单：
//
//   - 项目：<project>/.specrune/.state/skills.json，path 相对项目根；
//   - 全局：各宿主原生目录下的 .specrune-managed.json，path 相对该目录。
//
// 清单是所有权记录：删除只认清单内的路径，且只删哈希匹配的文件。用户改过的
// 文件保留并告警，--force 才覆盖/删除。清单外的文件永不碰。

const (
	// SkillsScopeGlobal 是默认 scope：按宿主落原生全局目录，影响所有项目。
	SkillsScopeGlobal = "global"
	// SkillsScopeProject 是项目 scope：技能只落当前项目。
	SkillsScopeProject = "project"

	// SkillsManifestVersion 是技能清单的 schema 版本。
	SkillsManifestVersion = 1
	// ProjectSkillsManifestRel 是项目清单相对项目根的路径。
	ProjectSkillsManifestRel = disk.DirWorkflow + "/" + disk.DirState + "/skills.json"
	// GlobalSkillsManifestName 是全局清单文件名（位于全局共享根内）。
	GlobalSkillsManifestName = ".specrune-managed.json"
)

// SkillsAdapters 是 skills 子命令接受的宿主适配器标识。
var SkillsAdapters = []string{"opencode", "pi", "codex", "dsh"}

// SkillsExtra 是一个额外落点的描述。Mode 为 symlink / copy。
//
// Files 是复制形态落点的逐文件基线：我们上次写出或确认过的内容哈希，路径
// 相对落点根（技能名/文件）。副本文件仍等于基线就只是落后于共享根，可以
// 直接刷新；对不上才是用户改动。链接形态的落点没有它。
type SkillsExtra struct {
	Adapter string               `json:"adapter"`
	Root    string               `json:"root"`
	Mode    string               `json:"mode,omitempty"`
	Files   []SkillsManifestFile `json:"files,omitempty"`
}

// SkillsManifestFile 是清单里的一个受管文件。
type SkillsManifestFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// SkillsManifest 是项目 / 全局技能的受管清单。
type SkillsManifest struct {
	Version  int                  `json:"version"`
	Scope    string               `json:"scope"`
	Adapters []string             `json:"adapters"`
	Files    []SkillsManifestFile `json:"files"`
	Extras   []SkillsExtra        `json:"extras"`
}

// SkillsTargets 是一次 scope 解析后的落点矩阵。
type SkillsTargets struct {
	Adapter        string
	RequestedScope string
	Scope          string
	ProjectRoot    string
	SharedRoot     string
	ExtraRoots     []SkillsExtra
	Warnings       []string
}

// SkillsOptions 是 install / remove / status 的输入。
type SkillsOptions struct {
	Adapter   string
	Scope     string
	Dir       string
	SkillsDir string
	DryRun    bool
	Force     bool
	// PendingSkillWrites 是本次还将写出的共享根内容（键相对共享根），只影响
	// dry-run 的计划判定：计划要按写出后的共享根算，否则「共享根和副本一起
	// 落后」会被读成无事可做。InstallSkills 按资产表自己填；update 传本次将
	// 写出的模板文件。
	PendingSkillWrites SkillSharedSnapshot
	// SkipMissingLanding 为 true 时落点根目录不存在也不新建（update 用）：目录
	// 被删多半是有意卸载，自动升级不该把它装回来。skills install 是用户主动
	// 要装，保持新建。
	SkipMissingLanding bool
	// AddedSkills 是本次在共享根新建了 SKILL.md 的技能名（dry-run 下是计划）。
	// 额外落点里缺失的技能目录只有属于这里才新建，其余按用户删除处理。
	AddedSkills map[string]bool
	// AllowScopeOverlap 只给 skills migrate 使用：先写目标 scope，再删源。
	AllowScopeOverlap bool
}

// SkillsResult 是 skills 子命令的稳定输出。--json 的字段名是契约
// （req:skills-commands#skills-command-contract 的 skills 契约）：adapter / scope / sharedRoot /
// extraRoots / created / updated / skipped / removed / warnings。
type SkillsResult struct {
	Adapter    string        `json:"adapter"`
	Scope      string        `json:"scope"`
	SharedRoot string        `json:"sharedRoot"`
	ExtraRoots []SkillsExtra `json:"extraRoots"`
	Created    []string      `json:"created"`
	Updated    []string      `json:"updated"`
	Skipped    []string      `json:"skipped"`
	Removed    []string      `json:"removed"`
	// Refreshed 是复制形态额外落点里被对齐到共享根当前内容的副本文件。
	Refreshed []string `json:"refreshed,omitempty"`
	// Moved / Kept：moved 是 migrate 时源 scope 已删除（dry-run 下计划删除）
	// 的路径；kept 是 install 时因用户改动或非普通文件而未覆盖、migrate 时留在
	// 源 scope 的路径。
	Moved    []string `json:"moved"`
	Kept     []string `json:"kept"`
	Warnings []string `json:"warnings"`
	DryRun   bool     `json:"dryRun,omitempty"`
	Managed  bool     `json:"managed,omitempty"`
	Files    int      `json:"files,omitempty"`
	Missing  []string `json:"missing,omitempty"`
	Drifted  []string `json:"drifted,omitempty"`
}

// ProjectSkillsManifestPath 返回项目技能清单的绝对路径。
func ProjectSkillsManifestPath(projectRoot string) string {
	return filepath.Join(projectRoot, filepath.FromSlash(ProjectSkillsManifestRel))
}

// SkillsManifestPath 返回指定 scope 的技能清单路径。
func SkillsManifestPath(scope, projectRoot string) (string, error) {
	switch scope {
	case SkillsScopeGlobal:
		root, err := skillsGlobalRoot()
		if err != nil {
			return "", err
		}
		return filepath.Join(root, GlobalSkillsManifestName), nil
	case SkillsScopeProject:
		return ProjectSkillsManifestPath(projectRoot), nil
	default:
		return "", fmt.Errorf("未知的技能 scope: %q", scope)
	}
}

func skillsManifestPathForTargets(t *SkillsTargets) string {
	if t.Scope == SkillsScopeProject {
		return ProjectSkillsManifestPath(t.ProjectRoot)
	}
	return filepath.Join(t.SharedRoot, GlobalSkillsManifestName)
}

func skillsManifestBaseForTargets(t *SkillsTargets) string {
	if t.Scope == SkillsScopeProject {
		return t.ProjectRoot
	}
	return t.SharedRoot
}

// skillsGlobalRoot 是旧版跨宿主共享根，保留给 Codex 与旧清单迁移。
func skillsGlobalRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法确定用户家目录，不能定位全局技能目录")
	}
	return filepath.Join(home, ".agents", "skills"), nil
}

func skillsGlobalRootForAdapter(adapter string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法确定用户家目录，不能定位全局技能目录")
	}
	switch adapter {
	case "codex":
		return filepath.Join(home, ".agents", "skills"), nil
	case "pi":
		return filepath.Join(home, ".pi", "agent", "skills"), nil
	case "opencode":
		return filepath.Join(home, ".config", "opencode", "skills"), nil
	case "dsh":
		if dshHome := strings.TrimSpace(os.Getenv("DSH_HOME")); dshHome != "" {
			return filepath.Join(dshHome, "skills"), nil
		}
		return filepath.Join(home, ".dsh", "skills"), nil
	default:
		return "", fmt.Errorf("未知的技能 adapter: %q", adapter)
	}
}

func skillsGlobalRootForAdapterWithDir(adapter, skillsDir string) (string, error) {
	root, err := skillsGlobalRootForAdapter(adapter)
	if err != nil {
		return "", err
	}
	if adapter == "dsh" && strings.TrimSpace(skillsDir) != "" {
		root = strings.TrimSpace(skillsDir)
	}
	if abs, aerr := filepath.Abs(root); aerr == nil {
		root = abs
	}
	return filepath.Clean(root), nil
}

// NormalizeSkillsAdapter 校验并归一适配器名。
func NormalizeSkillsAdapter(adapter string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(adapter))
	if name == "" {
		return "", fmt.Errorf("缺少 --adapter（可选：%s）", strings.Join(SkillsAdapters, " / "))
	}
	if !slices.Contains(SkillsAdapters, name) {
		return "", fmt.Errorf("未知的 --adapter %q（可选：%s）", adapter, strings.Join(SkillsAdapters, " / "))
	}
	return name, nil
}

// ResolveSkillsTargets 按 adapter / scope 解析主落点。
//
// global 落各宿主原生用户目录；project 统一落项目 .agents/skills。
func ResolveSkillsTargets(opts SkillsOptions) (*SkillsTargets, error) {
	adapter, err := NormalizeSkillsAdapter(opts.Adapter)
	if err != nil {
		return nil, err
	}

	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope == "" {
		scope = SkillsScopeGlobal
	}
	if scope != SkillsScopeGlobal && scope != SkillsScopeProject {
		return nil, fmt.Errorf("未知的 --scope %q（可选：%s / %s）", opts.Scope, SkillsScopeGlobal, SkillsScopeProject)
	}

	projectRoot := strings.TrimSpace(opts.Dir)
	if projectRoot == "" {
		projectRoot, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	projectRoot, err = filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	projectRoot = disk.NormalizeRepoRoot(projectRoot)

	t := &SkillsTargets{
		Adapter:        adapter,
		RequestedScope: scope,
		Scope:          scope,
		ProjectRoot:    projectRoot,
	}

	switch t.Scope {
	case SkillsScopeGlobal:
		root, rerr := skillsGlobalRootForAdapterWithDir(adapter, opts.SkillsDir)
		if rerr != nil {
			return nil, rerr
		}
		t.SharedRoot = root
	case SkillsScopeProject:
		t.SharedRoot = filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir))
	}

	if adapter != "dsh" && strings.TrimSpace(opts.SkillsDir) != "" {
		t.Warnings = append(t.Warnings, "--skills-dir 仅对 dsh 生效，已忽略")
	}

	return t, nil
}

// LoadSkillsManifest 读取技能清单。第二返回值表示文件是否存在。
//
// 存在但解析失败必须报错，不能降级成空清单：空清单意味着「没有可删的所有权」，
// 静默覆盖一份读不懂的清单会把用户改动与其它 adapter 的记录一起抹掉。
func LoadSkillsManifest(manifestPath string) (*SkillsManifest, bool, error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var m SkillsManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, true, fmt.Errorf("%s 不是合法 JSON: %w", manifestPath, err)
	}
	if m.Version == 0 {
		m.Version = SkillsManifestVersion
	}
	if m.Version != SkillsManifestVersion {
		return nil, true, fmt.Errorf("%s 的 version=%d 不受支持（当前 %d）", manifestPath, m.Version, SkillsManifestVersion)
	}
	if m.Scope != "" && m.Scope != SkillsScopeGlobal && m.Scope != SkillsScopeProject {
		return nil, true, fmt.Errorf("%s 的 scope=%q 非法", manifestPath, m.Scope)
	}
	m.Adapters = sortedUniqueStrings(nil, m.Adapters...)
	m.Files = normalizeSkillsManifestFiles(m.Files)
	m.Extras = normalizeSkillsExtras(m.Extras)
	return &m, true, nil
}

// SaveSkillsManifest 原子写入技能清单。
func SaveSkillsManifest(manifestPath string, m *SkillsManifest) error {
	if m == nil {
		return fmt.Errorf("技能清单为空")
	}
	m.Version = SkillsManifestVersion
	m.Adapters = sortedUniqueStrings(nil, m.Adapters...)
	m.Files = normalizeSkillsManifestFiles(m.Files)
	m.Extras = normalizeSkillsExtras(m.Extras)
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return disk.WriteFileAtomic(manifestPath, raw, 0o644)
}

func normalizeSkillsManifestFiles(in []SkillsManifestFile) []SkillsManifestFile {
	byPath := make(map[string]SkillsManifestFile, len(in))
	for _, f := range in {
		p := toPosixPath(strings.TrimSpace(f.Path))
		if p == "" {
			continue
		}
		byPath[p] = SkillsManifestFile{Path: p, SHA256: strings.TrimSpace(f.SHA256)}
	}
	out := make([]SkillsManifestFile, 0, len(byPath))
	for _, f := range byPath {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func normalizeSkillsExtras(in []SkillsExtra) []SkillsExtra {
	byKey := make(map[string]SkillsExtra, len(in))
	for _, ex := range in {
		root := filepath.Clean(strings.TrimSpace(ex.Root))
		if root == "" || root == "." {
			continue
		}
		key := ex.Adapter + "\x00" + root
		byKey[key] = SkillsExtra{Adapter: ex.Adapter, Root: root, Mode: ex.Mode,
			Files: normalizeSkillsManifestFiles(ex.Files)}
	}
	out := make([]SkillsExtra, 0, len(byKey))
	for _, ex := range byKey {
		out = append(out, ex)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Adapter != out[j].Adapter {
			return out[i].Adapter < out[j].Adapter
		}
		return out[i].Root < out[j].Root
	})
	return out
}

func sortedUniqueStrings(base []string, values ...string) []string {
	out := append([]string(nil), base...)
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || slices.Contains(out, v) {
			continue
		}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func removeString(list []string, value string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v != value {
			out = append(out, v)
		}
	}
	return out
}

func skillsManifestEmpty(m *SkillsManifest) bool {
	return m == nil || (len(m.Adapters) == 0 && len(m.Files) == 0 && len(m.Extras) == 0)
}

// 全局清单的键相对共享根（specrune-next/SKILL.md），项目清单的键相对项目根
// （.agents/skills/specrune-next/SKILL.md）。
func skillFileKey(scope, skill, rel string) string {
	if scope == SkillsScopeProject {
		return SharedSkillDir + "/" + skill + "/" + rel
	}
	return skill + "/" + rel
}

func skillFilePath(target *SkillsTargets, skill, rel string) string {
	if target.Scope == SkillsScopeProject {
		return filepath.Join(target.ProjectRoot, filepath.FromSlash(skillFileKey(target.Scope, skill, rel)))
	}
	return filepath.Join(target.SharedRoot, filepath.FromSlash(skillFileKey(target.Scope, skill, rel)))
}

// skillDisplayPath 把告警里的绝对路径缩成项目根（项目 scope）或共享根
// （全局 scope）下的相对路径。created / updated 等结果数组仍保留绝对路径，
// 只有给人看的告警用短路径。
func skillDisplayPath(t *SkillsTargets, abs string) string {
	base := t.ProjectRoot
	if t.Scope == SkillsScopeGlobal {
		base = t.SharedRoot
	}
	rel, err := filepath.Rel(base, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return abs
	}
	return filepath.ToSlash(rel)
}

// backupSkillFile 在 --force 覆盖用户改动前留一份副本。就地 .bak 而不是
// 另建备份目录：用户要拿自己的改动和新模板对照时，文件就在旁边。已有 .bak
// 时追加序号，不覆盖上一次备份。
func backupSkillFile(abs string, raw []byte) (string, error) {
	backup := abs + ".bak"
	for i := 1; ; i++ {
		_, err := os.Lstat(backup)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return "", err
		}
		backup = fmt.Sprintf("%s.bak.%d", abs, i)
	}
	if err := disk.WriteFileAtomic(backup, raw, 0o644); err != nil {
		return "", err
	}
	return backup, nil
}

// SkillsManifestBase 返回清单里相对路径的基准目录。
func SkillsManifestBase(scope, projectRoot string) (string, error) {
	if scope == SkillsScopeProject {
		return projectRoot, nil
	}
	return skillsGlobalRoot()
}

func newSkillsResult(t *SkillsTargets) *SkillsResult {
	res := &SkillsResult{
		Adapter:    t.Adapter,
		Scope:      t.Scope,
		SharedRoot: t.SharedRoot,
		// 稳定字段里的数组必须始终是 []，不能是 null：消费方按数组解析时
		// null 与 [] 是两种类型。ExtraRoots 在无额外落点时会为空，同样保持 []。
		ExtraRoots: append([]SkillsExtra{}, t.ExtraRoots...),
		Created:    []string{},
		Updated:    []string{},
		Skipped:    []string{},
		Removed:    []string{},
		Refreshed:  []string{},
		Moved:      []string{},
		Kept:       []string{},
		Warnings:   append([]string{}, t.Warnings...),
	}
	return res
}

// ensureProjectSkillsRoot 要求 project scope 的目标目录已经初始化。
//
// 插件安装器层也会做同样的前置检查；CLI 直调时同样 fail-closed，避免在任意
// 目录里凭空创建 .specrune/.state/skills.json。
func ensureProjectSkillsRoot(projectRoot string) error {
	info, err := os.Stat(filepath.Join(projectRoot, disk.DirWorkflow))
	if err != nil || !info.IsDir() {
		return fmt.Errorf("项目未初始化：%s 不存在。先运行 specrune init。", filepath.Join(projectRoot, disk.DirWorkflow))
	}
	return nil
}

func projectScopeOverlapError(adapter, skillsDir string) error {
	var roots []string
	addRoot := func(root string) {
		for _, existing := range roots {
			if sameSkillsPath(existing, root) {
				return
			}
		}
		roots = append(roots, root)
	}
	nativeRoot, nativeErr := skillsGlobalRootForAdapterWithDir(adapter, "")
	if nativeErr == nil {
		addRoot(nativeRoot)
	}
	if legacyRoot, err := skillsGlobalRoot(); err == nil {
		addRoot(legacyRoot)
	}
	customRoot := ""
	if adapter == "dsh" && strings.TrimSpace(skillsDir) != "" {
		if root, err := skillsGlobalRootForAdapterWithDir(adapter, skillsDir); err == nil {
			customRoot = root
			addRoot(root)
		}
	}
	for _, root := range roots {
		manifest, ok, err := LoadSkillsManifest(filepath.Join(root, GlobalSkillsManifestName))
		if err != nil {
			return fmt.Errorf("读取全局技能清单失败: %w", err)
		}
		if ok && len(manifest.Files) > 0 && slices.Contains(manifest.Adapters, adapter) {
			if customRoot != "" && sameSkillsPath(root, customRoot) {
				return fmt.Errorf("adapter %s 的全局受管技能已存在（%s）；同一宿主在同一项目只启用一种 scope。"+
					"先运行 `specrune skills remove --adapter %s --scope global --skills-dir %q`，或迁移后再装 project",
					adapter, root, adapter, strings.TrimSpace(skillsDir))
			}
			if nativeErr == nil && sameSkillsPath(root, nativeRoot) {
				return fmt.Errorf("adapter %s 的全局受管技能已存在（%s）；同一宿主在同一项目只启用一种 scope。"+
					"先运行 `specrune skills remove --adapter %s --scope global`，或迁移后再装 project",
					adapter, root, adapter)
			}
			return fmt.Errorf("adapter %s 的旧全局受管技能已存在（%s）；同一宿主在同一项目只启用一种 scope。"+
				"先运行 `specrune skills migrate --scope project`，或运行 `specrune skills install --adapter %s --scope global` 将旧安装迁到原生目录后再移除并安装 project",
				adapter, root, adapter)
		}
	}
	return nil
}

func privateProjectSkillWarnings(projectRoot string) []string {
	roots := []string{
		filepath.Join(projectRoot, ".pi", "skills"),
		filepath.Join(projectRoot, ".opencode", "skills"),
		filepath.Join(projectRoot, ".dsh", "skills"),
	}
	var warnings []string
	for _, root := range roots {
		for _, skill := range assets.Skills() {
			if skill.Rel != "SKILL.md" {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, skill.Name, "SKILL.md")); err == nil {
				warnings = append(warnings, fmt.Sprintf(
					"宿主私有项目技能 %s 会覆盖共享 .agents/skills 的同名技能；请保留一份或确认优先级",
					filepath.Join(root, skill.Name)))
			}
		}
	}
	return warnings
}

func prepareLegacyGlobalExtra(t *SkillsTargets, opts SkillsOptions, res *SkillsResult) error {
	if t.Scope != SkillsScopeGlobal || t.Adapter == "codex" {
		return nil
	}
	legacyRoot, err := skillsGlobalRoot()
	if err != nil || sameSkillsPath(t.SharedRoot, legacyRoot) {
		return nil
	}
	legacyManifest, ok, err := LoadSkillsManifest(filepath.Join(legacyRoot, GlobalSkillsManifestName))
	if err != nil || !ok {
		return err
	}
	for _, extra := range legacyManifest.Extras {
		if extra.Adapter != t.Adapter {
			continue
		}
		info, lerr := lstatIfPresent(extra.Root)
		if lerr != nil {
			return lerr
		}
		if info == nil {
			continue
		}
		sameAsLegacy := false
		if extraInfo, serr := os.Stat(extra.Root); serr == nil {
			if legacyInfo, lerr := os.Stat(legacyRoot); lerr == nil && os.SameFile(extraInfo, legacyInfo) {
				sameAsLegacy = true
			}
		}
		if info.Mode()&os.ModeSymlink != 0 || sameAsLegacy {
			if !opts.DryRun {
				if rerr := os.Remove(extra.Root); rerr != nil {
					return rerr
				}
			}
			res.Removed = append(res.Removed, extra.Root)
			continue
		}
		removed, kept, warnings, rerr := removeSkillsExtraForTarget(extra.Root, legacyRoot, opts.Force, opts.DryRun)
		if rerr != nil {
			return rerr
		}
		res.Removed = append(res.Removed, removed...)
		res.Warnings = append(res.Warnings, warnings...)
		if kept {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s 中仍有受保护文件，迁移后按同名文件规则处理", extra.Root))
		}
	}
	return nil
}

func cleanupLegacyGlobalAdapter(t *SkillsTargets, opts SkillsOptions, res *SkillsResult) error {
	if t.Scope != SkillsScopeGlobal || t.Adapter == "codex" {
		return nil
	}
	legacyRoot, err := skillsGlobalRoot()
	if err != nil || sameSkillsPath(t.SharedRoot, legacyRoot) {
		return nil
	}
	legacyManifestPath := filepath.Join(legacyRoot, GlobalSkillsManifestName)
	legacyManifest, ok, err := LoadSkillsManifest(legacyManifestPath)
	if err != nil || !ok {
		return err
	}
	hadAdapter := slices.Contains(legacyManifest.Adapters, t.Adapter)
	hadExtra := false
	var keptExtras []SkillsExtra
	for _, extra := range legacyManifest.Extras {
		if extra.Adapter == t.Adapter {
			hadExtra = true
			if !sameSkillsPath(extra.Root, t.SharedRoot) {
				if info, _ := lstatIfPresent(extra.Root); info != nil {
					keptExtras = append(keptExtras, extra)
				}
			}
			continue
		}
		keptExtras = append(keptExtras, extra)
	}
	if !hadAdapter && !hadExtra {
		return nil
	}
	legacyManifest.Extras = keptExtras
	legacyManifest.Adapters = removeString(legacyManifest.Adapters, t.Adapter)

	if len(legacyManifest.Adapters) == 0 {
		var keptFiles []SkillsManifestFile
		for _, f := range legacyManifest.Files {
			if err := ValidateManagedRelativePath(f.Path); err != nil {
				res.Warnings = append(res.Warnings, err.Error())
				keptFiles = append(keptFiles, f)
				continue
			}
			abs := filepath.Join(legacyRoot, filepath.FromSlash(f.Path))
			if !withinPath(abs, legacyRoot) {
				res.Warnings = append(res.Warnings, fmt.Sprintf("旧技能路径逃出 %s: %s，保留", legacyRoot, f.Path))
				keptFiles = append(keptFiles, f)
				continue
			}
			info, lerr := lstatIfPresent(abs)
			if lerr != nil {
				return lerr
			}
			if info == nil {
				continue
			}
			if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s 不是受管技能文件，保留", abs))
				keptFiles = append(keptFiles, f)
				continue
			}
			raw, rerr := os.ReadFile(abs)
			if rerr != nil {
				return rerr
			}
			if !opts.Force && ComputeHash(string(raw)) != f.SHA256 {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s 内容已被改动，保留；--force 才删除", abs))
				keptFiles = append(keptFiles, f)
				continue
			}
			if !opts.DryRun {
				if rerr := os.Remove(abs); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
					return rerr
				}
			}
			res.Removed = append(res.Removed, abs)
		}
		legacyManifest.Files = keptFiles
		if len(keptFiles) > 0 {
			legacyManifest.Adapters = []string{t.Adapter}
		}
	}
	if opts.DryRun {
		return nil
	}
	if skillsManifestEmpty(legacyManifest) {
		if rerr := os.Remove(legacyManifestPath); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			return rerr
		}
	} else if serr := SaveSkillsManifest(legacyManifestPath, legacyManifest); serr != nil {
		return serr
	}
	return nil
}

// InstallSkills 把当前版本的技能资产装到目标 scope。
//
// 幂等：内容一致的文件计入 skipped；内容不同的已有文件默认保留并告警，
// --force 才覆盖。额外落点优先建目录链接，失败回退复制。
func InstallSkills(opts SkillsOptions) (*SkillsResult, error) {
	t, err := ResolveSkillsTargets(opts)
	if err != nil {
		return nil, err
	}
	res := newSkillsResult(t)
	res.DryRun = opts.DryRun
	if t.Scope == SkillsScopeProject {
		if !opts.AllowScopeOverlap {
			if err := projectScopeOverlapError(t.Adapter, opts.SkillsDir); err != nil {
				return nil, err
			}
		}
		if err := ensureProjectSkillsRoot(t.ProjectRoot); err != nil {
			return nil, err
		}
		res.Warnings = append(res.Warnings, privateProjectSkillWarnings(t.ProjectRoot)...)
	} else if err := prepareLegacyGlobalExtra(t, opts, res); err != nil {
		return nil, err
	}

	manifestPath := skillsManifestPathForTargets(t)
	manifest, exists, err := LoadSkillsManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("读取技能清单失败: %w", err)
	}
	if !exists {
		manifest = &SkillsManifest{Version: SkillsManifestVersion, Scope: t.Scope}
	}
	if manifest.Scope != "" && manifest.Scope != t.Scope {
		return nil, fmt.Errorf("%s 的 scope=%q 与本次 %q 不一致；请先移除旧清单或改用对应 scope", manifestPath, manifest.Scope, t.Scope)
	}
	manifest.Scope = t.Scope
	manifest.Adapters = sortedUniqueStrings(manifest.Adapters, t.Adapter)

	fileIndex := make(map[string]SkillsManifestFile, len(manifest.Files))
	for _, f := range manifest.Files {
		fileIndex[f.Path] = f
	}
	// v0.9 之前 init/update 直接管理技能，所有权记在项目的
	// .template-hashes.json 里；那时还没有 .state/skills.json。没有技能清单
	// 的旧项目升级时，项目清单是「旧版模板、用户没改过」的唯一基线。
	// 没有它，所有模板内容变过的技能都会被当成用户改动，逼用户 --force。
	legacyHashes := TemplateHashes{}
	if t.Scope == SkillsScopeProject {
		if hashes, state := LoadManifest(t.ProjectRoot); state == ManifestOK {
			legacyHashes = hashes
		}
	}

	if !opts.DryRun {
		if err := os.MkdirAll(t.SharedRoot, 0o755); err != nil {
			return nil, err
		}
	}

	// 旧清单没有逐文件基线；共享根被覆盖之前的内容是判断「副本没被改过」
	// 的一次性证据，必须在写共享根之前读到。
	var sharedSnapshot SkillSharedSnapshot
	if len(t.ExtraRoots) > 0 {
		if sharedSnapshot, err = SnapshotSkillShared(t.SharedRoot); err != nil {
			return nil, err
		}
	}
	// 证据只活在本次进程里：先固化进清单，刷新写到一半中断后重跑才拿得到。
	// 固化不了不阻断安装，退回一次性证据（见 bootstrapExtraBaselines）。
	if !opts.DryRun {
		warns, berr := bootstrapExtraBaselines(manifestPath, manifest, projectGuardRoot(t), sharedSnapshot)
		if berr != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("技能副本基线没有固化，没有基线的副本本次只能凭覆盖前的共享根内容刷新: %v", berr))
		}
		res.Warnings = append(res.Warnings, warns...)
	}
	// willWrite 只给 dry-run 用：共享根不会被真写，副本刷新的计划得按「写完
	// 之后的共享根」判定。用户改动被保留的文件不写，也不进这里。
	var willWrite SkillSharedSnapshot
	planWrite := func(skill assets.SkillFile) {
		if opts.DryRun {
			if willWrite == nil {
				willWrite = SkillSharedSnapshot{}
			}
			willWrite[skill.Name+"/"+skill.Rel] = skill.Content
		}
	}

	// added 是本次在共享根新建了 SKILL.md 的技能名：额外落点里缺失的技能目录
	// 只有属于这里才新建（见 installSkillsExtraRoot）。dry-run 下同样是计划。
	added := map[string]bool{}
	currentKeys := map[string]bool{}

	for _, skill := range assets.Skills() {
		key := skillFileKey(t.Scope, skill.Name, skill.Rel)
		currentKeys[key] = true
		abs := skillFilePath(t, skill.Name, skill.Rel)
		expectedHash := ComputeHash(skill.Content)

		info, lerr := lstatIfPresent(abs)
		if lerr != nil {
			return nil, lerr
		}
		if info == nil {
			if !opts.DryRun {
				if werr := disk.WriteFileAtomic(abs, []byte(skill.Content), 0o644); werr != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", abs, werr)
				}
			}
			res.Created = append(res.Created, abs)
			planWrite(skill)
			if skill.Rel == "SKILL.md" {
				added[skill.Name] = true
			}
			fileIndex[key] = SkillsManifestFile{Path: key, SHA256: expectedHash}
			continue
		}

		if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			if !opts.Force {
				res.Skipped = append(res.Skipped, abs)
				res.Kept = append(res.Kept, abs)
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("%s 已存在且不是普通文件（可能是用户自己的技能或链接），保留；--force 才覆盖", skillDisplayPath(t, abs)))
				continue
			}
			if !opts.DryRun {
				if rerr := os.RemoveAll(abs); rerr != nil {
					return nil, rerr
				}
				if werr := disk.WriteFileAtomic(abs, []byte(skill.Content), 0o644); werr != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", abs, werr)
				}
			}
			res.Updated = append(res.Updated, abs)
			planWrite(skill)
			fileIndex[key] = SkillsManifestFile{Path: key, SHA256: expectedHash}
			continue
		}

		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil, rerr
		}
		currentHash := ComputeHash(string(raw))
		if currentHash == expectedHash {
			res.Skipped = append(res.Skipped, abs)
			fileIndex[key] = SkillsManifestFile{Path: key, SHA256: expectedHash}
			continue
		}
		// 清单里的哈希是「我们上次写的内容」；磁盘与它一致说明用户没改过，
		// 只是模板升级了，直接覆盖。清单缺失时项目级 .template-hashes.json
		// 兜底。两处都对不上才是用户改动，默认保留。
		baseline := fileIndex[key].SHA256
		if baseline == "" {
			baseline = legacyHashes[key]
		}
		oursUnmodified := baseline != "" && baseline == currentHash
		if opts.Force || oursUnmodified {
			if opts.Force && !oursUnmodified && !opts.DryRun {
				backup, berr := backupSkillFile(abs, raw)
				if berr != nil {
					return nil, fmt.Errorf("覆盖 %s 前备份失败: %w", abs, berr)
				}
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("%s 已按 --force 覆盖，原内容备份为 %s", skillDisplayPath(t, abs), skillDisplayPath(t, backup)))
			}
			if !opts.DryRun {
				if werr := disk.WriteFileAtomic(abs, []byte(skill.Content), 0o644); werr != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", abs, werr)
				}
			}
			res.Updated = append(res.Updated, abs)
			planWrite(skill)
			fileIndex[key] = SkillsManifestFile{Path: key, SHA256: expectedHash}
			continue
		}
		res.Skipped = append(res.Skipped, abs)
		res.Kept = append(res.Kept, abs)
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("%s 与新版模板不同，本次保留（可能是你的修改或旧版安装）；加 --force 覆盖", skillDisplayPath(t, abs)))
	}
	if err := pruneStaleManagedSkillFiles(t, res, fileIndex, currentKeys, legacyHashes, opts.Force, opts.DryRun); err != nil {
		return nil, err
	}

	manifest.Files = make([]SkillsManifestFile, 0, len(fileIndex))
	for _, f := range fileIndex {
		manifest.Files = append(manifest.Files, f)
	}
	opts.PendingSkillWrites = willWrite
	opts.AddedSkills = added

	extraIndex := make(map[string]SkillsExtra, len(manifest.Extras))
	for _, ex := range manifest.Extras {
		extraIndex[ex.Adapter+"\x00"+ex.Root] = ex
	}
	for _, extra := range t.ExtraRoots {
		key := extra.Adapter + "\x00" + extra.Root
		recorded := extraIndex[key]
		// 清单是可以被改写的数据文件：project scope 下一条指向项目外的 root
		// 不能因为在清单里就获得写入授权。
		if t.Scope == SkillsScopeProject {
			rel, rerr := filepath.Rel(t.ProjectRoot, extra.Root)
			if rerr != nil {
				return nil, rerr
			}
			if _, aerr := AssertSafeManagedPath(t.ProjectRoot, filepath.ToSlash(rel)); aerr != nil {
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("额外落点 %s 不可写（%v），本次跳过", extra.Root, aerr))
				extraIndex[key] = recorded
				continue
			}
		}
		updated, warns, ierr := installSkillsExtraRoot(t, res,
			SkillsExtra{Adapter: extra.Adapter, Root: extra.Root, Mode: recorded.Mode, Files: recorded.Files},
			sharedSnapshot, opts)
		if ierr != nil {
			return nil, ierr
		}
		res.Warnings = append(res.Warnings, warns...)
		for i := range res.ExtraRoots {
			if sameSkillsPath(res.ExtraRoots[i].Root, extra.Root) {
				res.ExtraRoots[i].Mode = updated.Mode
				res.ExtraRoots[i].Files = updated.Files
			}
		}
		extraIndex[key] = updated
	}
	manifest.Extras = manifest.Extras[:0]
	for _, ex := range extraIndex {
		manifest.Extras = append(manifest.Extras, ex)
	}

	if !opts.DryRun {
		if skillsManifestEmpty(manifest) {
			if err := os.Remove(manifestPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		} else if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
			return nil, err
		}
	}
	if t.Scope == SkillsScopeGlobal {
		if err := cleanupLegacyGlobalAdapter(t, opts, res); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// pruneStaleManagedSkillFiles 清理清单里已不再由当前资产分发的受管文件：
// 默认只删除磁盘内容仍等于清单基线的普通文件；用户改过的保留并告警，--force 才删除。
func pruneStaleManagedSkillFiles(t *SkillsTargets, res *SkillsResult, fileIndex map[string]SkillsManifestFile, currentKeys map[string]bool, legacyHashes TemplateHashes, force, dryRun bool) error {
	var stale []string
	for key := range fileIndex {
		if !currentKeys[key] {
			stale = append(stale, key)
		}
	}
	slices.Sort(stale)
	dirsToPrune := map[string]bool{}
	for _, key := range stale {
		entry := fileIndex[key]
		abs, aerr := skillManifestAbs(t, key)
		if aerr != nil {
			res.Warnings = append(res.Warnings, aerr.Error())
			continue
		}
		dirsToPrune[managedSkillDir(t, key, abs)] = true
		info, lerr := lstatIfPresent(abs)
		if lerr != nil {
			return lerr
		}
		if info == nil {
			delete(fileIndex, key)
			continue
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("%s 是已不再分发的受管技能路径但不是普通文件，保留", abs))
			continue
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return rerr
		}
		baseline := entry.SHA256
		if baseline == "" && t.Scope == SkillsScopeProject {
			baseline = legacyHashes[key]
		}
		modified := baseline == "" || ComputeHash(string(raw)) != baseline
		if modified && !force {
			res.Skipped = append(res.Skipped, abs)
			res.Kept = append(res.Kept, abs)
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("%s 是已不再分发技能的受管文件但已被改动，保留；--force 才删除", skillDisplayPath(t, abs)))
			continue
		}
		if !dryRun {
			if rerr := os.Remove(abs); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return rerr
			}
		}
		res.Removed = append(res.Removed, abs)
		delete(fileIndex, key)
	}
	if !dryRun {
		dirs := make([]string, 0, len(dirsToPrune))
		for dir := range dirsToPrune {
			dirs = append(dirs, dir)
		}
		slices.Sort(dirs)
		for _, dir := range dirs {
			removeEmptyTree(dir)
		}
	}
	return nil
}

func managedSkillDir(t *SkillsTargets, key, abs string) string {
	rel := key
	base := t.SharedRoot
	if t.Scope == SkillsScopeProject {
		rel = strings.TrimPrefix(key, SharedSkillDir+"/")
		base = filepath.Join(t.ProjectRoot, filepath.FromSlash(SharedSkillDir))
	}
	skill, _, _ := strings.Cut(rel, "/")
	if skill == "" {
		return filepath.Dir(abs)
	}
	return filepath.Join(base, skill)
}

func dominantSkillsMode(modes map[string]bool) string {
	if len(modes) == 0 {
		return ""
	}
	if len(modes) == 1 {
		for mode := range modes {
			return mode
		}
	}
	return "mixed"
}

// installSkillsExtraRoot 把一个额外落点根下的全部技能目录对齐到共享根，返回
// 落点的新描述与告警；写入与保留计入 res。
func installSkillsExtraRoot(t *SkillsTargets, res *SkillsResult, recorded SkillsExtra, snapshot SkillSharedSnapshot, opts SkillsOptions) (SkillsExtra, []string, error) {
	updated := SkillsExtra{Adapter: recorded.Adapter, Root: recorded.Root}
	var warnings []string
	rootLabel := skillDisplayPath(t, recorded.Root)
	// 落点级判定先于逐技能判定：落点根目录已不存在时，update 不重建，skills
	// install 照常新建——整个落点没了不等于逐个技能被删，其下全部技能都算新增。
	rootInfo, err := lstatIfPresent(recorded.Root)
	if err != nil {
		return updated, warnings, err
	}
	landingIsNew := rootInfo == nil
	if landingIsNew {
		if opts.SkipMissingLanding {
			// 目录被删多半是有意卸载，自动升级不该把它装回来。清单条目原样
			// 保留，skills install 仍可重建。
			return recorded, append(warnings,
				fmt.Sprintf("额外落点 %s 已不存在，不重建；需要时运行 specrune skills install", rootLabel)), nil
		}
		recorded.Files = nil
	}
	recordFiles := func(name string, files []SkillsManifestFile) {
		for _, f := range files {
			updated.Files = append(updated.Files, SkillsManifestFile{Path: name + "/" + f.Path, SHA256: f.SHA256})
		}
	}
	modes := map[string]bool{}
	for _, name := range assetSkillNames() {
		target := filepath.Join(recorded.Root, name)
		// 技能目录级判定先于逐文件：目录不在时，只有「本次新增的技能」才新建——
		// 整个落点是新的，或共享根里它的 SKILL.md 是本次新建。其余按用户删除：
		// 记录里有它的文件说明装过；链接形态从不记文件，分不出「没装成」与
		// 「被删」，同样按被删处理。不补回，基线原样带回，--force 才重建。
		info, err := lstatIfPresent(target)
		if err != nil {
			return updated, warnings, err
		}
		if info == nil && !opts.Force && !landingIsNew && !opts.AddedSkills[name] {
			recordFiles(name, skillExtraFilesFor(recorded.Files, name))
			res.Kept = append(res.Kept, target)
			warnings = append(warnings, fmt.Sprintf("%s/%s 技能目录已被删除，未补回；skills install --force 才重建", rootLabel, name))
			continue
		}
		out, err := InstallSkillExtra(
			filepath.Join(t.SharedRoot, name), target,
			skillExtraFilesFor(recorded.Files, name), skillSnapshotFor(snapshot, name),
			skillSnapshotFor(opts.PendingSkillWrites, name),
			opts.Force, opts.DryRun)
		if err != nil {
			return updated, warnings, err
		}
		warnings = append(warnings, out.Warnings...)
		for _, w := range out.FileWarnings {
			warnings = append(warnings, rootLabel+"/"+w)
		}
		switch out.Action {
		case "created":
			res.Created = append(res.Created, target)
		case "updated":
			res.Updated = append(res.Updated, target)
		default:
			res.Skipped = append(res.Skipped, target)
		}
		res.Refreshed = append(res.Refreshed, out.Refreshed...)
		if out.Kept {
			res.Kept = append(res.Kept, target)
		}
		if out.Mode != "" {
			modes[out.Mode] = true
		}
		if out.Mode != SkillsModeCopy {
			continue
		}
		recordFiles(name, out.Files)
	}
	updated.Mode = dominantSkillsMode(modes)
	return updated, warnings, nil
}

// skillExtraFilesFor 取某个技能目录的逐文件基线（路径相对技能目录）。
func skillExtraFilesFor(files []SkillsManifestFile, name string) []SkillsManifestFile {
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
		if !withinPath(extra.Root, projectRoot) {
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
		if t.Scope == SkillsScopeProject && !withinPath(extra.Root, t.ProjectRoot) {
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
			info, lerr := lstatIfPresent(abs)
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
	if !withinPath(abs, base) {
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
		res.Warnings = append(res.Warnings, duplicateSkillsWarning(t.ProjectRoot)...)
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
		info, lerr := lstatIfPresent(abs)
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
	res.Warnings = append(res.Warnings, duplicateSkillsWarning(t.ProjectRoot)...)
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
	for _, name := range manifestSkillNames(manifest, "") {
		mode, valid, _, detail := InspectSkillInstallWithBaseline(
			filepath.Join(sharedRoot, name), filepath.Join(extra.Root, name),
			skillExtraFilesFor(extra.Files, name))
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
		if projectRoot != "" && !withinPath(extra.Root, projectRoot) {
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
		info, err := lstatIfPresent(target)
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

// manifestSkillNames 返回清单里的技能名。projectPrefix 为空时按传入 scope 的
// 清单键推导；调用方也可显式传 SharedSkillDir 前缀。
func manifestSkillNames(m *SkillsManifest, projectPrefix string) []string {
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

func duplicateSkillsWarning(projectRoot string) []string {
	projectManifest, projectOK, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot))
	if err != nil || !projectOK || projectManifest.Scope != SkillsScopeProject {
		return nil
	}
	projectNames := manifestSkillNames(projectManifest, SharedSkillDir)
	var warnings []string
	for _, adapter := range SkillsAdapters {
		globalRoot, gerr := skillsGlobalRootForAdapter(adapter)
		if gerr != nil {
			continue
		}
		globalManifest, globalOK, gerr := LoadSkillsManifest(filepath.Join(globalRoot, GlobalSkillsManifestName))
		if gerr != nil || !globalOK {
			continue
		}
		globalNames := manifestSkillNames(globalManifest, "")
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
		if rerr != nil || !withinPath(abs, projectRoot) {
			continue
		}
		if _, aerr := AssertSafeManagedPath(projectRoot, filepath.ToSlash(rel)); aerr != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %v，保留", abs, aerr))
			continue
		}
		info, lerr := lstatIfPresent(abs)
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
		if !withinPath(extra.Root, projectRoot) {
			continue
		}
		rootRel, rerr := filepath.Rel(projectRoot, extra.Root)
		if rerr != nil {
			continue
		}
		out.Dirs = append(out.Dirs, filepath.ToSlash(rootRel))
		for _, name := range manifestSkillNames(manifest, SharedSkillDir) {
			target := filepath.Join(extra.Root, name)
			info, lerr := lstatIfPresent(target)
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
				if rerr == nil && withinPath(target, projectRoot) {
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
					fi, ferr := lstatIfPresent(abs)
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
					if rerr == nil && withinPath(abs, projectRoot) {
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
		if !withinPath(abs, projectRoot) || sameSkillsPath(abs, projectRoot) {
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
func hasLegacyProjectSkills(projectRoot string) bool {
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
	// 与 withinPath 同理：macOS 的 /var 指向 /private/var，不解析会把同一个
	// 目录判成两个。
	aa, bb = resolveExistingPrefix(aa), resolveExistingPrefix(bb)
	if IsWindows() {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}
