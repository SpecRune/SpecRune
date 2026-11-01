package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// ScanSpecLayers 扫描某个包下的规范层（子目录），排除 guides。
func ScanSpecLayers(repoRoot, pkg string) []string {
	target := SpecDir(repoRoot, pkg)
	entries, err := os.ReadDir(target)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != DirGuides {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// PackageInfo 是一个包的结构化信息。
type PackageInfo struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Type        string   `json:"type"`
	Default     bool     `json:"default"`
	SpecLayers  []string `json:"specLayers"`
	IsSubmodule bool     `json:"isSubmodule"`
	IsGitRepo   bool     `json:"isGitRepo"`
	OutOfScope  bool     `json:"outOfScope,omitempty"`
}

// PackagesInfo 收集包信息；单仓库模式返回 nil。
func PackagesInfo(repoRoot string, cfg *Config, contextKey string) []PackageInfo {
	pkgs := cfg.Packages()
	if pkgs == nil {
		return nil
	}
	names := make([]string, 0, len(pkgs))
	for name := range pkgs {
		names = append(names, name)
	}
	sort.Strings(names)

	scope := resolveScopeSet(cfg, repoRoot, pkgs, contextKey)
	var out []PackageInfo
	for _, name := range names {
		pc := pkgs[name]
		info := PackageInfo{
			Name:        name,
			Path:        pc.Path,
			Type:        pc.Type,
			Default:     pc.IsDefault,
			SpecLayers:  ScanSpecLayers(repoRoot, name),
			IsSubmodule: pc.Type == "submodule",
			IsGitRepo:   pc.Git,
		}
		if scope != nil {
			_, in := scope[name]
			info.OutOfScope = !in
		}
		out = append(out, info)
	}
	return out
}

// PackageScopeUsesSession 表示包范围是否依赖当前任务。固定的有效包列表、
// 全量范围与单仓库不需要会话身份；空/无效列表沿用活跃任务的回退语义。
func PackageScopeUsesSession(cfg *Config) bool {
	pkgs := cfg.Packages()
	if len(pkgs) == 0 {
		return false
	}
	switch scope := cfg.SpecScope().(type) {
	case string:
		return scope == "active_task"
	case []any:
		for _, item := range scope {
			if name, ok := item.(string); ok && hasPkg(pkgs, name) {
				return false
			}
		}
		return true
	}
	return false
}

// resolveScopeSet 把 spec_scope 配置解析成允许的包名集合；nil 表示全量。
//
// 这是本项目对上游的一处增强：默认聚焦活跃任务所属包，
// 把跨包全量扫描留给显式配置。
func resolveScopeSet(cfg *Config, repoRoot string, pkgs map[string]PackageConfig, contextKey string) map[string]struct{} {
	raw := cfg.SpecScope()
	if raw == nil {
		return nil
	}
	def := cfg.DefaultPackage()
	taskPkg := ""
	if PackageScopeUsesSession(cfg) {
		taskPkg = ReadActiveTaskPackage(repoRoot, contextKey)
	}
	switch v := raw.(type) {
	case string:
		if v != "active_task" {
			return nil
		}
		switch {
		case taskPkg != "" && hasPkg(pkgs, taskPkg):
			return setOf(taskPkg)
		case def != "" && hasPkg(pkgs, def):
			return setOf(def)
		}
		return nil
	case []any:
		out := map[string]struct{}{}
		for _, item := range v {
			if s, ok := item.(string); ok && hasPkg(pkgs, s) {
				out[s] = struct{}{}
			}
		}
		if len(out) > 0 {
			return out
		}
		if taskPkg != "" && hasPkg(pkgs, taskPkg) {
			return setOf(taskPkg)
		}
		if def != "" && hasPkg(pkgs, def) {
			return setOf(def)
		}
		return nil
	}
	return nil
}

func hasPkg(pkgs map[string]PackageConfig, name string) bool {
	_, ok := pkgs[name]
	return ok
}

func setOf(name string) map[string]struct{} { return map[string]struct{}{name: {}} }

// ReadActiveTaskPackage 读取指定会话活跃任务的 package 字段，不重新读取环境。
func ReadActiveTaskPackage(repoRoot, contextKey string) string {
	active := ResolveActiveTask(repoRoot, contextKey)
	if active.TaskRef == "" {
		return ""
	}
	t, err := LoadTask(mustAbs(repoRoot, active.TaskRef))
	if err != nil || t == nil {
		return ""
	}
	return t.Package
}

// RenderPackagesSection 生成注入文本里的 `## PACKAGES` 段落。
func RenderPackagesSection(repoRoot string, cfg *Config, contextKey string) string {
	info := PackagesInfo(repoRoot, cfg, contextKey)
	lines := []string{"## PACKAGES"}

	if len(info) == 0 {
		lines = append(lines, "(single-repo mode)")
		if layers := ScanSpecLayers(repoRoot, ""); len(layers) > 0 {
			lines = append(lines, "Spec layers: "+strings.Join(layers, ", "))
		}
		return strings.Join(lines, "\n")
	}

	for _, pkg := range info {
		layers := ""
		if len(pkg.SpecLayers) > 0 {
			layers = "  [" + strings.Join(pkg.SpecLayers, ", ") + "]"
		}
		tags := ""
		if pkg.IsSubmodule {
			tags += "  (submodule)"
		}
		if pkg.IsGitRepo {
			tags += "  (git repo)"
		}
		if pkg.Default {
			tags += "  *"
		}
		lines = append(lines, fmt.Sprintf("- %-16s %-20s%s%s", pkg.Name, pkg.Path, layers, tags))
	}
	if def := cfg.DefaultPackage(); def != "" {
		lines = append(lines, "Default package: "+def)
	}
	return strings.Join(lines, "\n")
}

// GetPackagesText 生成 `--mode packages` 的完整输出。
func GetPackagesText(repoRoot string, cfg *Config, contextKey string) string {
	info := PackagesInfo(repoRoot, cfg, contextKey)
	if len(info) == 0 {
		lines := []string{"Single-repo project (no packages configured)", ""}
		if layers := ScanSpecLayers(repoRoot, ""); len(layers) > 0 {
			lines = append(lines, "Spec layers: "+strings.Join(layers, ", "))
		}
		return strings.Join(lines, "\n")
	}

	lines := []string{"## PACKAGES", ""}
	for _, pkg := range info {
		title := "### " + pkg.Name
		if pkg.Default {
			title += " (default)"
		}
		if pkg.Type != "local" {
			title += " [" + pkg.Type + "]"
		}
		if pkg.IsGitRepo {
			title += " [git repo]"
		}
		if pkg.OutOfScope {
			title += " (out of scope)"
		}
		lines = append(lines, title)
		lines = append(lines, "Path: "+pkg.Path)
		if len(pkg.SpecLayers) > 0 {
			lines = append(lines, "Spec layers: "+strings.Join(pkg.SpecLayers, ", "))
			for _, layer := range pkg.SpecLayers {
				lines = append(lines, fmt.Sprintf("  - .specrune/spec/%s/%s/index.md", pkg.Name, layer))
			}
		} else {
			lines = append(lines, "Spec: not configured")
		}
		lines = append(lines, "")
	}

	if info, err := os.Stat(SpecDir(repoRoot, DirGuides)); err == nil && info.IsDir() {
		lines = append(lines, "### Shared Guides (always included)")
		lines = append(lines, "Path: .specrune/spec/guides/index.md")
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// ListSpecs 列出全部规范文件及其元数据（控制台的规范覆盖视图用）。
func ListSpecs(repoRoot string, cfg *Config, pkg string) []SpecFile {
	var out []SpecFile
	targets := []string{SpecDir(repoRoot, "")}
	if pkg != "" {
		targets = []string{SpecDir(repoRoot, pkg)}
	}
	for _, base := range targets {
		_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".md") {
				return nil
			}
			sf := LoadSpecFile(repoRoot, path)
			out = append(out, sf)
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// =============================================================================
// init 时的包声明落盘
// =============================================================================

// packagesLineRe 匹配 config.yaml 顶层的 `packages:` 行。
//
// 判决条件是「已经声明过就什么都不做」：用户手写的包声明比任何探测结果都
// 准确，重复 init 不该把它覆盖成探测值。
var packagesLineRe = regexp.MustCompile(`(?m)^packages\s*:`)

// SubmodulePaths 解析 `.gitmodules`，返回 path → name。
//
// 只在 init 时用来给包声明标 `type: submodule`，所以不追求完整实现：读的是
// `[submodule "x"]` 段与其中的 `path = ...` 两行。解析不出来时返回空，而不是
// 报错——一个格式怪异的 `.gitmodules` 不该让 init 失败。
func SubmodulePaths(repoRoot string) map[string]string {
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".gitmodules"))
	if err != nil {
		return nil
	}
	out := map[string]string{}
	name := ""
	for line := range strings.SplitSeq(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if m := submoduleHeaderRe.FindStringSubmatch(t); m != nil {
			name = m[1]
			continue
		}
		if name != "" && strings.HasPrefix(t, "path") {
			if _, v, ok := strings.Cut(t, "="); ok {
				if p := normalizePkgPath(v); p != "" && p != "." {
					out[p] = name
				}
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var submoduleHeaderRe = regexp.MustCompile(`^\[submodule\s+"([^"]+)"\]`)

// normalizePkgPath 归一化包路径：去掉 `./` 前缀与结尾斜杠，分隔符统一成 `/`。
func normalizePkgPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	p = strings.TrimPrefix(p, "./")
	return strings.TrimRight(p, "/")
}

// isGitRepoDir 判断某个包目录里有自己的 `.git`。
//
// `.git` 既可能是目录（普通仓库）也可能是文件（worktree / submodule 的
// gitdir 指针），两种都算。
func isGitRepoDir(abs string) bool {
	_, err := os.Stat(filepath.Join(abs, ".git"))
	return err == nil
}

// EnsureMonorepoConfig 把包声明写进 `.specrune/config.yaml`。
//
// 为什么必须写：`--package` 只影响 init 铺哪些目录，而读取侧
// （`context --mode packages`、`task create --package`、构建期校验）走的是
// config.yaml 的 `packages:`。两边不一致的症状是「init 出来的规范目录有
// api/，但 task create --package api 说这个包不存在」。
//
// 与上游同样**追加而不是重写**：config.yaml 是用户的文件，他们已经写进去的
// 注释与取值都要保住。
func EnsureMonorepoConfig(repoRoot string, packages map[string]string) error {
	if len(packages) == 0 {
		return nil
	}
	cfgPath := filepath.Join(WorkflowDir(repoRoot), FileConfig)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		// 配置还没落盘（init 的调用顺序变化）：这里什么都不做，
		// 让 init 自己的写入步骤去建它，而不是抢先生成一份半成品。
		return nil
	}
	content := string(raw)
	if packagesLineRe.MatchString(content) {
		return nil
	}

	submodules := SubmodulePaths(repoRoot)
	names := make([]string, 0, len(packages))
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)

	lines := []string{"", "# Auto-detected monorepo packages", "packages:"}
	defaultPkg := ""
	for _, name := range names {
		dir := SanitizePkgName(name)
		if dir == "" {
			continue
		}
		p := normalizePkgPath(packages[name])
		lines = append(lines, "  "+dir+":")
		lines = append(lines, "    path: "+p)
		if _, ok := submodules[p]; ok {
			lines = append(lines, "    type: submodule")
		} else if p != "" && isGitRepoDir(filepath.Join(repoRoot, filepath.FromSlash(p))) {
			lines = append(lines, "    git: true")
		}
		// 默认包取第一个非 submodule 的包：submodule 常常是一个只读的
		// 外部仓库，把新任务默认记到它名下是错的方向。
		if _, isSub := submodules[p]; defaultPkg == "" && !isSub {
			defaultPkg = dir
		}
	}
	if defaultPkg != "" {
		lines = append(lines, "default_package: "+defaultPkg)
	}

	out := strings.TrimRight(content, " \t\r\n") + "\n" + strings.Join(lines, "\n") + "\n"
	return WriteFileAtomic(cfgPath, []byte(out), 0o644)
}
