package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// SpecFile 是一个规范文件的元数据与正文。
//
// json tag 是硬契约：本结构经 ListSpecs 序列化给 specs --json（控制台删除后
// （v0.4.0）这是唯一序列化出口）。本结构不落盘，磁盘格式契约另见
// .specrune/spec/backend/disk-format.md。
// 漂移在运行时才暴露（--json 消费方拿到错误键名），而不是编译错误。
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

	// BodyLines / Headings 是「这份文件有多厚」的两个分量，供 specs 输出提示
	// 「标题多、内容薄」的文件。它们只是可读信号，不参与任何闸门。
	//
	// 口径写死在这里而不是调用方：jscompat 之外不该出现第二套「怎么数行」的
	// 近似实现，而厚度只有一处消费方（CLI 展示）。
	BodyLines int `json:"bodyLines"`
	Headings  int `json:"headings"`

	// AbsPath 只供进程内使用：序列化出去没有收益，还平白泄露本机目录
	// 布局，这里显式排除。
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
	// 路径推导包名与层，两种布局都要支持：
	//
	//   单仓库（本仓）：.specrune/spec/<layer>/<file>.md        → Layer = parts[2]
	//   monorepo：      .specrune/spec/<pkg>/<layer>/<file>.md  → Package = parts[2]、Layer = parts[3]
	//
	// 旧守卫 `len(parts) >= 5` 按五段布局写成，而单仓库只切出四段，整个推导块
	// **永不执行**、Layer/Package 恒空（`specs` 列表的层列永远为空）；旧内层
	// `>= 6` 阈值又把五段 monorepo 误判成单仓库（Layer 取到包名、Package 恒空）。
	// monorepo 布局由 SpecDir(root, pkg) 拼出、disk-format.md 明写它是包名与层的
	// 推导来源，是活的用户场景，不能删。
	if parts := strings.Split(rel, "/"); len(parts) >= 4 && parts[0] == DirWorkflow && parts[1] == DirSpec {
		if len(parts) >= 5 {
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
	sf.BodyLines, sf.Headings = specDensity(body)

	if sf.IsIndex {
		sf.IndexRefs = parseIndexRefs(rel, body)
	}
	return sf
}

// specDensity 返回一份规范正文的「厚度」两个分量：实质正文行数与标题数。
//
// 存在的理由是规格的失效形态之一不是写错而是写空——一堆小标题各带一句话，
// 看起来结构完整、实际没有可执行内容，而且每轮注入都要付全额成本。单看字节数
// 发现不了它（标题本身就够占字节），所以要一个和标题数挂钩的口径。
//
// 计数规则刻意保守，宁可高估厚度也不误报薄文件：
//   - 围栏代码块整体算正文（里面的每一行都可能承载契约，例如签名）；
//   - 表格行不算正文（表格通常依附于上方的规则句，重复计会把表格型文件夸大）；
//   - 空行、标题行、纯注释行不算。
func specDensity(body string) (bodyLines, headings int) {
	inFence := false
	for raw := range strings.SplitSeq(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			if line != "" {
				bodyLines++
			}
			continue
		}
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "## "), strings.HasPrefix(line, "### "),
			strings.HasPrefix(line, "#### "):
			headings++
			continue
		case strings.HasPrefix(line, "# "):
			continue
		case strings.HasPrefix(line, "|"), strings.HasPrefix(line, "<!--"):
			continue
		}
		bodyLines++
	}
	return bodyLines, headings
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
			// `文件清单` 是中文层（backend/index.md 的 `## 文件清单 {#file-inventory}`）里
			// 指南表的标题；漏认它会让该层的 IndexRefs 恒为空——index-ref 检查与孤儿
			// 检测双双静默失效（见 req:backend/cli-command-surface 之外的本任务 design.md）。
			inSection = strings.Contains(lower, "index") || strings.Contains(lower, "指南") ||
				strings.Contains(lower, "guidelines") || strings.Contains(trimmed, "文件清单")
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
