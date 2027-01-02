package session

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/task"
)

// ScanSpecLayers 扫描某个包下的规范层（子目录），排除 guides。
func ScanSpecLayers(repoRoot, pkg string) []string {
	target := disk.SpecDir(repoRoot, pkg)
	entries, err := os.ReadDir(target)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != disk.DirGuides {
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
func PackagesInfo(repoRoot string, cfg *config.Config, contextKey string) []PackageInfo {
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
func PackageScopeUsesSession(cfg *config.Config) bool {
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
func resolveScopeSet(cfg *config.Config, repoRoot string, pkgs map[string]config.PackageConfig, contextKey string) map[string]struct{} {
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

func hasPkg(pkgs map[string]config.PackageConfig, name string) bool {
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
	t, err := task.LoadTask(mustAbs(repoRoot, active.TaskRef))
	if err != nil || t == nil {
		return ""
	}
	return t.Package
}

// RenderPackagesSection 生成注入文本里的 `## PACKAGES` 段落。
func RenderPackagesSection(repoRoot string, cfg *config.Config, contextKey string) string {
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
func GetPackagesText(repoRoot string, cfg *config.Config, contextKey string) string {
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

	if info, err := os.Stat(disk.SpecDir(repoRoot, disk.DirGuides)); err == nil && info.IsDir() {
		lines = append(lines, "### Shared Guides (always included)")
		lines = append(lines, "Path: .specrune/spec/guides/index.md")
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
