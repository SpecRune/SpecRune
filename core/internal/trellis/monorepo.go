package trellis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// =============================================================================
// monorepo 探测（init 交互的「建议清单」来源）
// =============================================================================
//
// DetectMonorepoPackages 只做**提案**：从常见清单文件里找出候选包，展示给
// 用户确认后才进入 InitParams.Packages。漏判的代价是用户退回 `--package`
// 显式声明，所以解析器按「便宜且准」取舍，不追上游的全集。
//
// ponytail: 上游还有 Cargo workspace / uv workspace / polyrepo 兜底三类
// 解析器；本实现只做 go.work / .gitmodules / pnpm-workspace.yaml /
// package.json workspaces 四种。glob 展开用 filepath.Glob，`**` 不支持
// （按字面匹配自然落空）——不为此引入 doublestar 依赖。

// DetectMonorepoPackages 从仓库根探测 monorepo 包。
//
// 返回 name→path：path 是相对仓库根、'/' 分隔的目录；name 取目录基名，
// 冲突时退化为整条路径换 '-'。结果按 path 排序保证稳定；探测不到返回 nil。
func DetectMonorepoPackages(root string) map[string]string {
	byPath := map[string]bool{}
	var paths []string

	add := func(p string) {
		p = normalizeRelDir(p)
		if p == "" || p == "." || byPath[p] {
			return
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil || !info.IsDir() {
			return
		}
		byPath[p] = true
		paths = append(paths, p)
	}

	for _, p := range detectGoWorkUses(root) {
		add(p)
	}
	for _, p := range detectGitmodulesPaths(root) {
		add(p)
	}
	for _, p := range detectPnpmWorkspaceGlobs(root) {
		for _, d := range expandWorkspaceGlobs(root, p) {
			add(d)
		}
	}
	for _, p := range detectNpmWorkspaces(root) {
		for _, d := range expandWorkspaceGlobs(root, p) {
			add(d)
		}
	}

	if len(paths) == 0 {
		return nil
	}
	sort.Strings(paths)

	out := make(map[string]string, len(paths))
	taken := map[string]bool{}
	for _, p := range paths {
		name := filepath.Base(p)
		if taken[name] {
			// 两个包基名撞车（如 services/api 与 ui/api）：用整条路径当
			// 名字，保证 config.yaml 里的键唯一。
			name = strings.ReplaceAll(p, "/", "-")
		}
		taken[name] = true
		out[name] = p
	}
	return out
}

// normalizeRelDir 把清单里的路径统一成相对仓库根、'/' 分隔的干净目录。
// 绝对路径与越出仓库根的路径一律丢弃——探测只对仓库内布局有意义。
func normalizeRelDir(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, "\"'")
	p = strings.TrimPrefix(p, "./")
	p = filepath.ToSlash(filepath.Clean(p))
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || filepath.IsAbs(p) {
		return ""
	}
	return p
}

// expandWorkspaceGlobs 展开单个 workspace glob。
//
// 无元字符的模式按普通目录对待；带 `*` 的走 filepath.Glob 并只留目录。
// 展开失败或无命中的模式安静跳过——清单里常见暂时不存在的占位 glob。
func expandWorkspaceGlobs(root, pattern string) []string {
	pattern = normalizeRelDir(pattern)
	if pattern == "" {
		return nil
	}
	if !strings.ContainsAny(pattern, "*?[") {
		return []string{pattern}
	}
	matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
	if err != nil {
		return nil
	}
	var out []string
	for _, m := range matches {
		if info, err := os.Stat(m); err != nil || !info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(root, m)
		if err != nil {
			continue
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out
}

// detectGoWorkUses 解析 go.work 的 use 指令（块形式与单行形式都认）。
func detectGoWorkUses(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		return nil
	}
	var out []string
	inBlock := false
	for _, line := range strings.Split(string(data), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			continue
		case line == "use (":
			inBlock = true
		case inBlock && line == ")":
			inBlock = false
		case inBlock:
			out = append(out, line)
		case strings.HasPrefix(line, "use "):
			out = append(out, strings.TrimSpace(strings.TrimPrefix(line, "use ")))
		}
	}
	return out
}

// detectGitmodulesPaths 解析 .gitmodules 里各子模块的 path 字段。
func detectGitmodulesPaths(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, ".gitmodules"))
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "path") {
			if _, val, ok := strings.Cut(line, "="); ok {
				out = append(out, val)
			}
		}
	}
	return out
}

// detectPnpmWorkspaceGlobs 解析 pnpm-workspace.yaml 的 packages 列表。
//
// 只认最常见形状：`packages:` 之后的 `- "glob"` 行。完整的 YAML 子集解析
// 不必要——这份文件的官方结构就是这一个键。
func detectPnpmWorkspaceGlobs(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "pnpm-workspace.yaml"))
	if err != nil {
		return nil
	}
	var out []string
	inPackages := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(line, "packages:") {
			inPackages = true
			continue
		}
		if inPackages {
			// 缩进结束（新的顶层键）→ 列表结束。
			if line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				inPackages = false
				continue
			}
			if strings.HasPrefix(trimmed, "- ") {
				out = append(out, strings.TrimPrefix(trimmed, "- "))
			}
		}
	}
	return out
}

// detectNpmWorkspaces 解析 package.json 的 workspaces 字段（字符串数组形）。
//
// yarn v2 的对象形 `{ "packages": [...] }` 不认——那批仓库要么迁移回
// 数组形，要么走 --package。
func detectNpmWorkspaces(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return nil
	}
	var pkg struct {
		Workspaces []string `json:"workspaces"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil
	}
	return pkg.Workspaces
}
