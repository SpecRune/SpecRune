package trellis

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 生效的 gitignore 规则读取（req:consistency#example-classification-exit-code 判据⑤的唯一依据）。
//
// 判据是「**读出来的**忽略规则」，不是查表：硬编码 `.state` 字面量会让以后
// 新加的运行期目录漏掉，而新加目录正是最该豁免的那一类——漏掉的方向固定。

const ignoreFileName = ".gitignore"

// gitIgnoreChecker 按目录链读忽略规则，回答「这条仓库相对路径是否被忽略」，
// 并给出**命中的规则出处**（文件 + 行号 + 规则原文），供 message 逐条审计。
//
// **只读 `.gitignore` 文件链**（仓库根 + 各级目录），**不读** `.git/info/exclude`
// 与全局 `core.excludesFile`。这不是省事：后两者是**每个 clone 各自一份**的本地
// 状态，读它们会让同一份代码在不同机器上得到不同的门禁结论，而本机制的存在
// 理由恰恰是「任何机器上结论一致」（req:consistency#check-goal）。少读一份规则的代价是保守——该报真
// 错误时仍然报真错误；引入机器间分歧的代价是机制本身失效。
//
// **大小写敏感，且不读 `core.ignorecase`。** git 在 Windows/macOS 上默认
// `core.ignorecase=true`，于是 `.SPECRUNE/` 在那些机器上真被忽略、在 Linux 上不被。
// 本匹配器统一按**大小写敏感**处理：结果等于 Linux 上 git 的真实行为（CI 跑在
// Linux 上），在 Windows 上则偏保守——git 真忽略的路径我们判为未忽略，于是照报
// 真错误。反过来（按大小写不敏感）会在 Linux 上**凭空放过**真错误，那才是危险方向。
// 代价记在 req:consistency#example-classification-exit-code 判据⑤的已知边界里。
type gitIgnoreChecker struct {
	repoRoot string
	loaded   map[string]bool
	rules    map[string][]ignoreRule
}

func newGitIgnoreChecker(repoRoot string) *gitIgnoreChecker {
	return &gitIgnoreChecker{
		repoRoot: repoRoot,
		loaded:   map[string]bool{},
		rules:    map[string][]ignoreRule{},
	}
}

// rulesIn 读 dir（仓库相对 POSIX 路径，根为 ""）下的 .gitignore 规则。
// 每个目录只读一次：判据在每个 token 上问一次，而一次判定会走完整条目录链。
func (c *gitIgnoreChecker) rulesIn(dir string) []ignoreRule {
	if c == nil {
		return nil
	}
	if c.loaded[dir] {
		return c.rules[dir]
	}
	c.loaded[dir] = true
	raw, err := os.ReadFile(filepath.Join(c.repoRoot, filepath.FromSlash(dir), ignoreFileName))
	if err != nil {
		return nil
	}
	c.rules[dir] = parseIgnoreRules(string(raw), dir)
	return c.rules[dir]
}

// ignoreVerdict 是一次忽略判定的结果。
//
// viaDir 回答的是「**由哪种形态的规则判过**」：目录型规则（`.state/`）圈的是
// 「工具运行时写在哪」的命名空间，文件型规则（`.developer`）圈的是某一个具体
// 文件。只有前者才配归为示例——见 pathExampleReason 判据⑤的论证。
type ignoreVerdict struct {
	ignored bool
	viaDir  bool
	source  string // 命中的 .gitignore（仓库相对）
	rule    string // 命中的规则原文
	line    int    // 该规则的行号（1 基）
}

