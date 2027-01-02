// Package specrune 实现与上游完全兼容的数据层。
//
// 兼容性是硬要求：本包读取 `.specrune/` 下的全部文件格式，且**不修改**
// 上游字段。所有自有扩展数据写入独立命名空间 `.specrune/.state/`。
//
// 对齐的格式（逐项来自上游源码）：
//
//	.specrune/config.yaml                     配置（session_commit_message / packages / ...）
//	.specrune/.version                        项目版本号
//	.specrune/.developer                      gitignore 的开发者身份（name=<x>）
//	.specrune/workflow.md                     工作流定义 + [workflow-state:*] 面包屑块
//	.specrune/spec/<pkg>/<layer>/index.md     规范索引（纯 markdown，无 frontmatter）
//	.specrune/tasks/<MM-DD-slug>/task.json    任务元数据
//	.specrune/tasks/<MM-DD-slug>/prd.md       需求
//	.specrune/tasks/<MM-DD-slug>/design.md    技术设计（可选）
//	.specrune/tasks/<MM-DD-slug>/implement.md 执行计划（可选）
//	.specrune/tasks/<MM-DD-slug>/implement.jsonl  规范清单 {"file":..,"reason":..}
//	.specrune/tasks/<MM-DD-slug>/check.jsonl      同上
//	.specrune/tasks/<MM-DD-slug>/research/*.md    调研产物
//	.specrune/tasks/archive/<YYYY-MM>/...         归档
//	.specrune/sessions/<id>.md                    逐会话权威记录（req:sessions-memory#session-record-authoritative）
//	.specrune/.runtime/sessions/<key>.json        会话级活跃任务指针
//
// `.specrune/workspace/`（旧 index + journal）与 `.specrune/scripts/`（上游 Python
// 运行时）是上游遗留：journal 由 import 一次性转换为记录后，两者整树清理，不再
// 存在于正常仓库中（req:sessions-memory#journal-to-session-conversion）。
package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// SpecFile 是一个规范文件的元数据与正文。
//
// json tag 是硬契约：本结构经 ListSpecs 序列化给 specs --json（控制台删除后
// （v0.4.0）这是唯一序列化出口）。本结构不落盘，磁盘格式契约另见
// .specrune/spec/core/disk-format.md。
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
	// IndexRefs 是 index.md 表行（结构判据，见 parseIndexRefs）里指向的仓库内 `.md`
	// （仓库相对路径），含指向子目录与上层的——它们的存在性同样要查。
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
	// linkTargetRe 取 `](...)` 之间的全部内容，直到右括号：允许空格、`<...>` 定界与
	// `"标题"` 尾巴，具体形态由 lineLinkTargets 归一。链接文字段不参与匹配，含嵌套
	// 方括号的链接文字（`[a [b]](./a.md)`）照样命中。
	//
	// 已知限制：目标本身含未用 `<...>` 包裹的 `)`（`](./a(1).md)`）时会在第一个 `)`
	// 处截断成 `./a(1`，该链接既不进 refs 也不进 listed，于是已收录的文件被报成孤儿、
	// `--fix` 每轮重复追加同一行而不收敛。不修：平衡括号要一套扫描器，而 CommonMark
	// 本就要求含括号的目标用 `<>` 包裹。真实 spec 树 37 条表行 0 条命中（review F20）。
	linkTargetRe = regexp.MustCompile(`\]\(([^)]*)\)`)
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
	if parts := strings.Split(rel, "/"); len(parts) >= 4 && parts[0] == disk.DirWorkflow && parts[1] == disk.DirSpec {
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
	if meta, rest, ok := config.ParseFrontmatter(content); ok {
		sf.HasFrontmatter = true
		body = rest
		if s, ok := meta["scope"].(string); ok {
			sf.Scope = strings.TrimSpace(s)
		}
		sf.Globs = stringsFromAny(meta["globs"])
		sf.Tags = stringsFromAny(meta["tags"])
		if n, ok := config.ToInt(meta["priority"]); ok {
			sf.Priority = n
		}
		if v, ok := meta["always"]; ok {
			sf.Always = config.IsTrueConfigValue(v)
		}
	}
	sf.Content = body
	sf.IsIndex = filepath.Base(absPath) == disk.FileRepoIndex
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

func firstHeading(body string) string {
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(after)
		}
	}
	return ""
}

