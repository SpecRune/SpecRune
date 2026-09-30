package trellis

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// SpecFile 是一个规范文件的元数据与正文。
//
// json tag 是硬契约：本结构会直接序列化给控制台的 /api/specs，
// 键名契约以 .trellis/spec/backend/console-api.md 为唯一锚点（需求规格 §18.2；
// 前端已迁出至 github.com/52mzd/SpecRune，fork 侧按该锚点对齐）；
// 漂移在运行时才暴露「规范覆盖视图显示空白」这类症状，而不是编译错误。
type SpecFile struct {
	// Path 是仓库内 POSIX 相对路径
	Path           string `json:"path"`
	Package        string `json:"package,omitempty"`
	Layer          string `json:"layer,omitempty"`
	Title          string `json:"title,omitempty"`
	IsIndex        bool   `json:"isIndex"`
	Bytes          int    `json:"bytes"`
	Content        string `json:"content"`
	HasFrontmatter bool   `json:"hasFrontmatter"`
	// Scope / Globs / Tags / Priority / Always 来自可选 frontmatter。
	// 上游的规范文件没有 frontmatter，所以这些字段全部是可选的增强：
	// 缺失时用「路径推导」兜底，行为与上游一致。
	Scope    string   `json:"scope,omitempty"`
	Globs    []string `json:"globs,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Priority int      `json:"priority,omitempty"`
	Always   bool     `json:"always,omitempty"`
	// IndexRefs 是 index.md 的 Guidelines Index 表里指向的子文件（仓库相对路径）
	IndexRefs []string `json:"indexRefs,omitempty"`

	// AbsPath 只供进程内使用：把它序列化给浏览器没有收益，
	// 还平白泄露本机目录布局，这里显式排除（需求规格 §18.2）。
	AbsPath string `json:"-"`
}

var (
	mdLinkRe    = regexp.MustCompile(`\]\(\.?/?([^)]+\.md)\)`)
	skipTableRe = regexp.MustCompile(`^\|\s*\[`)
)

// LoadSpecFile 读取并解析一个规范文件。
func LoadSpecFile(repoRoot, absPath string) SpecFile {
	rel, err := filepath.Rel(repoRoot, absPath)
	if err != nil {
		rel = absPath
	}
	rel = filepath.ToSlash(rel)

	sf := SpecFile{Path: rel, AbsPath: absPath}
	// 路径推导包名与层：.trellis/spec/<pkg>/<layer>/<file>.md
	if parts := strings.Split(rel, "/"); len(parts) >= 5 && parts[0] == DirWorkflow && parts[1] == DirSpec {
		if len(parts) >= 6 {
			sf.Package = parts[2]
			sf.Layer = parts[3]
		} else {
			sf.Layer = parts[2]
		}
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return sf
	}
	content := string(raw)
	sf.Bytes = len(raw)

	body := content
	if meta, rest, ok := ParseFrontmatter(content); ok {
		sf.HasFrontmatter = true
		body = rest
		if s, ok := meta["scope"].(string); ok {
			sf.Scope = strings.TrimSpace(s)
		}
		sf.Globs = stringsFromAny(meta["globs"])
		sf.Tags = stringsFromAny(meta["tags"])
		if n, ok := toInt(meta["priority"]); ok {
			sf.Priority = n
		}
		if v, ok := meta["always"]; ok {
			sf.Always = IsTrueConfigValue(v)
		}
	}
	sf.Content = body
	sf.IsIndex = filepath.Base(absPath) == FileRepoIndex
	sf.Title = firstHeading(body)

	if sf.IsIndex {
		sf.IndexRefs = parseIndexRefs(rel, body)
	}
	return sf
}

// firstHeading 取正文里第一个 `# ` 标题。
func firstHeading(body string) string {
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(after)
		}
	}
	return ""
}

// parseIndexRefs 从 index.md 的表格里抽出被引用的规范文件路径。
//
// 上游的约定是 index.md 用 markdown 链接指向同层的其它规范文件
// （见 `## Guidelines Index` 表）。这些引用就是「这个层有哪些规范」的
// 权威清单，比目录扫描更能反映作者意图。
func parseIndexRefs(indexRel, body string) []string {
	dir := filepath.Dir(indexRel)
	seen := map[string]struct{}{}
	var out []string

	inSection := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			lower := strings.ToLower(trimmed)
			inSection = strings.Contains(lower, "index") || strings.Contains(lower, "指南") ||
				strings.Contains(lower, "guidelines")
			continue
		}
		if !inSection {
			continue
		}
		if !skipTableRe.MatchString(trimmed) {
			continue
		}
		for _, m := range mdLinkRe.FindAllStringSubmatch(trimmed, -1) {
			target := strings.TrimSpace(m[1])
			if strings.HasPrefix(target, "http") {
				continue
			}
			p := filepath.ToSlash(filepath.Join(dir, target))
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func stringsFromAny(v any) []string {
	list, ok := v.([]any)
	if !ok {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return []string{strings.TrimSpace(s)}
		}
		return nil
	}
	var out []string
	for _, item := range list {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