// match 判定一条仓库相对路径是否被忽略。
//
// dirShaped 说的是**被引用 token 本身是不是目录形态**（规格里写成了 `foo/`）：
// 目录型规则只圈目录，`foo2/` 不圈同名的那个**文件** `foo2`，而 token 不带尾斜杠时
// 静态无从区分，所以这条由调用方按 token 原文告知。祖先目录那一圈不受影响——
// 祖先按定义就是目录。
//
// **祖先目录优先判定**：git 的规则是「父目录被排除后，子文件无法再被重新
// 纳入」，所以某个祖先目录一旦被忽略，整条路径就被忽略，浅层的 `!` 救不回来。
// 少了这一段，`build/` + `!build/keep.json` 这类组合会被判成「未忽略」。
func (c *gitIgnoreChecker) match(rel string, dirShaped bool) ignoreVerdict {
	// 尾斜杠必须先裁掉：`.specrune/.state/` 直接切段会多出一个空段，祖先
	// 循环于是多问一次 `.specrune/.state/`，而模式 `.state` 编译出的
	// 正则不含尾斜杠，永远匹配不上——整条判据会静默失效。
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return ignoreVerdict{}
	}
	segs := strings.Split(rel, "/")
	for d := 1; d < len(segs); d++ {
		// 祖先一律按目录判，viaDir 取那条规则自身的形态。
		if v := c.matchIn(strings.Join(segs[:d], "/"), true); v.ignored {
			return v
		}
	}
	v := c.matchIn(rel, dirShaped)
	if !dirShaped && v.viaDir {
		// 末段不是目录形态，目录型规则对它不成立——报「未忽略」宁可多报一条
		// 真错误，也不能凭空放过一个真引用。
		return ignoreVerdict{}
	}
	return v
}

// matchIn 对一条具体路径应用目录链上的全部规则。
//
// dirShaped 见 match 的说明：末段是否目录形态。
//
// **浅层目录先、深层目录后，同一文件内自上而下，最后命中者胜**——`!` 反选
// 依赖的正是这个顺序（git 同名规则后者覆盖前者，`.gitignore` 的否定规则也只对
// **父目录未被排除**的路径生效，那一条由 match 的祖先循环保证）。
func (c *gitIgnoreChecker) matchIn(rel string, dirShaped bool) ignoreVerdict {
	var res ignoreVerdict
	segs := strings.Split(rel, "/")
	for d := 0; d < len(segs); d++ {
		dir := strings.Join(segs[:d], "/")
		// 规则**相对所在 .gitignore 的目录**解释（git：`.gitignore` 里的模式相对
		// 本文件目录），不是相对仓库根。先前直接拿仓库相对路径去比，于是
		// `core/.gitignore` 的 `rel/only.md` 匹配不上 `core/rel/only.md`
		// （漏豁免），而 `.specrune/.gitignore` 的规则又会作用到 `.specrune/` 之外的
		// 同名路径上（凭空豁免）——两个方向都错，`git check-ignore` 对拍全抓得到。
		sub := rel
		if dir != "" {
			prefix := dir + "/"
			if !strings.HasPrefix(rel, prefix) {
				continue
			}
			sub = rel[len(prefix):]
		}
		for _, rule := range c.rulesIn(dir) {
			if rule.dirOnly && !dirShaped && d == len(segs)-1 {
				continue
			}
			if !rule.re.MatchString(sub) {
				continue
			}
			res = ignoreVerdict{
				ignored: !rule.negate,
				viaDir:  rule.dirOnly,
				source:  rule.source,
				rule:    rule.raw,
				line:    rule.line,
			}
		}
	}
	return res
}

// ignoreRule 是一条 gitignore 规则。
type ignoreRule struct {
	raw      string // 规则原文，进 message 供人核对
	negate   bool   // `!` 前缀
	dirOnly  bool   // 尾斜杠：只圈目录
	anchored bool   // 含斜杠（前导或中间）→ 相对本文件目录锚定
	source   string // 所在 .gitignore 的仓库相对路径
	line     int    // 1 基行号
	re       *regexp.Regexp
}

// parseIgnoreRules 解析一个 .gitignore 文件的全部规则。
func parseIgnoreRules(body, dir string) []ignoreRule {
	source := ignoreFileName
	if dir != "" {
		source = dir + "/" + ignoreFileName
	}
	var out []ignoreRule
	for i, line := range strings.Split(body, "\n") {
		if rule, ok := parseIgnoreRule(trimIgnoreLine(line), dir, source, i+1); ok {
			out = append(out, rule)
		}
	}
	return out
}

// trimIgnoreLine 按 git 规则裁行尾空白：**除非空白前面是反斜杠**，否则一律裁掉。
func trimIgnoreLine(line string) string {
	line = strings.TrimRight(line, "\r")
	end := len(line)
	for end > 0 && (line[end-1] == ' ' || line[end-1] == '\t') {
		if end >= 2 && line[end-2] == '\\' {
			break
		}
		end--
	}
	return line[:end]
}

