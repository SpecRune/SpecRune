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

	"specrune/internal/specrune/assets"
)

// skillsinstall.go 是 `specrune skills` 的数据层：scope 解析、落点矩阵、
// 受管清单与幂等的 install / remove / status。
//
// 技能正文只有一份权威来源（assets/skills）；共享根是真实文件所在，Claude /
// DSH 的额外落点优先用目录链接指向共享根，链接不可用时回退真实副本。
// 两种 scope 各有一份清单：
//
//   - 项目：<project>/.specrune/.state/skills.json，path 相对项目根；
//   - 全局：~/.agents/skills/.specrune-managed.json，path 相对共享根。
//
// 清单是所有权记录：删除只认清单内的路径，且只删哈希匹配的文件。用户改过的
// 文件保留并告警，--force 才覆盖/删除。清单外的文件永不碰。

const (
	// SkillsScopeGlobal 是默认 scope：技能落共享根，影响所有项目。
	SkillsScopeGlobal = "global"
	// SkillsScopeProject 是项目 scope：技能只落当前项目。
	SkillsScopeProject = "project"

	// SkillsManifestVersion 是技能清单的 schema 版本。
	SkillsManifestVersion = 1
	// ProjectSkillsManifestRel 是项目清单相对项目根的路径。
	ProjectSkillsManifestRel = DirWorkflow + "/" + DirState + "/skills.json"
	// GlobalSkillsManifestName 是全局清单文件名（位于全局共享根内）。
	GlobalSkillsManifestName = ".specrune-managed.json"
)

// SkillsAdapters 是 skills 子命令接受的宿主适配器标识。
var SkillsAdapters = []string{"opencode", "pi", "claude", "codex", "dsh"}

// SkillsExtra 是一个额外落点的描述。Mode 为 symlink / copy。
type SkillsExtra struct {
	Adapter string `json:"adapter"`
	Root    string `json:"root"`
	Mode    string `json:"mode,omitempty"`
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
}

// SkillsResult 是 skills 子命令的稳定输出。--json 的字段名是契约
// （req:cli-commands#skills-command-contract 的 skills 契约）：adapter / scope / sharedRoot /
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

// skillsGlobalRoot 返回全局共享技能根 ~/.agents/skills。
func skillsGlobalRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法确定用户家目录，不能定位全局技能目录")
	}
	return filepath.Join(home, ".agents", "skills"), nil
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