// indexRow 是 index 表格里的一行（表头、分隔行与数据行一视同仁）。
type indexRow struct {
	lineNo int
	raw    string
	refs   []string // 该行里全部仓库内 `.md` 链接（仓库相对）
	listed []string // 其中指向本 index.md **同目录**文件的那些——本层收录
}

// eachIndexTable 按「表」回调，一张表一次。
//
// 判据只有结构：围栏外**连续以 `|` 开头的行**构成一张表，非 `|` 行（空行、散文、任何层级的
// 标题）结束当前表。标题层级与标题文字完全不参与——关键词白名单让 `## 文件清单` 与
// `## Available Guides` 先后各静默失效一次，按 `## ` 切段又让扁平 index 与 `###` 分段的
// index 整层失效（req:consistency#index-orphan）。
//
// 围栏代码块里的伪表格整段剔除，复用唯一一份围栏状态机
// （req:consistency#fence-state-single-source）。
func eachIndexTable(indexRel, body string, fn func(rows []indexRow)) {
	dir := filepath.Dir(indexRel)
	var cur []indexRow
	flushTable := func() {
		if len(cur) > 0 {
			fn(cur)
			cur = nil
		}
	}
	fencedLines(body, func(lineNo int, line string) {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			flushTable()
			return
		}
		refs, listed := indexRowLinks(dir, line)
		cur = append(cur, indexRow{lineNo: lineNo, raw: line, refs: refs, listed: listed})
	})
	flushTable()
}

// isSeparatorLine 报一行是不是表的分隔行：整行只由 `|`、`-`、`:` 与空白组成且含 `-`。
//
// 不能用「含 `---` 子串」：数据行里写 `| x | 用 --- 分隔 |` 会被误认成表壳，新行插进去
// 就把原表切断了。
func isSeparatorLine(raw string) bool {
	hasDash := false
	for _, r := range raw {
		switch r {
		case '-':
			hasDash = true
		case '|', ':', ' ', '\t', '\r':
		default:
			return false
		}
	}
	return hasDash
}

// tableColumns 数表头行的列数：按 `|` 分段，忽略首尾空段。
//
// 追加行的格数只能从表头读——写死格数插进列数不同的表会写坏结构，而「几列」正是
// 唯一能从表头读出来的结构事实（review F17）。
func tableColumns(header string) int {
	parts := strings.Split(strings.TrimSpace(header), "|")
	// 行首尾的 `|` 各产生一个空段；数据行也可能不写收尾 `|`，所以只削两侧的空段。
	if len(parts) > 0 && strings.TrimSpace(parts[0]) == "" {
		parts = parts[1:]
	}
	if len(parts) > 0 && strings.TrimSpace(parts[len(parts)-1]) == "" {
		parts = parts[:len(parts)-1]
	}
	return len(parts)
}

func tableDataRows(rows []indexRow) []indexRow {
	if len(rows) == 0 {
		return nil
	}
	start := 1 // 首行是表头
	if len(rows) > 1 && isSeparatorLine(rows[1].raw) {
		start = 2
	}
	if start >= len(rows) {
		return nil
	}
	return rows[start:]
}

