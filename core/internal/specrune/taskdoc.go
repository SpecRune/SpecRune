package specrune

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// 正文文档的三段固定名字。在线模式下它们不是本地文件，而是远端 issue body 的分节；
// 本地 md 同名文件（prd.md/design.md/implement.md）只在本地模式存在。
const (
	DocPRD       = "prd"
	DocDesign    = "design"
	DocImplement = "implement"
)

// DocNames 是正文文档的固定顺序，也是渲染分节时的顺序。
var DocNames = []string{DocPRD, DocDesign, DocImplement}

// ValidDocName 报告 name 是否是已知的正文文档名。
func ValidDocName(name string) bool {
	return slices.Contains(DocNames, name)
}

// DocSectionMarker 返回分节起始标记行。
//
// 分节而不是评论：三平台的评论语义不一（Azure work item comments 历史上是 HTML），
// 而 body 只有一次 Update、单一路径可测。
func DocSectionMarker(name string) string { return "<!-- specrune:" + name + " -->" }

// TaskDocLocalPath 返回任务目录下的同名 md 文件（本地模式的权威）。
func TaskDocLocalPath(repoRoot, slug, name string) string {
	return filepath.Join(disk.TasksDir(repoRoot), slug, name+".md")
}

// TaskDocCacheRel 返回正文缓存的仓库相对路径（在线模式，gitignored）。
//
// 放 `.runtime/` 而不是 `.state/`：这是「远端现在长什么样」的临时快照，
// 删掉只丢一次抓取，下一次 --refresh 就重建；`.state/` 存的是要长期看的观测数据。
func TaskDocCacheRel(repoRoot, slug string) string {
	abs := TaskDocCachePath(repoRoot, slug)
	if rel, err := filepath.Rel(repoRoot, abs); err == nil {
		return filepath.ToSlash(rel)
	}
	return abs
}

// TaskDocCachePath 返回正文缓存的绝对路径。
func TaskDocCachePath(repoRoot, slug string) string {
	return filepath.Join(repoRoot, disk.DirWorkflow, disk.DirRuntime, disk.DirTasks, slug, "body.md")
}

// CachedBody 是远端 issue body 的本地缓存。缓存是只读快照：任何命令都不得
// 以缓存内容反推权威（写回远端必须显式 push）。
type CachedBody struct {
	Source  string // 形如 github:owner/repo#12
	Fetched string // RFC3339 抓取时间
	Hash    string // sha256:<hex>，对规范化后的 body
	Body    string
}

