package specrune

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const ignoreFileName = ".gitignore"

// gitIgnoreChecker 按目录链读 gitignore 规则，回答「仓库相对路径是否被忽略」并给出来源。
//
// 只读 .gitignore 链，不读 .git/info/exclude 与全局 excludesFile：后两者是每个 clone
// 各自的本地状态，读它们会让同一份代码在不同机器上得出不同门禁结论
// (req:consistency#check-goal)。
//
// 大小写敏感且忽略 core.ignorecase，结果等于 Linux 上 git 的真实行为
// (req:consistency#example-classification-exit-code 判据⑤)。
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

// ignoreVerdict 是一次忽略判定的结果。viaDir 表示命中的是目录型规则（`.state/`）
// 而非文件型规则（`.developer`），pathExampleReason 判据⑤只认前者。
type ignoreVerdict struct {
	ignored bool
	viaDir  bool
	source  string
	rule    string
	line    int
}

// match 判定一条仓库相对路径是否被忽略。dirShaped 表示被引用的 token 本身是目录形态。
//
// 祖先目录优先判定：git 中父目录被排除后子文件无法再纳入，`!` 救不回来。
func (c *gitIgnoreChecker) match(rel string, dirShaped bool) ignoreVerdict {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return ignoreVerdict{}
	}
	segs := strings.Split(rel, "/")
	for d := 1; d < len(segs); d++ {
		if v := c.matchIn(strings.Join(segs[:d], "/"), true); v.ignored {
			return v
		}
	}
	v := c.matchIn(rel, dirShaped)
	if !dirShaped && v.viaDir {
		return ignoreVerdict{}
	}
	return v
}

// matchIn 对一条具体路径应用目录链上的全部规则，浅层目录先、深层目录后，
// 同一文件内自上而下，最后命中者胜（`!` 反选依赖此顺序）。
func (c *gitIgnoreChecker) matchIn(rel string, dirShaped bool) ignoreVerdict {
	var res ignoreVerdict
	segs := strings.Split(rel, "/")
	for d := range segs {
		dir := strings.Join(segs[:d], "/")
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

// parseIgnoreRule 解析单条规则。认不出的形态返回 false：宁可不忽略也不读错。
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
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	// 前导斜杠本身即锚定，必须在裁剪之前判定。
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

// ignoreGlobBody 编译模式主体，覆盖 `*` / `**` / `?` / `[...]` / `\` 转义。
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
				b.WriteString(".*")
			case atSegStart && atSegEnd:
				b.WriteString("(?:[^/]+/)*")
				j++
			default:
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