// lineLinkTargets 枚举一行里的全部 markdown 链接目标（原始写法，未解析）。
//
// 这是**唯一一份**链接枚举：抽取（indexRowLinks）与删行守卫（rowLinksBesides）都只走
// 这里。两份枚举必然在边界上打架，而打架的方向是 `--fix` 删掉含活引用的整行、或把
// 「抽取认为有、守卫认为没有」的行反复删/追加而不收敛（review F16）。
//
// 口径：
//   - 行内反引号段先按 `backtickRe` 换成空反引号对（示例不是活引用，与 path-ref 同口径）；
//   - 取 `](...)` 之间的全部内容，直到右括号——允许空格、`<...>` 定界与 `"标题"` 尾巴；
//   - 逐条归一：去首尾空白 → 带标题时在第一个 `"` 之前截断 → 剥 `<` `>` 一对定界。
//
// 截标题必须排在剥定界之前：`](<./a.md> "tt")` 的 `>` 后面还有标题，先剥定界会把
// `> "tt"` 一起留下，目标认不出来，已收录的文件被误报成孤儿（review F20）。
//
// 只返回原始目标串，不判扩展名、不拼路径：`.md` 过滤与同目录判定是调用方的语义。
func lineLinkTargets(line string) []string {
	stripped := backtickRe.ReplaceAllString(line, "``")
	var out []string
	for _, m := range linkTargetRe.FindAllStringSubmatch(stripped, -1) {
		target := strings.TrimSpace(m[1])
		// 裸目标 + 标题：`./a.md "title"` 与 `<./a b.md> "title"` 两种都要截。只认
		// 「引号前有空格」的形态，否则文件名里带引号的目标会被拦腰截断。
		if i := strings.Index(target, `"`); i > 0 {
			if head := target[:i]; strings.HasSuffix(head, " ") {
				target = strings.TrimSpace(head)
			}
		}
		target = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(target, "<"), ">"))
		if target == "" {
			continue
		}
		out = append(out, target)
	}
	return out
}