// BodyHash 返回规范化后 body 的 sha256 指纹，用于漂移检测。
func BodyHash(body string) string {
	sum := sha256.Sum256([]byte(NormalizeBody(body)))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// NormalizeBody 抹平换行与行尾空白差异，让跨平台抓取得到同一指纹。
func NormalizeBody(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// TaskCachedBody 返回属于当前关联 issue 的正文缓存。
//
// Source 与 meta.tracker 不符（任务 re-link 过）视为没有缓存：旧 issue 的正文
// 绝不能当作新 issue 的现状或写入基底。
func TaskCachedBody(repoRoot string, t *TaskInfo) (*CachedBody, bool) {
	cached, ok := ReadCachedBody(repoRoot, t.DirName)
	if !ok {
		return nil, false
	}
	if ref, _ := t.Meta()["tracker"].(string); ref != "" && cached.Source != "" && cached.Source != ref {
		return nil, false
	}
	return cached, true
}

// taskHasTrackerIssue 判断任务的正文字段只存在于远端 issue（已关联具体号码）。
//
// 这是「残留 md 不得当权威」的判据：在线模式只对这类任务封杀本地 md。仓库切到
// 在线模式时老的本地任务还没关联任何 issue，它们的 md 仍然是正文——不能一起封杀。
func taskHasTrackerIssue(t *TaskInfo) bool {
	if t == nil {
		return false
	}
	ref, _ := t.Meta()["tracker"].(string)
	return strings.Contains(ref, "#")
}

// taskHasPRD 判断任务是否有可读的需求正文。
//
// 本地模式看 prd.md；在线模式看正文缓存里的 prd 分节（并校验缓存来源就是当前
// 关联的 issue）。在线任务的 prd.md 本来就不存在，拿 fileExists 当判据会让注入的
// SESSION CONTEXT 告诉 agent「这个任务没有 PRD」——它只是不在本地。
func taskHasPRD(repoRoot string, t *TaskInfo) bool {
	if t == nil {
		return false
	}
	// 在线模式只封杀「已关联具体 issue」的任务：仓库切到 online 但还没关联 issue
	// 的老任务，本地 md 仍是它的正文，照旧算有 PRD（与注入、拆分同一判据）。
	if repoRoot != "" && config.IsOnlineTracker(repoRoot) && taskHasTrackerIssue(t) {
		cached, ok := TaskCachedBody(repoRoot, t)
		if !ok {
			return false
		}
		_, has := DocSection(cached.Body, DocPRD)
		return has
	}
	return disk.FileExists(t.PRDPath())
}

// ReadCachedBody 读正文缓存。缺失或损坏都返回 ok=false——缓存可删、可重建，
// 读不到不是错误（注入路径必须 fail-open）。空 body 是合法缓存：远端正文被
// 清空后，缓存仍要算「有」，否则 --refresh 会把用户永远指向它自己。
func ReadCachedBody(repoRoot, slug string) (*CachedBody, bool) {
	raw, err := os.ReadFile(TaskDocCachePath(repoRoot, slug))
	if err != nil {
		return nil, false
	}
	return parseCachedBody(string(raw)), true
}

// WriteCachedBody 写正文缓存（含来源与指纹头）。
func WriteCachedBody(repoRoot, slug, body, source string) error {
	body = NormalizeBody(body)
	dir := filepath.Dir(TaskDocCachePath(repoRoot, slug))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "source: %s\n", source)
	fmt.Fprintf(&b, "fetched: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "hash: %s\n", BodyHash(body))
	b.WriteString("---\n\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteString("\n")
	}
	return disk.WriteFileAtomic(TaskDocCachePath(repoRoot, slug), []byte(b.String()), 0o644)
}

// RemoveCachedBody 删除正文缓存；不存在不算错误。
func RemoveCachedBody(repoRoot, slug string) error {
	err := os.Remove(TaskDocCachePath(repoRoot, slug))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func parseCachedBody(raw string) *CachedBody {
	c := &CachedBody{}
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	rest, ok := strings.CutPrefix(norm, "---\n")
	if !ok {
		// 没有头：整份内容当 body（容忍手工放的缓存）。
		c.Body = NormalizeBody(raw)
		return c
	}
	before, after, ok := strings.Cut(rest, "\n---")
	if !ok {
		c.Body = NormalizeBody(raw)
		return c
	}
	header, body := before, after
	body = strings.TrimLeft(body, "\n")
	for line := range strings.SplitSeq(header, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.TrimSpace(key) {
		case "source":
			c.Source = val
		case "fetched":
			c.Fetched = val
		case "hash":
			c.Hash = val
		}
	}
	c.Body = NormalizeBody(body)
	return c
}

// docSection 是解析后的一个分节；Name 为空表示首个 marker 之前的无主文本。
type docSection struct {
	Name    string
	Content string
}

// SplitDocSections 把 issue body 切成 name → 内容。
//
// 首个标记之前的无主文本：**没有** prd 标记时算 prd（容忍手写 body 与 11-30
// 的纯描述 body）；已经有 prd 标记时它只是 issue 自己的描述，不归入任何分节。
// 判定必须两趟：先扫完整份 body 知道有没有 prd 标记，再决定前言算不算 prd——
// 单趟遍历时前言总在最前，那时还看不见后面的 prd 标记。
func SplitDocSections(body string) map[string]string {
	sections := parseDocSections(body)
	hasPRDMarker := false
	for _, s := range sections {
		if s.Name == DocPRD {
			hasPRDMarker = true
			break
		}
	}
	out := map[string]string{}
	for _, s := range sections {
		name := s.Name
		if name == "" {
			if hasPRDMarker {
				continue
			}
			name = DocPRD
		}
		if _, dup := out[name]; dup {
			out[name] = strings.TrimSpace(out[name] + "\n\n" + s.Content)
			continue
		}
		out[name] = strings.TrimSpace(s.Content)
	}
	return out
}

// DocSection 返回单个分节内容。
func DocSection(body, name string) (string, bool) {
	content, ok := SplitDocSections(body)[name]
	if !ok {
		return "", false
	}
	return content, true
}

// UpsertDocSection 替换或追加一个分节，其余分节逐字保留。
func UpsertDocSection(body, name, content string) (string, error) {
	if !ValidDocName(name) {
		return "", errors.New("未知正文文档: " + name)
	}
	content = strings.TrimSpace(content)
	sections := parseDocSections(body)
	replaced := false
	for i := range sections {
		if sections[i].Name == name {
			sections[i].Content = content
			replaced = true
		}
	}
	if !replaced {
		sections = append(sections, docSection{Name: name, Content: content})
	}
	return renderDocSections(sections), nil
}

func parseDocSections(body string) []docSection {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	markers := map[string]string{}
	for _, n := range DocNames {
		markers[DocSectionMarker(n)] = n
	}
	var out []docSection
	cur := docSection{}
	var buf []string
	flush := func() {
		cur.Content = strings.TrimSpace(strings.Join(buf, "\n"))
		if cur.Name != "" || cur.Content != "" {
			out = append(out, cur)
		}
	}
	for line := range strings.SplitSeq(body, "\n") {
		if name, ok := markers[strings.TrimSpace(line)]; ok {
			flush()
			cur, buf = docSection{Name: name}, nil
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return out
}

func renderDocSections(sections []docSection) string {
	// 无主文本（首个 marker 之前的前言 / 老 body）永远排最前：它是原始正文的
	// 开头，追加新分节不能把它挪到末尾。
	ordered := make([]docSection, 0, len(sections))
	for _, s := range sections {
		if s.Name == "" {
			ordered = append(ordered, s)
		}
	}
	used := make([]bool, len(sections))
	for _, n := range DocNames {
		for i, s := range sections {
			if s.Name == n {
				ordered = append(ordered, s)
				used[i] = true
			}
		}
	}
	for i, s := range sections {
		if s.Name != "" && !used[i] {
			ordered = append(ordered, s)
		}
	}
	var b strings.Builder
	for _, s := range ordered {
		if s.Name != "" {
			b.WriteString(DocSectionMarker(s.Name) + "\n")
		}
		if s.Content != "" {
			b.WriteString(s.Content + "\n")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}