// ResolveSkillsTargets 按 adapter / scope 解析共享根与额外落点。
//
// DSH 不支持 project scope：矩阵规定纠正为 global，并输出实际 scope；
// 初始化阶段不静默改变用户意图，所以调用方必须把 Warnings 展示出来。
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
	projectRoot = NormalizeRepoRoot(projectRoot)

	t := &SkillsTargets{
		Adapter:        adapter,
		RequestedScope: scope,
		Scope:          scope,
		ProjectRoot:    projectRoot,
	}

	if adapter == "dsh" && scope == SkillsScopeProject {
		t.Scope = SkillsScopeGlobal
		t.Warnings = append(t.Warnings,
			"dsh 不支持 project scope，已按 global 安装（可通过 --skills-dir 指定 DSH 的技能目录）")
	}

	switch t.Scope {
	case SkillsScopeGlobal:
		root, rerr := skillsGlobalRoot()
		if rerr != nil {
			return nil, rerr
		}
		t.SharedRoot = root
	case SkillsScopeProject:
		t.SharedRoot = filepath.Join(projectRoot, filepath.FromSlash(SharedSkillDir))
	}

	addExtra := func(root string) {
		root = strings.TrimSpace(root)
		if root == "" {
			return
		}
		if abs, aerr := filepath.Abs(root); aerr == nil {
			root = abs
		}
		root = filepath.Clean(root)
		if sameSkillsPath(root, t.SharedRoot) {
			return
		}
		for _, ex := range t.ExtraRoots {
			if sameSkillsPath(ex.Root, root) {
				return
			}
		}
		t.ExtraRoots = append(t.ExtraRoots, SkillsExtra{Adapter: adapter, Root: root})
	}

	switch adapter {
	case "claude":
		if strings.TrimSpace(opts.SkillsDir) != "" {
			t.Warnings = append(t.Warnings, "--skills-dir 仅对 dsh 生效，已忽略")
		}
		if t.Scope == SkillsScopeGlobal {
			home, herr := os.UserHomeDir()
			if herr != nil {
				return nil, fmt.Errorf("无法确定用户家目录，不能定位 Claude 技能目录")
			}
			addExtra(filepath.Join(home, ".claude", "skills"))
		} else {
			addExtra(filepath.Join(projectRoot, ".claude", "skills"))
		}
	case "dsh":
		skillsDir := strings.TrimSpace(opts.SkillsDir)
		if skillsDir == "" {
			if dshHome := strings.TrimSpace(os.Getenv("DSH_HOME")); dshHome != "" {
				skillsDir = filepath.Join(dshHome, "skills")
			}
		}
		if skillsDir == "" {
			t.Warnings = append(t.Warnings,
				"未设置 --skills-dir 或 DSH_HOME，无法确定 DSH 的额外技能目录；只写共享根 "+t.SharedRoot)
		} else {
			addExtra(skillsDir)
		}
	default:
		if strings.TrimSpace(opts.SkillsDir) != "" {
			t.Warnings = append(t.Warnings, "--skills-dir 仅对 dsh 生效，已忽略")
		}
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
	return WriteFileAtomic(manifestPath, raw, 0o644)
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
		byKey[key] = SkillsExtra{Adapter: ex.Adapter, Root: root, Mode: ex.Mode}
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

// skillsManifestEmpty 判断清单是否已没有任何所有权记录。
func skillsManifestEmpty(m *SkillsManifest) bool {
	return m == nil || (len(m.Adapters) == 0 && len(m.Files) == 0 && len(m.Extras) == 0)
}

// skillFileKey 返回一个资产文件在清单里的键。
//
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
	if err := WriteFileAtomic(backup, raw, 0o644); err != nil {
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
	info, err := os.Stat(filepath.Join(projectRoot, DirWorkflow))
	if err != nil || !info.IsDir() {
		return fmt.Errorf("项目未初始化：%s 不存在。先运行 specrune init。", filepath.Join(projectRoot, DirWorkflow))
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
	if t.Scope == SkillsScopeProject {
		if err := ensureProjectSkillsRoot(t.ProjectRoot); err != nil {
			return nil, err
		}
	}

	manifestPath, err := SkillsManifestPath(t.Scope, t.ProjectRoot)
	if err != nil {
		return nil, err
	}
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

	res := newSkillsResult(t)
	if t.Scope == SkillsScopeProject {
		res.Warnings = append(res.Warnings, globalSkillsWarning(t.Adapter)...)
	}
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

	for _, skill := range assets.Skills() {
		key := skillFileKey(t.Scope, skill.Name, skill.Rel)
		abs := skillFilePath(t, skill.Name, skill.Rel)
		expectedHash := ComputeHash(skill.Content)

		info, lerr := lstatIfPresent(abs)
		if lerr != nil {
			return nil, lerr
		}
		if info == nil {
			if !opts.DryRun {
				if werr := WriteFileAtomic(abs, []byte(skill.Content), 0o644); werr != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", abs, werr)
				}
			}
			res.Created = append(res.Created, abs)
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
				if werr := WriteFileAtomic(abs, []byte(skill.Content), 0o644); werr != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", abs, werr)
				}
			}
			res.Updated = append(res.Updated, abs)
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
				if werr := WriteFileAtomic(abs, []byte(skill.Content), 0o644); werr != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", abs, werr)
				}
			}
			res.Updated = append(res.Updated, abs)
			fileIndex[key] = SkillsManifestFile{Path: key, SHA256: expectedHash}
			continue
		}
		res.Skipped = append(res.Skipped, abs)
		res.Kept = append(res.Kept, abs)
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("%s 与新版模板不同，本次保留（可能是你的修改或旧版安装）；加 --force 覆盖", skillDisplayPath(t, abs)))
	}

	manifest.Files = make([]SkillsManifestFile, 0, len(fileIndex))
	for _, f := range fileIndex {
		manifest.Files = append(manifest.Files, f)
	}

	extraIndex := make(map[string]SkillsExtra, len(manifest.Extras))
	for _, ex := range manifest.Extras {
		extraIndex[ex.Adapter+"\x00"+ex.Root] = ex
	}
	for _, extra := range t.ExtraRoots {
		modes := map[string]bool{}
		for _, skill := range assets.Skills() {
			shared := filepath.Join(t.SharedRoot, skill.Name)
			target := filepath.Join(extra.Root, skill.Name)
			mode, action, warnings, ierr := InstallSkillExtra(shared, target, opts.Force, opts.DryRun)
			if ierr != nil {
				return nil, ierr
			}
			res.Warnings = append(res.Warnings, warnings...)
			switch action {
			case "created":
				res.Created = append(res.Created, target)
			case "updated":
				res.Updated = append(res.Updated, target)
			case "skipped":
				res.Skipped = append(res.Skipped, target)
			}
			if mode != "" {
				modes[mode] = true
			}
		}
		extra.Mode = dominantSkillsMode(modes)
		extraIndex[extra.Adapter+"\x00"+extra.Root] = extra
		for i := range res.ExtraRoots {
			if sameSkillsPath(res.ExtraRoots[i].Root, extra.Root) {
				res.ExtraRoots[i].Mode = extra.Mode
			}
		}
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
	return res, nil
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

	manifestPath, err := SkillsManifestPath(t.Scope, t.ProjectRoot)
	if err != nil {
		return nil, err
	}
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

// removeSkillsExtraForTarget 清理一个额外落点下的全部受管技能。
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
	base, err := SkillsManifestBase(t.Scope, t.ProjectRoot)
	if err != nil {
		return "", err
	}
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
	manifestPath, err := SkillsManifestPath(t.Scope, t.ProjectRoot)
	if err != nil {
		return nil, err
	}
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
		mode, warns := inspectSkillsExtra(extra.Root, t.SharedRoot, manifest)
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

func inspectSkillsExtra(extraRoot, sharedRoot string, manifest *SkillsManifest) (string, []string) {
	var warnings []string
	modes := map[string]bool{}
	for _, name := range manifestSkillNames(manifest, "") {
		mode, valid, detail := InspectSkillInstall(filepath.Join(sharedRoot, name), filepath.Join(extraRoot, name))
		if mode != "" {
			modes[mode] = true
		}
		if valid {
			continue
		}
		warnings = append(warnings, fmt.Sprintf("%s: %s", filepath.Join(extraRoot, name), detail))
	}
	return dominantSkillsMode(modes), warnings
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

// duplicateSkillsWarning 报告同一技能同时出现在 global 与 project 两个 scope。
func duplicateSkillsWarning(projectRoot string) []string {
	projectManifest, projectOK, err := LoadSkillsManifest(ProjectSkillsManifestPath(projectRoot))
	if err != nil || !projectOK || projectManifest.Scope != SkillsScopeProject {
		return nil
	}
	globalRoot, gerr := skillsGlobalRoot()
	if gerr != nil {
		return nil
	}
	globalManifest, globalOK, gerr := LoadSkillsManifest(filepath.Join(globalRoot, GlobalSkillsManifestName))
	if gerr != nil || !globalOK {
		return nil
	}
	projectNames := manifestSkillNames(projectManifest, SharedSkillDir)
	globalNames := manifestSkillNames(globalManifest, "")
	var dup []string
	for _, name := range projectNames {
		if slices.Contains(globalNames, name) {
			dup = append(dup, name)
		}
	}
	if len(dup) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("同一技能同时装在 global 与 project 两处：%s（宿主可能看到重复技能；用 skills migrate 统一切换）",
		strings.Join(dup, ", "))}
}

// globalSkillsWarning 在 project scope 安装前检查全局受管技能。
//
// project 安装会新建项目清单，此时 duplicateSkillsWarning 还看不到它；必须
// 直接读全局清单，否则「global 与 project 同时存在」这条设计约束会静默通过。
func globalSkillsWarning(adapter string) []string {
	globalRoot, err := skillsGlobalRoot()
	if err != nil {
		return nil
	}
	globalManifest, ok, err := LoadSkillsManifest(filepath.Join(globalRoot, GlobalSkillsManifestName))
	if err != nil || !ok || len(globalManifest.Files) == 0 {
		return nil
	}
	return []string{fmt.Sprintf(
		"全局受管技能已存在（%s）；project scope 会与全局副本并存，宿主可能看到重复技能。"+
			"先运行 `specrune skills remove --adapter %s --scope global` 再装 project；"+
			"`specrune skills migrate` 是整机切换，会删除全局共享技能，其他项目也会失去它们。",
		globalRoot, adapter)}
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

// hasLegacyProjectSkills 判断项目里是否已有旧版 init 安装的共享技能。
//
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