// indexRowLinks 抽出表行里的 markdown 链接，并分出哪些构成「本层收录」。
//
// 链接枚举走 lineLinkTargets（唯一一份，与删行守卫共用）。收录只认同目录目标：
// `x.md` 与 `./x.md` 算；`./sub/x.md`、`../x.md`、绝对路径与外链不算。
// 前两种链接仍留在 refs 里——「清单里写了个指向别处的链接」不改变它是一条清单引用，
// index-ref 的存在性检查要继续守着它。
func indexRowLinks(dir, line string) (refs, listed []string) {
	for _, raw := range lineLinkTargets(line) {
		// 先剥 `?query` 再剥 `#fragment`：表里写 `./a.md#sec` 仍然是在收录 a.md，
		// 认不出来会把已收录的文件报成孤儿（与 prose 链接检查同一口径）。
		target, _, _ := strings.Cut(raw, "?")
		target, _, _ = strings.Cut(target, "#")
		if target == "" || !strings.HasSuffix(target, ".md") {
			continue
		}
		if strings.Contains(target, "://") || strings.HasPrefix(target, "/") {
			continue
		}
		refs = append(refs, filepath.ToSlash(filepath.Join(dir, target)))
		name, ok := strings.CutPrefix(target, "./")
		if !ok {
			name = target
		}
		if name == "" {
			continue
		}
		// 先清理再判「是否同目录」：`././a.md` 与 `sub/../a.md` 都指向本层的 a.md，
		// 按字面判会让已收录的文件被误报成孤儿（refs 走 Join 已清理，两处口径必须一致）。
		name = filepath.ToSlash(filepath.Clean(filepath.FromSlash(name)))
		if name == "." || strings.ContainsAny(name, `/\`) {
			continue
		}
		listed = append(listed, filepath.ToSlash(filepath.Join(dir, name)))
	}
	return refs, listed
}

// indexListRows 抽出 index 正文里全部表行（围栏外连续的 `|` 行，表头与分隔行一视同仁）。
//
// 不做任何行级门槛：行的首格是不是链接、表在哪个标题下都不参与判定，链接落在第二格
// （`| 层 | 索引 |`）同样是收录。空集语义见 parseIndexList。
func indexListRows(indexRel, body string) []indexRow {
	var out []indexRow
	eachIndexTable(indexRel, body, func(rows []indexRow) {
		out = append(out, rows...)
	})
	return out
}

// indexCandidate 是一张可能接收追加行的表。
type indexCandidate struct {
	headerLine int    // 表头行号（1 基）
	header     string // 表头行原文，供「未修」报告定位
	anchor     int    // 该表内的落点：末条数据行；空表壳取分隔行
}

// indexAppendAnchor 给出追加行的落点（1 基行号，0 表示没有唯一落点）与全部候选表。
//
// 候选表 = 有数据行且其中至少一行链接了同层 `.md`，或只有表头 + 分隔行的空表壳。
// **候选表恰好一张**才给落点：它的最后一条数据行（空表壳取分隔行）。候选表为零或
// 多于一张都返回 0，由调用方如实报未修。
//
// 为什么不在多张候选之间猜：`--fix` 是便利，不是权威。按链接条数选会让逐条列文件的
// 导航表系统性抢走落点；按「文档顺序最后一张」选则在导航表排在清单表之后时把三格新行
// 塞进两列的导航表（本仓 `.specrune/spec/index.md` 实测：文件清单 22 条 → 目录表 →
// `## 何时读` 7 条，落点会选中导航表）。标题词表、`## ` 段切、「任意表格都算」三次猜
// 「作者把哪张表当清单」各静默失效一次。所以这里只数候选个数：判不出来就报未修，
// 让人一次选对；猜错表会把行插进列数不同的表，是写坏文件。
func indexAppendAnchor(indexRel, body string) (int, []indexCandidate) {
	var candidates []indexCandidate
	eachIndexTable(indexRel, body, func(rows []indexRow) {
		data := tableDataRows(rows)
		if len(data) == 0 {
			if len(rows) > 1 && isSeparatorLine(rows[1].raw) {
				candidates = append(candidates, indexCandidate{
					headerLine: rows[0].lineNo, header: rows[0].raw, anchor: rows[1].lineNo,
				})
			}
			return
		}
		for _, r := range data {
			if len(r.listed) > 0 {
				candidates = append(candidates, indexCandidate{
					headerLine: rows[0].lineNo, header: rows[0].raw, anchor: data[len(data)-1].lineNo,
				})
				return
			}
		}
	})
	if len(candidates) != 1 {
		return 0, candidates
	}
	return candidates[0].anchor, candidates
}

// parseIndexRefs 从 index.md 的清单表里抽出被引用的规范文件路径。
//
// 清单表由 eachIndexTable 按结构认出来（标题文字不参与），这里收全部仓库内 `.md`
// 链接——包括指向子目录与上层的，它们的断链同样该报。
func parseIndexRefs(indexRel, body string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, row := range indexListRows(indexRel, body) {
		for _, ref := range row.refs {
			if _, ok := seen[ref]; ok {
				continue
			}
			seen[ref] = struct{}{}
			out = append(out, ref)
		}
	}
	slices.Sort(out)
	return out
}

// parseIndexList 抽出 index.md 的**本层收录**：清单表里指向同目录 `.md` 的目标。
//
// 它与 parseIndexRefs 的分工是两种问题：「这条引用还成立吗」要覆盖全部仓库内链接，
// 而「这一层有哪些文件被收录」只认同目录——子目录、上层、绝对路径与外链都不算本层收录
// （req:consistency#index-orphan 的承重墙：孤儿只判直接子文件）。
// 两者共用同一份结构判据，所以修词表那类静默失效不会只坏一半。
func parseIndexList(indexRel, body string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, row := range indexListRows(indexRel, body) {
		for _, ref := range row.listed {
			if _, ok := seen[ref]; ok {
				continue
			}
			seen[ref] = struct{}{}
			out = append(out, ref)
		}
	}
	slices.Sort(out)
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