// parseIgnoreRule 解析单条规则。认不出的形态（编译不出正则）返回 false，
// **宁可不忽略也不读错**：读错的方向是放过真错误。
func parseIgnoreRule(line, dir, source string, lineNo int) (ignoreRule, bool) {
	rule := ignoreRule{raw: line, line: lineNo, source: source}
	if line == "" || strings.HasPrefix(line, "#") {
		return rule, false
	}
	switch {
	case strings.HasPrefix(line, "!"):
		rule.negate = true
		line = line[1:]
	case strings.HasPrefix(line, `\#`), strings.HasPrefix(line, `\!`):
		line = line[1:] // 转义的 `#` / `!` 是字面量
	}
	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	// **前导斜杠本身就表示锚定**（git：分隔符出现在模式开头或中间即相对本文件目录
	// 锚定）。先前把前导斜杠裁掉后再看「还含不含斜杠」，于是 `/foo` 被降级成
	// 无锚点的 `foo`，`sub/foo` 也会被命中——实测 `git check-ignore` 对
	// `sub/foo/inner.txt` 的回答是**未忽略**，对拍直接抓到了这条。
	rooted := strings.HasPrefix(line, "/")
	line = strings.TrimPrefix(line, "/")
	if line == "" {
		return rule, false
	}
	rule.anchored = rooted || strings.Contains(line, "/")
	rule.re = ignoreGlobRE(line, rule.anchored)
	if rule.re == nil {
		return rule, false
	}
	return rule, true
}

// ignoreGlobRE 把一条模式编译成正则。
func ignoreGlobRE(pattern string, anchored bool) *regexp.Regexp {
	var b strings.Builder
	if anchored {
		b.WriteString("^")
	} else {
		// 不含斜杠的模式按 git 语义匹配**任意层级**下的同名项
		// （`foo` 命中 `foo`、`a/foo`，但不命中 `foo/bar`）。
		b.WriteString("^(?:.*/)?")
	}
	b.WriteString(ignoreGlobBody(pattern))
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}

// ignoreGlobBody 编译模式主体。覆盖实际会用到的子集：`*` / `**` / `?` /
// `[...]` / `\` 转义。
func ignoreGlobBody(pattern string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); {
		switch pattern[i] {
		case '*':
			j := i
			for j < len(pattern) && pattern[j] == '*' {
				j++
			}
			atSegStart := i == 0 || pattern[i-1] == '/'
			atSegEnd := j == len(pattern) || pattern[j] == '/'
			switch {
			case atSegStart && atSegEnd && j == len(pattern):
				// 结尾的 `/**`：该目录下的一切
				b.WriteString(".*")
			case atSegStart && atSegEnd:
				// 独立的 `**/`：零层或多层目录
				b.WriteString("(?:[^/]+/)*")
				j++ // 连同后面的斜杠一起吃掉
			default:
				// `*` 不跨 `/`；不构成整段的 `**` 按 `*` 处理
				b.WriteString("[^/]*")
			}
			i = j
		case '?':
			b.WriteString("[^/]")
			i++
		case '[':
			cls, n, ok := ignoreCharClass(pattern[i:])
			if !ok {
				b.WriteString(regexp.QuoteMeta("["))
				i++
				continue
			}
			b.WriteString(cls)
			i += n
		case '\\':
			if i+1 < len(pattern) {
				b.WriteString(regexp.QuoteMeta(string(pattern[i+1])))
				i += 2
				continue
			}
			b.WriteString(regexp.QuoteMeta(`\`))
			i++
		default:
			b.WriteString(regexp.QuoteMeta(string(pattern[i])))
			i++
		}
	}
	return b.String()
}

// ignoreCharClass 处理 `[...]`，返回正则片段与消耗的字节数。
// 未闭合或空类返回 ok=false，由调用方按字面量处理。
func ignoreCharClass(s string) (string, int, bool) {
	if len(s) < 3 || s[0] != '[' {
		return "", 0, false
	}
	var b strings.Builder
	i := 1
	if s[i] == '!' || s[i] == '^' {
		b.WriteString("[^")
		i++
	} else {
		b.WriteString("[")
	}
	start := i
	for i < len(s) && s[i] != ']' {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		i++
	}
	if i >= len(s) || i == start {
		return "", 0, false
	}
	for _, c := range s[start:i] {
		// 正则元字符在字符类里仍需转义；`-` 保留（范围记号），其余按字面量。
		if c == '-' || c == ']' || c == '\\' || c == '^' {
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	b.WriteByte(']')
	return b.String(), i + 1, true
}
