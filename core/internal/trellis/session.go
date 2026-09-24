package trellis

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// 本文件是上游 `.trellis/scripts/add_session.py` 的等价实现。
//
// 为什么值得为它单独写一份「重实现」而不是「调一下上游脚本」：
//
//  1. **它是工作流的收尾动作**。前面所有步骤（建任务、跑子代理、检查）
//     产生的证据，最终都要落到这两份文件上：`workspace/<dev>/journal-N.md`
//     与同目录的 `index.md`。这两份文件的形状是给人读的，也是给下一次
//     会话的 model 读的。
//  2. **它有重试语义**。一次记录跨了「追加 journal」「重写 index」「自动
//     提交」三个动作，任何一步都可能被中断（Ctrl-C、git 报错、断电）。
//     上游用「指纹标记 + 状态分类」把这做成可重入的：重跑同一条命令会
//     接着做剩下的事，而不是追加第二条记录。这套语义必须逐字节复刻——
//     指纹是按输入算出来的哈希，只要有一处规范化规则不同，上游写的标记
//     我们就认不出来，于是「重试」变成「重复记录」。
//  3. **编号要跨分支收敛**。只从工作树推导会话编号，会让两个各记一笔的
//     分支在合并后出现两个 `## Session 7:`。上游用「把默认分支与其它本地
//     头的已记录状态并进来取最大」解决，代价是一次 `git grep`。
//
// 复刻清单（任何一条错了都会产生静默的、只在特定路径上出现的差异）：
//
//   - 指纹：`json.dumps(payload, sort_keys=True, ensure_ascii=False)` 的
//     字节序列 → sha256 → 前 16 位十六进制。Python 的分隔符是 `", "` /
//     `": "`（带空格），与 Go `encoding/json` 的紧凑输出不同，所以这里有
//     一个小的 Python 兼容序列化器。
//   - 标记：`<!-- trellis-session: v=2 fp=<16hex> -->`，历史标记无 `v=`。
//   - 换行：journal 与 index 都走 `write_text_atomic`（Python 文本模式），
//     在 Windows 上是 CRLF。
//   - `index.md` 的三个 `@@@auto:` 区块：缺 `@@@auto:current-status` 直接
//     失败退出，而不是「尽力而为地补一个」。
//   - 自动提交只 stage 明确列举的产品路径，且**永不**用 `git add -f` 重试。

// =============================================================================
// 常量与状态
// =============================================================================

const (
	// sessionMarkerPrefix 是记录标记的前缀。HTML 注释在 Markdown 里不渲染，
	// 所以机器可读的身份不会出现在人读的正文里。
	sessionMarkerPrefix = "<!-- trellis-session:"
	// sessionMarkerVersion 在「指纹的输入变了」时递增。没有版本号的标记
	// 是 v1：它的指纹里混进了日历日期。
	sessionMarkerVersion = 2

	sessionMaxSubjectLen = 500
	// sessionMaxConvergenceRefs 是折入会话编号的引用上限。一个有几百分支的
	// 仓库不该让「记一笔会话」退化成一次全树遍历。
	sessionMaxConvergenceRefs = 100
)

// 记录操作的四个状态，按执行顺序推进。
const (
	// SessionStateAbsent：这一步还没开始。
	SessionStateAbsent = "absent"
	// SessionStateJournalRecorded：journal 里已经有了，index 还没有。
	SessionStateJournalRecorded = "journal-recorded"
	// SessionStateIndexRecorded：journal 与 index 都写好了，还没提交。
	SessionStateIndexRecorded = "index-recorded"
	// SessionStateCommitted：HEAD 上已经有这条记录。
	SessionStateCommitted = "committed"
)

// 自动提交的四种结局。
const (
	CommitOutcomeDone    = "committed"
	CommitOutcomeSkipped = "skipped"
	CommitOutcomeBlocked = "blocked"
	CommitOutcomeFailed  = "failed"
)

var (
	commitTokenRe     = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	idempotencyKeyRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	legacyMarkerRe    = regexp.MustCompile(`^<!-- trellis-session: fp=([0-9a-f]{16}) -->$`)
	entryDateRe       = regexp.MustCompile(`^\*\*Date\*\*: (\d{4}-\d{2}-\d{2})\s*$`)
	sessionHeadingRe  = regexp.MustCompile(`^## Session (\d+):`)
	journalTrailingRe = regexp.MustCompile(`(\d+)$`)
	journalFirstNumRe = regexp.MustCompile(`(\d+)`)
)

// =============================================================================
// 输入与输出
// =============================================================================

// CommitEvidence 是一条「提交 OID + 它的真实主题」。
//
// 两个字段必须成对出现，且主题必须来自本地对象库或调用方显式给出。
// 上游在这一点上很硬：解析不了的 OID 直接让整条命令失败，**不写占位文案**。
// 理由是一旦允许「无法解析」写成一句人话，journal 里就会混进永远查不实的
// 证据，而 journal 的价值恰恰在于它可被追溯。
type CommitEvidence struct {
	OID     string `json:"oid"`
	Subject string `json:"subject"`
}

// SessionRecordOptions 是一次「记录会话」的输入。
type SessionRecordOptions struct {
	// Title 是会话标题，同时是 `## Session N: <title>` 与 index 行里的 Title。
	Title string
	// Commit 是逗号分隔的提交 OID（每个 7-40 位十六进制），`-` 表示无提交。
	Commit string
	// Summary 是 Summary 段落的正文。
	Summary string
	// Changes 是 Main Changes 的条目（可重复选项）。
	Changes []string
	// Content 是自由格式的 Main Changes 正文；Changes 为空时才生效。
	Content string
	// Tests 是 Testing 的条目。
	Tests []string
	// NextSteps 是 Next Steps 的条目。
	NextSteps []string
	// NoCommit 为真时跳过自动提交（journal / index 仍会落盘）。
	NoCommit bool
	// Package 是显式包名；空串时从活跃任务与 default_package 推断。
	Package string
	// Branch 是显式分支名；空串时按「任务分支 → 当前分支」推断。
	Branch string
	// CommitSubjects 是 `oid=subject` 形式的显式主题，用于本地解析不了的
	// 提交（已 amend、尚未 fetch）。必须与 Commit 一对一。
	CommitSubjects []string
	// IdempotencyKey 是调用方给的幂等键。给了它，一条「已提交且完全相同」
	// 的记录会变成空操作而不是新会话。
	IdempotencyKey string
	// ContextKey 指定会话身份（用于确定自动提交该 stage 哪个任务目录）。
	ContextKey string
	// Log 是进度输出目标。同样的内容也会进返回结果的 Log 字段。
	Log io.Writer
}

// SessionRecordResult 是一次记录的结果。
type SessionRecordResult struct {
	Session int    `json:"session"`
	Journal string `json:"journal"`
	State   string `json:"state"`
	// Commit 是自动提交的结局（committed / skipped / blocked / failed）。
	Commit string `json:"commit,omitempty"`
	// Marker 是本条记录实际携带的标记，重试时靠它定位。
	Marker string `json:"marker,omitempty"`
	// Resumed 表示本次是接着一条未完成的记录继续，而不是新追加。
	Resumed bool `json:"resumed,omitempty"`
	// Noop 表示幂等键命中一条已提交的记录，什么都没做。
	Noop bool `json:"noop,omitempty"`
	// Branch / Package 是本次解析出的落盘取值（便于调用方与看板对齐）。
	Branch    string           `json:"branch,omitempty"`
	Package   string           `json:"package,omitempty"`
	Commits   []CommitEvidence `json:"commits,omitempty"`
	IndexPath string           `json:"indexPath,omitempty"`
	// Log 是累积的进度输出（含警告与阻塞检查点）。
	Log string `json:"log,omitempty"`
}

// recorder 承载一次记录过程中共享的状态与输出。
type recorder struct {
	repoRoot string
	opts     SessionRecordOptions
	cfg      *Config

	buf bytes.Buffer
}

func (r *recorder) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	r.buf.WriteString(line)
	r.buf.WriteString("\n")
	if r.opts.Log != nil {
		_, _ = io.WriteString(r.opts.Log, line+"\n")
	}
}

// =============================================================================
// 文本工具：复刻 Python 的读写语义
// =============================================================================

// PyReadLines 复刻 `Path.read_text().splitlines()` 的行切分结果。
//
// 两个必须做对的地方：
//
//   - `read_text()` 是**通用换行模式**，`\r\n` 与孤立的 `\r` 都先被折成
//     `\n`。直接用 `strings.Split` 会把 CRLF 文件的每一行都留一个尾随
//     `\r`，随后写回的正文里就多了一堆看不见的回车。
//   - 结尾的换行**不产生**一个空行：`"a\n".splitlines()` 是 `['a']`。
//     差这一条，行数统计会永远多 1，进而让「是否该轮转 journal」的判断
//     在临界点上提前一轮。
func PyReadLines(raw string) []string {
	if raw == "" {
		return nil
	}
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	parts := strings.Split(s, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// pyJSONString 复刻 Python `json.dumps(s, ensure_ascii=False)` 的字符串转义。
//
// 只转义 `\`、`"` 与 `< 0x20` 的控制字符——这正是 Python 用
// `ensure_ascii=False` 时所用的那组。Go 的 `encoding/json` 额外转义
// `<`、`>`、`&`（HTML 安全）与 U+2028/U+2029，多转一个字符就会让指纹
// 与上游对不上，所以这里不能用它。
func pyJSONString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// pyJSONDumps 复刻 `json.dumps(obj, sort_keys=True, ensure_ascii=False)`。
//
// 分隔符是 `", "` 与 `": "`（**带一个空格**），这是 Python 的默认值，也是
// 与 Go `json.Marshal` 最容易被忽略的差别。指纹是这些字节的哈希，差一个
// 空格就完全是另一个值。
func pyJSONDumps(v any) string {
	var b strings.Builder
	pyJSONWrite(&b, v)
	return b.String()
}

func pyJSONWrite(b *strings.Builder, v any) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case string:
		b.WriteString(pyJSONString(t))
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case int:
		b.WriteString(strconv.Itoa(t))
	case []any:
		b.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				b.WriteString(", ")
			}
			pyJSONWrite(b, item)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		// Python 的 sort_keys 按码点排序；UTF-8 的字节序与码点序一致，
		// 所以这里的字节序排序等价。
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(pyJSONString(k))
			b.WriteString(": ")
			pyJSONWrite(b, t[k])
		}
		b.WriteByte('}')
	default:
		b.WriteString(pyJSONString(fmt.Sprint(v)))
	}
}

// hashPayload 对规范化后的输入求 16 位十六进制指纹。
func hashPayload(payload map[string]any) string {
	sum := sha256.Sum256([]byte(pyJSONDumps(payload)))
	return hex.EncodeToString(sum[:])[:16]
}

// normalizeSessionText 复刻 Python 的 `" ".join(value.split())`。
func normalizeSessionText(v string) string {
	return strings.Join(strings.Fields(v), " ")
}

// =============================================================================
// 指纹与标记
// =============================================================================

// fingerprintPayload 是一条记录规范化后的语义输入，两种指纹方案共用。
func fingerprintPayload(
	developer, title, summary, pkg, branch string,
	evidence []CommitEvidence,
	changes []string,
	extra string,
	tests []string,
	nextSteps []string,
	idempotencyKey string,
) map[string]any {
	commits := make([]any, 0, len(evidence))
	for _, e := range evidence {
		commits = append(commits, []any{e.OID, normalizeSessionText(e.Subject)})
	}
	norm := func(in []string) []any {
		out := make([]any, 0, len(in))
		for _, s := range in {
			out = append(out, normalizeSessionText(s))
		}
		return out
	}
	return map[string]any{
		"developer":       developer,
		"title":           normalizeSessionText(title),
		"summary":         normalizeSessionText(summary),
		"package":         pkg,
		"branch":          branch,
		"commits":         commits,
		"changes":         norm(changes),
		"extra":           normalizeSessionText(extra),
		"tests":           norm(tests),
		"next_steps":      norm(nextSteps),
		"idempotency_key": idempotencyKey,
	}
}

// renderMarker 渲染 v2 标记。
func renderMarker(fingerprint string) string {
	return fmt.Sprintf("%s v=%d fp=%s -->", sessionMarkerPrefix, sessionMarkerVersion, fingerprint)
}

// computeRecordFingerprint 是 v2 指纹：**不含日期**。
//
// 上游为这件事专门写过一段说明：v1 把日历日期混进了输入，于是「跨过午夜
// 重试同一条命令」会算出另一个指纹，认不出 journal 里已经躺着的那条记录，
// 于是追加第二条。去掉日期不会让同一天的两条记录撞在一起——同一天里日期
// 本来就相等；跨天时只有「正文、提交、分支、包全都逐字节相同」才会撞，
// 而那种形状的**已提交**记录本来就不会被复用（调用方会换一个 generation）。
func computeRecordFingerprint(payload map[string]any) string {
	return hashPayload(payload)
}

// computeLegacyFingerprint 是 v1 指纹，只用于**读取**旧标记。
func computeLegacyFingerprint(payload map[string]any, date string) string {
	merged := make(map[string]any, len(payload)+1)
	for k, v := range payload {
		merged[k] = v
	}
	merged["date"] = date
	return hashPayload(merged)
}

// =============================================================================
// 会话编号
// =============================================================================

// repoRelative 返回 path 相对仓库根的 POSIX 路径；不在仓库内时返回 ""。
func repoRelative(repoRoot, path string) string {
	rel, err := filepath.Rel(repoRoot, path)
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, "../") || rel == ".." {
		return ""
	}
	return rel
}

// convergenceRefs 返回「其已记录状态必须折进会话编号」的引用列表。
//
// 顺序按重要性排，然后截断：HEAD 与默认分支最先（每个分支最终都要汇入
// 的合并目标），然后是其它本地头（并行 worktree 的分支就在那里，也正是
// 实际撞过号的那一类），最后是远程跟踪引用。
func convergenceRefs(repoRoot string) []string {
	var refs []string
	seen := map[string]bool{}
	add := func(ref string) {
		if ref != "" && !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}

	if code, _, _, err := RunGitFull([]string{"rev-parse", "--verify", "--quiet", "HEAD"}, repoRoot, gitTimeout); err == nil && code == 0 {
		add("HEAD")
	}

	if def := DefaultBranchLocal(repoRoot); def != "" {
		for _, ref := range []string{"refs/heads/" + def, "refs/remotes/origin/" + def} {
			if code, _, _, err := RunGitFull([]string{"show-ref", "--verify", "--quiet", ref}, repoRoot, gitTimeout); err == nil && code == 0 {
				add(ref)
			}
		}
	}

	for _, pattern := range []string{"refs/heads/", "refs/remotes/"} {
		code, out, _, err := RunGitFull([]string{"for-each-ref", "--format=%(refname)", pattern}, repoRoot, ProbeTimeout)
		if err != nil || code != 0 {
			continue
		}
		for _, line := range nonEmptyLines(out) {
			ref := strings.TrimSpace(line)
			// `refs/remotes/origin/HEAD` 这种符号引用只是它所指向分支的
			// 副本，而且 git grep 会拒绝其中一部分。
			if ref != "" && !strings.HasSuffix(ref, "/HEAD") {
				add(ref)
			}
		}
	}

	if len(refs) > sessionMaxConvergenceRefs {
		refs = refs[:sessionMaxConvergenceRefs]
	}
	return refs
}

// maxSessionAcrossRefs 返回 `devRel` 下任意一个引用里出现过的最大会话编号。
//
// 一次 `git grep` 扫全部引用，而不是「每个引用 ls-tree + show 各一次」：
// 真实仓库的分支数没有上限，而前者的开销是常数级的。退出码 1（无匹配）
// 是正常结果，不是错误。
func maxSessionAcrossRefs(repoRoot string, refs []string, devRel string) int {
	if len(refs) == 0 || devRel == "" {
		return 0
	}
	args := []string{
		"grep", "--no-color", "-h", "-E",
		"-e", `^## Session [0-9]+:`,
		"-e", `Total Sessions`,
	}
	args = append(args, refs...)
	args = append(args, "--", devRel)

	code, out, _, err := RunGitFull(args, repoRoot, ProbeTimeout)
	if err != nil || code > 1 || out == "" {
		return 0
	}

	// git grep 会给每个命中加上 `<rev>:<path>:` 前缀，所以编号不能锚在
	// 行首匹配，要在任意位置找。
	best := 0
	for _, m := range regexp.MustCompile(`## Session (\d+):`).FindAllStringSubmatch(out, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > best {
			best = n
		}
	}
	for _, m := range regexp.MustCompile(`Total Sessions[^\d]{0,8}(\d+)`).FindAllStringSubmatch(out, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > best {
			best = n
		}
	}
	return best
}

// maxSessionInIndex 从 index.md 正文里读出 `Total Sessions` 计数。
func maxSessionInIndex(content string) int {
	for _, line := range PyReadLines(content) {
		if !strings.Contains(line, "Total Sessions") {
			continue
		}
		if m := regexp.MustCompile(`:\s*(\d+)`).FindStringSubmatch(line); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				return n
			}
		}
	}
	return 0
}

// maxSessionInJournal 返回 journal 正文里最大的 `## Session N:` 编号。
func maxSessionInJournal(content string) int {
	best := 0
	for _, m := range sessionHeadingRe.FindAllStringSubmatch(content, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > best {
			best = n
		}
	}
	return best
}

// journalFiles 返回 devDir 下所有 journal-*.md，按编号升序。
func journalFiles(devDir string) []string {
	entries, err := os.ReadDir(devDir)
	if err != nil {
		return nil
	}
	type item struct {
		path string
		num  int
	}
	var items []item
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), FileJournal) || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), ".md")
		n := 0
		if m := journalTrailingRe.FindStringSubmatch(stem); m != nil {
			n, _ = strconv.Atoi(m[1])
		}
		items = append(items, item{filepath.Join(devDir, e.Name()), n})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].num < items[j].num })
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.path)
	}
	return out
}

// latestJournalInfo 返回 (最新 journal 路径, 其编号, 其行数)。
func latestJournalInfo(devDir string) (string, int, int) {
	latest, latestNum := "", 0
	for _, f := range journalFiles(devDir) {
		stem := strings.TrimSuffix(filepath.Base(f), ".md")
		m := journalTrailingRe.FindStringSubmatch(stem)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n > latestNum {
			latestNum = n
			latest = f
		}
	}
	if latest == "" {
		return "", 0, 0
	}
	raw, err := os.ReadFile(latest)
	if err != nil {
		return latest, latestNum, 0
	}
	return latest, latestNum, len(PyReadLines(string(raw)))
}

// maxLocalSession 返回工作树里可见的最大会话编号。
func maxLocalSession(devDir, indexFile string) int {
	highest := 0
	if raw, err := os.ReadFile(indexFile); err == nil {
		highest = maxSessionInIndex(string(raw))
	}
	for _, f := range journalFiles(devDir) {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if n := maxSessionInJournal(string(raw)); n > highest {
			highest = n
		}
	}
	return highest
}

// resolveNextSession 返回下一个会话编号，跨本地树与其它分支收敛。
//
// 只从工作树推导编号，会让两个各自记录过、最后才合并的分支拿到同一个号
// （上游在 2026-08-06 观察到两次）。把默认分支与其它本地头上已记录的状态
// 并进来取最大，编号就跨并行分支单调；`journal-*.md merge=union` 再保证
// 分支相遇时两条记录都还在。
func resolveNextSession(repoRoot, devDir, indexFile string) int {
	highest := maxLocalSession(devDir, indexFile)
	if devRel := repoRelative(repoRoot, devDir); devRel != "" {
		if n := maxSessionAcrossRefs(repoRoot, convergenceRefs(repoRoot), devRel); n > highest {
			highest = n
		}
	}
	return highest + 1
}

// =============================================================================
// 提交证据
// =============================================================================

// parseCommitTokens 把 --commit 切成有界的十六进制 OID 列表。
func parseCommitTokens(commit string) ([]string, error) {
	raw := strings.TrimSpace(commit)
	if raw == "" || raw == "-" {
		return nil, nil
	}
	var tokens []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		if !commitTokenRe.MatchString(token) {
			return nil, fmt.Errorf(
				"非法的 --commit 取值 %q：需要 7-40 位的十六进制提交 OID，或用 `-` 表示一次没有提交的规划会话",
				token)
		}
		token = strings.ToLower(token)
		if !seen[token] {
			seen[token] = true
			tokens = append(tokens, token)
		}
	}
	return tokens, nil
}

// parseSubjectOverrides 解析 `<oid>=<subject>` 形式的显式主题。
func parseSubjectOverrides(values []string) (map[string]string, error) {
	overrides := map[string]string{}
	for _, raw := range values {
		idx := strings.Index(raw, "=")
		if idx < 0 {
			return nil, fmt.Errorf("非法的 --commit-subject %q：需要 <oid>=<subject> 形式", raw)
		}
		oidPart, subject := raw[:idx], raw[idx+1:]
		oid := strings.ToLower(strings.TrimSpace(oidPart))
		subject = strings.TrimSpace(subject)
		if !commitTokenRe.MatchString(oid) {
			return nil, fmt.Errorf("非法的 --commit-subject 键 %q：需要 7-40 位的十六进制提交 OID", strings.TrimSpace(oidPart))
		}
		if subject == "" {
			return nil, fmt.Errorf("--commit-subject %q 的主题为空", oid)
		}
		if len(subject) > sessionMaxSubjectLen {
			return nil, fmt.Errorf("--commit-subject %q 的主题超过 %d 个字符", oid, sessionMaxSubjectLen)
		}
		if _, dup := overrides[oid]; dup {
			return nil, fmt.Errorf("--commit-subject 对 %q 给了重复映射", oid)
		}
		overrides[oid] = subject
	}
	return overrides, nil
}

// resolveCommitSubject 从本地对象库把一个 OID 解析成它的主题。
//
// 按 argv 传递（绝不拼进 shell），并用 `^{commit}` 剥离，使一个看起来像
// 十六进制的引用名不会解析到 tree 或 tag 上。对象缺失、有歧义或没有主题
// 时返回 ""。
func resolveCommitSubject(repoRoot, oid string) string {
	code, out, _, err := RunGitFull([]string{"show", "-s", "--format=%s", oid + "^{commit}", "--"}, repoRoot, gitTimeout)
	if err != nil || code != 0 {
		return ""
	}
	for _, line := range PyReadLines(out) {
		if s := strings.TrimSpace(line); s != "" {
			if len(s) > sessionMaxSubjectLen {
				s = s[:sessionMaxSubjectLen]
			}
			return s
		}
	}
	return ""
}

// buildCommitEvidence 把每个提交 OID 与一个准确的主题配对，配不上就失败。
//
// 没有占位路径：一个既不能在本地解析、又没有显式映射的 OID 会在任何写入
// 发生之前终止整条命令。
func buildCommitEvidence(repoRoot string, tokens []string, overrides map[string]string) ([]CommitEvidence, error) {
	evidence := make([]CommitEvidence, 0, len(tokens))
	var unresolved []string

	for _, oid := range tokens {
		if s, ok := overrides[oid]; ok {
			evidence = append(evidence, CommitEvidence{OID: oid, Subject: s})
			continue
		}
		subject := resolveCommitSubject(repoRoot, oid)
		if subject == "" {
			unresolved = append(unresolved, oid)
			continue
		}
		evidence = append(evidence, CommitEvidence{OID: oid, Subject: subject})
	}

	if len(unresolved) > 0 {
		return nil, fmt.Errorf(
			"无法解析这些提交的证据: %s。请先 fetch 这些对象、改正 OID，或用 --commit-subject <oid>=<subject> 给出确切主题。没有写入任何文件。",
			strings.Join(unresolved, ", "))
	}

	var unused []string
	for oid := range overrides {
		found := false
		for _, t := range tokens {
			if t == oid {
				found = true
				break
			}
		}
		if !found {
			unused = append(unused, oid)
		}
	}
	if len(unused) > 0 {
		sort.Strings(unused)
		return nil, fmt.Errorf(
			"--commit-subject 给出了不在 --commit 里的 OID: %s。映射必须是一对一的。没有写入任何文件。",
			strings.Join(unused, ", "))
	}

	return evidence, nil
}

// escapeMarkdownCell 让一个提交主题在 Markdown 表格单元格里是安全的。
func escapeMarkdownCell(text string) string {
	collapsed := strings.Join(strings.Fields(text), " ")
	collapsed = strings.ReplaceAll(collapsed, `\`, `\\`)
	return strings.ReplaceAll(collapsed, "|", `\|`)
}

// =============================================================================
// 分支与包
// =============================================================================

// resolveSessionBranch 解析 journal 里要写的分支，不轻信过期的 task.json。
func (r *recorder) resolveSessionBranch(cliBranch string, task *TaskInfo) string {
	if cliBranch != "" {
		return cliBranch
	}
	current := CurrentBranchName(r.repoRoot)

	taskBranch := ""
	if task != nil {
		taskBranch = strings.TrimSpace(task.Branch())
	}
	if taskBranch == "" {
		return current
	}
	if BranchRefExists(taskBranch, r.repoRoot) {
		return taskBranch
	}
	if current != "" {
		r.logf("警告: task.json 里的分支 '%s' 在本地与 origin/%s 上都不存在；改用当前分支 '%s'。",
			taskBranch, taskBranch, current)
		return current
	}
	r.logf("警告: task.json 里的分支 '%s' 在本地与 origin/%s 上都不存在；省略分支。", taskBranch, taskBranch)
	return ""
}

// resolvePackageName 解析落盘的包名。
//
// 显式给了包名时是 fail-fast（在 monorepo 里报错并列出可用包），从任务推断
// 时是宽容的（跳过无效值并告警）。这个不对称是有意的：用户手打的包名打错了，
// 沉默地忽略会让人以为设置生效了。
func (r *recorder) resolvePackageName(explicit string, task *TaskInfo) (string, error) {
	pkgs := r.cfg.Packages()
	if explicit != "" {
		if pkgs == nil {
			r.logf("警告: 单仓库项目里 --package 被忽略。")
			return "", nil
		}
		if _, ok := pkgs[explicit]; !ok {
			names := make([]string, 0, len(pkgs))
			for name := range pkgs {
				names = append(names, name)
			}
			sort.Strings(names)
			available := "(无)"
			if len(names) > 0 {
				available = strings.Join(names, ", ")
			}
			return "", fmt.Errorf("未知的包 '%s'。可用: %s", explicit, available)
		}
		return explicit, nil
	}

	if pkgs == nil {
		return "", nil
	}
	if task != nil {
		if p := task.Package; p != "" {
			if _, ok := pkgs[p]; ok {
				return p, nil
			}
			r.logf("警告: task.json 里的包 '%s' 不在配置中，跳过。", p)
		}
	}
	if def := r.cfg.DefaultPackage(); def != "" {
		if _, ok := pkgs[def]; ok {
			return def, nil
		}
		r.logf("警告: default_package '%s' 不在配置中，跳过。", def)
	}
	return "", nil
}

// =============================================================================
// 记录状态判定
// =============================================================================

// findMarkerEntries 定位所有携带 marker 的 journal 条目。
//
// 返回 (journal 文件, 会话编号)；编号为 -1 表示标记不在任何
// `## Session N:` 标题之下——那是**格式损坏的**待完成记录，绝不能被猜成
// 完成。
func findMarkerEntries(devDir, marker string) []struct {
	File string
	Num  int
} {
	var hits []struct {
		File string
		Num  int
	}
	for _, f := range journalFiles(devDir) {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		lines := PyReadLines(string(raw))
		for i, line := range lines {
			if strings.TrimSpace(line) != marker {
				continue
			}
			num := -1
			low := i - 3
			if low < 0 {
				low = 0
			}
			for j := i - 1; j >= low; j-- {
				if m := sessionHeadingRe.FindStringSubmatch(lines[j]); m != nil {
					num, _ = strconv.Atoi(m[1])
					break
				}
			}
			hits = append(hits, struct {
				File string
				Num  int
			}{f, num})
		}
	}
	return hits
}

// contentAtHead 返回 path 在 HEAD 上的内容；HEAD 上没有它时返回 ""。
//
// `./` 前缀让路径按 cwd 解析。单独的 `HEAD:<path>` 是相对 **git 顶层** 的，
// 而 git 顶层不总是 repo_root——Trellis 根是「最近的一个含 `.trellis/`
// 的目录」，可以位于 git 根之下。少了这个前缀，那种布局下每次查找都失败，
// 于是一条已提交的记录会被误判成待完成。
func contentAtHead(repoRoot, path string) string {
	rel := repoRelative(repoRoot, path)
	if rel == "" {
		return ""
	}
	code, out, _, err := RunGitFull([]string{"show", "HEAD:./" + rel}, repoRoot, gitTimeout)
	if err != nil || code != 0 {
		return ""
	}
	return out
}

// indexHasSessionRow 判断 index 的历史表里是否已有该会话的行。
func indexHasSessionRow(indexFile string, sessionNum int) bool {
	raw, err := os.ReadFile(indexFile)
	if err != nil {
		return false
	}
	rowRe := regexp.MustCompile(`^\|\s*` + strconv.Itoa(sessionNum) + `\s*\|`)
	inHistory := false
	for _, line := range PyReadLines(string(raw)) {
		if strings.Contains(line, "@@@auto:session-history") {
			inHistory = true
			continue
		}
		if strings.Contains(line, "@@@/auto:session-history") {
			inHistory = false
			continue
		}
		if inHistory && rowRe.MatchString(line) {
			return true
		}
	}
	return false
}

// entryDateOf 返回 marker 所在条目的 `**Date**:` 值。
//
// 上游在标记下方两行渲染它。这里扫一个短窗口而不是取固定偏移：这样即使
// 表头周围的空行数以后变了也还成立，同时在能碰到下一条记录之前就停住。
func entryDateOf(lines []string, markerIndex int) string {
	end := markerIndex + 6
	if end > len(lines) {
		end = len(lines)
	}
	for _, line := range lines[markerIndex+1 : end] {
		if m := entryDateRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			return m[1]
		}
	}
	return ""
}

// ResolveEffectiveMarker 返回这条记录实际携带的标记（跨两种指纹方案）。
//
// v2 标记只要存在就直接胜出——那是变更之后写下的每一条记录，且只需一次扫描。
//
// 否则去找一条用 v1 写下的待完成记录。那些标记只是一个哈希，但条目自己把
// `**Date**:` 渲染在标记下方，所以产生 v1 指纹的那个日期可以从条目本身恢复：
// 用那个日期重算一遍，与文件中实际写着的比对。这是精确的，不像 ±1 天的
// 窗口那样会在「隔了一个周末才重试」时悄悄失配。
//
// 返回 v1 标记时**不动那个条目**：它是一条即将被提交的在途记录，在修复
// 过程中改写它的标记会把它挪到一个状态机没有建模的位置。
func ResolveEffectiveMarker(devDir string, payload map[string]any, marker string) (string, error) {
	if len(findMarkerEntries(devDir, marker)) > 0 {
		return marker, nil
	}

	matches := map[string]bool{}
	for _, journal := range journalFiles(devDir) {
		raw, err := os.ReadFile(journal)
		if err != nil {
			continue
		}
		lines := PyReadLines(string(raw))
		for i, line := range lines {
			legacy := legacyMarkerRe.FindStringSubmatch(strings.TrimSpace(line))
			if legacy == nil {
				continue
			}
			date := entryDateOf(lines, i)
			if date == "" {
				continue
			}
			if computeLegacyFingerprint(payload, date) == legacy[1] {
				matches[strings.TrimSpace(line)] = true
			}
		}
	}

	if len(matches) > 1 {
		return "", fmt.Errorf(
			"在旧版标记方案下找到 %d 条与本记录匹配的待完成 journal 条目。拒绝猜测该续写哪一条——请删掉重复条目，或用 --idempotency-key 记录一次新会话。",
			len(matches))
	}
	if len(matches) == 1 {
		for m := range matches {
			return m, nil
		}
	}
	return marker, nil
}

// classifyRecord 判定这条确切记录的当前状态。
type classifyResult struct {
	State   string
	File    string
	Session int
}

func classifyRecord(repoRoot, devDir, indexFile, marker string) (classifyResult, error) {
	hits := findMarkerEntries(devDir, marker)
	if len(hits) == 0 {
		return classifyResult{State: SessionStateAbsent}, nil
	}
	if len(hits) > 1 {
		names := map[string]bool{}
		for _, h := range hits {
			names[filepath.Base(h.File)] = true
		}
		list := make([]string, 0, len(names))
		for n := range names {
			list = append(list, n)
		}
		sort.Strings(list)
		return classifyResult{}, fmt.Errorf(
			"找到 %d 条携带本记录标记的 journal 条目（%s）。拒绝猜测该续写哪一条——请删掉重复条目，或用 --idempotency-key 记录一次新会话。",
			len(hits), strings.Join(list, ", "))
	}

	hit := hits[0]
	if hit.Num < 0 {
		return classifyResult{}, fmt.Errorf(
			"%s 携带本记录的标记，但它上方没有 '## Session N:' 标题。这条待完成记录已损坏；请手工修好再重试。",
			filepath.Base(hit.File))
	}

	if head := contentAtHead(repoRoot, hit.File); head != "" && strings.Contains(head, marker) {
		return classifyResult{State: SessionStateCommitted, File: hit.File, Session: hit.Num}, nil
	}
	if indexHasSessionRow(indexFile, hit.Num) {
		return classifyResult{State: SessionStateIndexRecorded, File: hit.File, Session: hit.Num}, nil
	}
	if recordedTotal := maxSessionInIndexFile(indexFile); recordedTotal > hit.Num {
		return classifyResult{}, fmt.Errorf(
			"会话 %d 的 journal 条目没有 index 行，但 index.md 已经计到 %d 条会话。补这一行会改写一条更晚的记录——请手工整理 index.md。",
			hit.Num, recordedTotal)
	}
	return classifyResult{State: SessionStateJournalRecorded, File: hit.File, Session: hit.Num}, nil
}

func maxSessionInIndexFile(indexFile string) int {
	raw, err := os.ReadFile(indexFile)
	if err != nil {
		return 0
	}
	return maxSessionInIndex(string(raw))
}

// =============================================================================
// 渲染
// =============================================================================

// renderBulletSection 把一个 Markdown 段落渲染成列表；没有内容时返回 ""。
//
// 一个「一个值都没给」的段落会**整段消失**，而不是退化成一句占位文案。
func renderBulletSection(header string, items []string, bulletPrefix string) string {
	if len(items) == 0 {
		return ""
	}
	bullets := make([]string, 0, len(items))
	for _, item := range items {
		bullets = append(bullets, bulletPrefix+item)
	}
	return fmt.Sprintf("\n\n### %s\n\n%s", header, strings.Join(bullets, "\n"))
}

func renderMainChanges(changes []string, extra string) string {
	if len(changes) > 0 {
		return renderBulletSection("Main Changes", changes, "- ")
	}
	if extra != "" {
		return "\n\n### Main Changes\n\n" + extra
	}
	return ""
}

// generateSessionContent 渲染一条会话条目。
//
// 这个形状是**契约**而不是排版偏好：`## Session N:` 标题是编号推导的输入，
// 标记是重试收敛的输入，`### Summary` / `### Git Commits` / `### Status`
// 三个段落是人和 model 都在读的部分。换掉其中一个，下一次会话就会读不到
// 上一次发生了什么。
func generateSessionContent(
	sessionNum int,
	title string,
	evidence []CommitEvidence,
	summary, today, marker string,
	pkg, branch string,
	changes []string,
	extra string,
	tests []string,
	nextSteps []string,
) string {
	commitTable := ""
	if len(evidence) > 0 {
		var b strings.Builder
		b.WriteString("| Hash | Message |\n|------|---------|")
		for _, e := range evidence {
			b.WriteString("\n| `" + e.OID + "` | " + escapeMarkdownCell(e.Subject) + " |")
		}
		commitTable = b.String()
	} else {
		commitTable = "(No commits - planning session)"
	}

	packageLine := ""
	if pkg != "" {
		packageLine = "\n**Package**: " + pkg
	}
	branchLine := ""
	if branch != "" {
		branchLine = "\n**Branch**: `" + branch + "`"
	}

	mainChangesSection := renderMainChanges(changes, extra)
	testingSection := renderBulletSection("Testing", tests, "- [OK] ")
	nextStepsSection := renderBulletSection("Next Steps", nextSteps, "- ")

	var b strings.Builder
	b.WriteString("\n\n## Session " + strconv.Itoa(sessionNum) + ": " + title + "\n")
	b.WriteString(marker + "\n")
	b.WriteString("\n")
	b.WriteString("**Date**: " + today + "\n")
	b.WriteString("**Task**: " + title + packageLine + branchLine + "\n")
	b.WriteString("\n")
	b.WriteString("### Summary\n")
	b.WriteString("\n")
	b.WriteString(summary + mainChangesSection + "\n")
	b.WriteString("\n")
	b.WriteString("### Git Commits\n")
	b.WriteString("\n")
	b.WriteString(commitTable + testingSection + "\n")
	b.WriteString("\n")
	b.WriteString("### Status\n")
	b.WriteString("\n")
	b.WriteString("[OK] **Completed**" + nextStepsSection + "\n")
	return b.String()
}

func formatCommitDisplay(evidence []CommitEvidence) string {
	if len(evidence) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(evidence))
	for _, e := range evidence {
		parts = append(parts, "`"+e.OID+"`")
	}
	return strings.Join(parts, ", ")
}

// createNewJournalFile 建一个新的 journal 文件；写入失败返回 error。
func createNewJournalFile(devDir string, num int, developer, today string, maxLines int) error {
	header := journalHeaderForPartAt(
		developer, num, fmt.Sprintf("%s%d.md", FileJournal, num-1), maxLines, today)
	return WriteTextHostNewline(filepath.Join(devDir, fmt.Sprintf("%s%d.md", FileJournal, num)), header, 0o644)
}

// countJournalFiles 统计 journal 文件并返回表格行。
func countJournalFiles(devDir string, activeNum int) string {
	activeFile := fmt.Sprintf("%s%d.md", FileJournal, activeNum)
	type row struct {
		name  string
		num   int
		lines int
	}
	var rows []row
	for _, f := range journalFiles(devDir) {
		stem := strings.TrimSuffix(filepath.Base(f), ".md")
		num := 0
		if m := journalFirstNumRe.FindStringSubmatch(stem); m != nil {
			num, _ = strconv.Atoi(m[1])
		}
		raw, _ := os.ReadFile(f)
		rows = append(rows, row{filepath.Base(f), num, len(PyReadLines(string(raw)))})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].num > rows[j].num })

	out := make([]string, 0, len(rows))
	for _, r := range rows {
		status := "Archived"
		if r.name == activeFile {
			status = "Active"
		}
		out = append(out, fmt.Sprintf("| `%s` | ~%d | %s |", r.name, r.lines, status))
	}
	return strings.Join(out, "\n")
}

// updateIndex 把新会话写进 index.md。
//
// 三个 `@@@auto:` 区块的语义各不相同：`current-status` 是「现在在哪」、
// `active-documents` 是「哪些文件多大」、`session-history` 是「都干过什么」。
// 缺 `@@@auto:current-status` 时直接失败，而不是「尽力补一个」——一个被
// 工具猜出来的索引文件比一个报错的索引文件更糟。
func (r *recorder) updateIndex(indexFile, devDir, title string, evidence []CommitEvidence, newSession int, activeFile, today, branch string) error {
	commitDisplay := formatCommitDisplay(evidence)

	activeNum := 0
	if m := journalFirstNumRe.FindStringSubmatch(activeFile); m != nil {
		activeNum, _ = strconv.Atoi(m[1])
	}
	filesTable := countJournalFiles(devDir, activeNum)

	r.logf("正在为会话 %d 更新 index.md……", newSession)
	r.logf("  标题: %s", title)
	r.logf("  提交: %s", commitDisplay)
	r.logf("  活跃文件: %s", activeFile)
	r.logf("")

	raw, err := os.ReadFile(indexFile)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", indexFile, err)
	}
	content := string(raw)
	if !strings.Contains(content, "@@@auto:current-status") {
		return fmt.Errorf("index.md 里找不到 @@@auto: 标记，请先确保它们存在")
	}

	var newLines []string
	inCurrentStatus := false
	inActiveDocuments := false
	inSessionHistory := false
	headerWritten := false

	histHeader6 := regexp.MustCompile(`^\|\s*#\s*\|\s*Date\s*\|\s*Title\s*\|\s*Commits\s*\|\s*Branch\s*\|\s*Base Branch\s*\|\s*$`)
	histHeader5 := regexp.MustCompile(`^\|\s*#\s*\|\s*Date\s*\|\s*Title\s*\|\s*Commits\s*\|\s*Branch\s*\|\s*$`)
	histHeader4 := regexp.MustCompile(`^\|\s*#\s*\|\s*Date\s*\|\s*Title\s*\|\s*Commits\s*\|\s*$`)
	histSep := regexp.MustCompile(`^\|[-| ]+\|\s*$`)

	for _, line := range PyReadLines(content) {
		switch {
		case strings.Contains(line, "@@@auto:current-status"):
			newLines = append(newLines, line)
			inCurrentStatus = true
			newLines = append(newLines,
				fmt.Sprintf("- **Active File**: `%s`", activeFile),
				fmt.Sprintf("- **Total Sessions**: %d", newSession),
				fmt.Sprintf("- **Last Active**: %s", today))
			continue

		case strings.Contains(line, "@@@/auto:current-status"):
			inCurrentStatus = false
			newLines = append(newLines, line)
			continue

		case strings.Contains(line, "@@@auto:active-documents"):
			newLines = append(newLines, line)
			inActiveDocuments = true
			newLines = append(newLines, "| File | Lines | Status |", "|------|-------|--------|", filesTable)
			continue

		case strings.Contains(line, "@@@/auto:active-documents"):
			inActiveDocuments = false
			newLines = append(newLines, line)
			continue

		case strings.Contains(line, "@@@auto:session-history"):
			newLines = append(newLines, line)
			inSessionHistory = true
			headerWritten = false
			continue

		case strings.Contains(line, "@@@/auto:session-history"):
			inSessionHistory = false
			newLines = append(newLines, line)
			continue
		}

		if inCurrentStatus || inActiveDocuments {
			continue
		}

		if inSessionHistory {
			// 把旧的 4/6 列表头迁移成 5 列的 Branch-only 历史。
			if histHeader6.MatchString(line) || histHeader5.MatchString(line) || histHeader4.MatchString(line) {
				newLines = append(newLines, "| # | Date | Title | Commits | Branch |")
				continue
			}
			if histSep.MatchString(line) && !headerWritten {
				newLines = append(newLines,
					"|---|------|-------|---------|--------|",
					fmt.Sprintf("| %d | %s | %s | %s | `%s` |", newSession, today, title, commitDisplay, branchOrDash(branch)))
				headerWritten = true
				continue
			}
			newLines = append(newLines, line)
			continue
		}

		newLines = append(newLines, line)
	}

	// index.md 归宿主换行那一组：Windows 上是 CRLF。
	return WriteTextHostNewline(indexFile, strings.Join(newLines, "\n"), 0o644)
}

func branchOrDash(branch string) string {
	if branch == "" {
		return "-"
	}
	return branch
}

// =============================================================================
// 自动提交
// =============================================================================

// SafeTrellisPathsToAdd 返回自动提交该 stage 的仓库相对路径。
//
// 只包含磁盘上确实存在的路径，避免把不存在的参数交给 git。
//
// 范围契约（对应上游 #303）：传了 taskName 时，任务那一段**只** stage 那个
// 目录，绝不 `tasks/` 全量遍历——并行窗口里另一个任务目录的脏改动不该被
// 卷进这次自动提交。
func SafeTrellisPathsToAdd(repoRoot, taskName string) []string {
	var paths []string

	if dev := Developer(repoRoot); dev != "" {
		ws := filepath.Join(WorkflowDir(repoRoot), DirWorkspace, dev)
		if info, err := os.Stat(ws); err == nil && info.IsDir() {
			for _, f := range journalFiles(ws) {
				paths = append(paths, DirWorkflow+"/"+DirWorkspace+"/"+dev+"/"+filepath.Base(f))
			}
			indexMD := filepath.Join(ws, FileRepoIndex)
			if info, err := os.Stat(indexMD); err == nil && !info.IsDir() {
				paths = append(paths, DirWorkflow+"/"+DirWorkspace+"/"+dev+"/"+FileRepoIndex)
			}
		}
	}

	tasksDir := TasksDir(repoRoot)
	if info, err := os.Stat(tasksDir); err != nil || !info.IsDir() {
		return paths
	}

	if taskName != "" {
		active := filepath.Join(tasksDir, taskName)
		if info, err := os.Stat(active); err == nil && info.IsDir() {
			paths = append(paths, DirWorkflow+"/"+DirTasks+"/"+taskName)
		}
		archived := filepath.Join(tasksDir, DirArchive, taskName)
		if info, err := os.Stat(archived); err == nil && info.IsDir() {
			paths = append(paths, DirWorkflow+"/"+DirTasks+"/"+DirArchive+"/"+taskName)
		}
		return paths
	}

	entries, err := os.ReadDir(tasksDir)
	if err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() && e.Name() != DirArchive {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			paths = append(paths, DirWorkflow+"/"+DirTasks+"/"+name)
		}
	}
	if info, err := os.Stat(ArchiveDir(repoRoot)); err == nil && info.IsDir() {
		paths = append(paths, DirWorkflow+"/"+DirTasks+"/"+DirArchive)
	}
	return paths
}

// isGitWorktreeLinked 判断 repoRoot 是一个链接进来的 worktree（而非主工作树）。
func isGitWorktreeLinked(repoRoot string) bool {
	codeDir, gitDir, _, errDir := RunGitFull([]string{"rev-parse", "--git-dir"}, repoRoot, gitTimeout)
	codeCommon, gitCommon, _, errCommon := RunGitFull([]string{"rev-parse", "--git-common-dir"}, repoRoot, gitTimeout)
	if errDir != nil || errCommon != nil || codeDir != 0 || codeCommon != 0 {
		return false
	}
	a, err := filepath.Abs(filepath.Join(repoRoot, strings.TrimSpace(gitDir)))
	if err != nil {
		return false
	}
	b, err := filepath.Abs(filepath.Join(repoRoot, strings.TrimSpace(gitCommon)))
	if err != nil {
		return false
	}
	return a != b
}

// warnIfParallelWorktree 是给并行 worktree 的一条非阻塞提示。
func (r *recorder) warnIfParallelWorktree() {
	if !r.cfg.SessionAutoCommit() {
		return
	}
	if !isGitWorktreeLinked(r.repoRoot) {
		return
	}
	r.logf("[NOTE] 在启用了 session_auto_commit 的 git worktree 里运行：journal-*.md " +
		"会经 .gitattributes 自动合并，但 index.md 在并行 worktree/分支之间的冲突是预期内的，" +
		"任选一侧解决即可（任务状态在 task.json 里，不在 index.md 里）。")
}

// autoCommitWorkspace 只 stage Trellis 自有工作区路径与当前任务目录后提交。
//
// 路径范围限制在明确列举的产品上：当前开发者的 journal 文件 + index.md，
// 以及**仅**当前任务目录。绝不 `git add` 整棵 `.trellis/`，也绝不遍历所有
// 活跃任务目录（上游 #303：并行窗口里别的任务目录的脏改动不能被卷进来）。
// 若 `.gitignore` 挡住了这些具体路径，就告警并跳过——**永不**用 `-f` 重试。
//
// 遵守 `session_auto_commit`：为 false 时立即返回，不碰 git（journal /
// index 仍已落盘）。
func (r *recorder) autoCommitWorkspace() string {
	if !r.cfg.SessionAutoCommit() {
		r.logf("[OK] session_auto_commit: false —— 跳过 git stage/commit。")
		return CommitOutcomeSkipped
	}

	// 根本不是 git 仓库：与「被 gitignore」一样，这是用户配置出来的环境，
	// 不是一次瞬时的 git 错误——重试永远不会成功，所以不能走 FAILED。
	if code, _, _, err := RunGitFull([]string{"rev-parse", "--is-inside-work-tree"}, r.repoRoot, gitTimeout); err != nil || code != 0 {
		r.logf("[WARN] 不是 git 仓库 —— journal/index 已写入，跳过自动提交。")
		return CommitOutcomeBlocked
	}

	commitMsg := r.cfg.SessionCommitMessage()

	// 解析当前任务，把 stage 范围收窄到它的目录。
	active := ResolveActiveTaskFull(r.repoRoot, ResolveOptions{
		ContextKeyOverride:      r.opts.ContextKey,
		AllowEnvironmentContext: true,
	})
	taskName := ""
	if active.TaskRef != "" {
		taskName = filepath.Base(filepath.FromSlash(active.TaskRef))
	}

	var paths []string
	if taskName != "" {
		paths = SafeTrellisPathsToAdd(r.repoRoot, taskName)
	} else {
		// 当前任务未知（0 个或 ≥2 个并行会话——正是 #303 说的场景）。
		// 不要退回「遍历 tasks_dir」的老路，那会把别的任务的脏目录漏进来。
		for _, p := range SafeTrellisPathsToAdd(r.repoRoot, "") {
			if !strings.HasPrefix(p, DirWorkflow+"/"+DirTasks+"/") {
				paths = append(paths, p)
			}
		}
	}
	if len(paths) == 0 {
		r.logf("[OK] 没有需要提交的工作区改动。")
		return CommitOutcomeSkipped
	}

	addArgs := append([]string{"add", "--"}, paths...)
	code, _, addErr, err := RunGitFull(addArgs, r.repoRoot, ProbeTimeout)
	if err != nil || code != 0 {
		if strings.Contains(strings.ToLower(addErr), "ignored by") {
			r.printGitignoreWarning(paths)
			return CommitOutcomeBlocked
		}
		msg := strings.TrimSpace(addErr)
		if msg == "" {
			msg = "未知错误"
		}
		r.logf("[WARN] git add 失败: %s", msg)
		return CommitOutcomeFailed
	}

	diffArgs := append([]string{"diff", "--cached", "--quiet", "--"}, paths...)
	if code, _, _, err := RunGitFull(diffArgs, r.repoRoot, ProbeTimeout); err == nil && code == 0 {
		r.logf("[OK] 没有需要提交的工作区改动。")
		return CommitOutcomeSkipped
	}

	// 带上显式 pathspec 提交：裸 `git commit` 会把开发者在本脚本运行前
	// 已经 stage 好的无关内容一起扫进这次 chore 提交（上游 #579）。
	commitArgs := append([]string{"commit", "-m", commitMsg, "--"}, paths...)
	code, _, commitErr, err := RunGitFull(commitArgs, r.repoRoot, ProbeTimeout)
	if err == nil && code == 0 {
		r.logf("[OK] 已自动提交: %s", commitMsg)
		return CommitOutcomeDone
	}
	r.logf("[WARN] 自动提交失败: %s", strings.TrimSpace(commitErr))
	return CommitOutcomeFailed
}

// printGitignoreWarning 向用户（以及任何读日志的 AI）解释该怎么做。
//
// 关键是要写出那句**否定示例** `Do NOT use `git add -f .trellis/“：
// 上游记录过一次真实事故——一个 AI 读到「git add 失败」后自作主张改用
// `git add -f .trellis/`，把 548 个文件、83474 行缓存与备份提交进了仓库。
func (r *recorder) printGitignoreWarning(paths []string) {
	r.logf("[WARN] git add 失败：这些 .trellis/ 路径被你的 .gitignore 忽略了。")
	r.logf("[WARN] 跳过自动提交。journal/任务文件仍然写到了磁盘上，")
	r.logf("[WARN] git 没有被改动。")
	r.logf("[WARN]")
	r.logf("[WARN] Trellis 管理的这些具体路径应当被跟踪：")
	for _, p := range paths {
		r.logf("[WARN]   %s", p)
	}
	r.logf("[WARN]")
	r.logf("[WARN] 建议：把 .gitignore 里的 `.trellis/` 换成应当保留忽略的具体子路径，例如：")
	for _, sub := range []string{".trellis/.backup-*", ".trellis/worktrees/", ".trellis/.template-hashes.json", ".trellis/.runtime/", ".trellis/.cache/"} {
		r.logf("[WARN]   %s", sub)
	}
	r.logf("[WARN]")
	r.logf("[WARN] 或者，如果你确实想让 .trellis/ 只留在本地，就在 .trellis/config.yaml 里设置：")
	r.logf("[WARN]   session_auto_commit: false")
	r.logf("[WARN] 这样各命令会完全跳过 git，你可以自己用 `git status` / `git add` / `git commit` 复核。")
	r.logf("[WARN]")
	r.logf("[WARN] 不要用 `git add -f .trellis/` —— 它会把备份、worktree 与运行时缓存都拉进来，")
	r.logf("[WARN] 而那些东西永远不该被提交。")
}

func (r *recorder) printCommitCheckpoint(sessionNum int, journalName string) {
	r.logf("")
	r.logf("[BLOCKED] 检查点：会话 %d 已经记录在 %s 与 index.md 里，但自动提交没有完成。", sessionNum, journalName)
	r.logf("[BLOCKED] 这条待完成的记录按原样保留 —— 没有任何东西被回滚。")
	r.logf("[BLOCKED] 修好上面的 git 错误，然后重跑完全相同的命令：它会从提交这一步接着做，不会多出一条会话。")
}

// =============================================================================
// 主流程
// =============================================================================

// AddSession 记录一次会话；被中断的那次会被续做而不是重复追加。
func AddSession(repoRoot string, opts SessionRecordOptions) (SessionRecordResult, error) {
	r := &recorder{repoRoot: repoRoot, opts: opts}
	out := SessionRecordResult{}

	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return out, err
	}
	r.cfg = cfg

	r.warnIfParallelWorktree()

	developer := Developer(repoRoot)
	if developer == "" {
		return out, fmt.Errorf("开发者身份未初始化。\n" + DeveloperHint)
	}
	devDir := WorkspaceDir(repoRoot)
	if devDir == "" {
		return out, fmt.Errorf("找不到工作区目录")
	}

	// ------------------------------------------------------------------
	// 预检 —— 下列每一项都成功之前，不写任何字节。
	// ------------------------------------------------------------------
	if opts.IdempotencyKey != "" && !idempotencyKeyRe.MatchString(opts.IdempotencyKey) {
		return out, fmt.Errorf("非法的 --idempotency-key %q：需要 1-64 个 [A-Za-z0-9._-] 字符", opts.IdempotencyKey)
	}

	tokens, err := parseCommitTokens(opts.Commit)
	if err != nil {
		return out, err
	}
	overrides, err := parseSubjectOverrides(opts.CommitSubjects)
	if err != nil {
		return out, err
	}
	evidence, err := buildCommitEvidence(repoRoot, tokens, overrides)
	if err != nil {
		return out, err
	}

	maxLines := cfg.MaxJournalLines()
	indexFile := filepath.Join(devDir, FileRepoIndex)
	today := Today()

	summary := opts.Summary
	if summary == "" {
		summary = "Session summary was not supplied."
	}

	// 分支与包在指纹之前解析：它们是指纹的输入。
	activeRef := ResolveActiveTaskFull(repoRoot, ResolveOptions{
		ContextKeyOverride:      opts.ContextKey,
		AllowEnvironmentContext: true,
	})
	var task *TaskInfo
	if activeRef.TaskRef != "" {
		if abs, rerr := ResolveTaskRef(activeRef.TaskRef, repoRoot); rerr == nil {
			task, _ = LoadTask(abs)
		}
	}

	pkg, err := r.resolvePackageName(opts.Package, task)
	if err != nil {
		return out, err
	}
	branch := r.resolveSessionBranch(opts.Branch, task)

	payload := fingerprintPayload(
		developer, opts.Title, summary, pkg, branch, evidence,
		opts.Changes, opts.Content, opts.Tests, opts.NextSteps, opts.IdempotencyKey,
	)
	marker := renderMarker(computeRecordFingerprint(payload))

	// today 不再是指纹输入：记录必须能被它自己的重试在跨过日期变更后找到。
	// 它仍然用于渲染条目的日期。
	marker, err = ResolveEffectiveMarker(devDir, payload, marker)
	if err != nil {
		return out, err
	}

	state, err := classifyRecord(repoRoot, devDir, indexFile, marker)
	if err != nil {
		return out, err
	}

	if state.State == SessionStateCommitted && opts.IdempotencyKey != "" {
		r.logf("[OK] 带有幂等键 '%s' 的会话 %d 已经记录并提交在 %s 里；无需操作。",
			opts.IdempotencyKey, state.Session, filepath.Base(state.File))
		out.Session, out.Journal, out.State = state.Session, filepath.Base(state.File), state.State
		out.Marker, out.Noop, out.Commits = marker, true, evidence
		out.Branch, out.Package, out.IndexPath = branch, pkg, indexFile
		out.Log = r.buf.String()
		return out, nil
	}

	// 一条已提交的记录是「完成了」的，所以稍后一条完全相同的请求是一次
	// 合理的新会话。它绝不能复用那个已提交的标记：两条携带同一标记的
	// 条目会让之后每一次运行都变成有歧义的，而 classifyRecord 拒绝在它们
	// 之间猜测。改为推进到这条记录的下一个 generation。标记始终是
	// (payload, generation) 的纯函数，所以新条目的重试还能算出同一个标记
	// 并继续续做；generation 0 完全不写这个字段，使首次的标记与既有方案
	// 逐字节相同。
	generation := 0
	for state.State == SessionStateCommitted {
		generation++
		gen := make(map[string]any, len(payload)+1)
		for k, v := range payload {
			gen[k] = v
		}
		gen["generation"] = generation
		marker = renderMarker(computeRecordFingerprint(gen))
		state, err = classifyRecord(repoRoot, devDir, indexFile, marker)
		if err != nil {
			return out, err
		}
	}

	r.logf("========================================")
	r.logf("ADD SESSION")
	r.logf("========================================")
	r.logf("")

	// ------------------------------------------------------------------
	// absent → journal-recorded
	// ------------------------------------------------------------------
	var targetFile string
	var targetNum, newSession int
	resumed := false

	if state.State == SessionStateAbsent {
		journalFile, currentNum, currentLines := latestJournalInfo(devDir)
		newSession = resolveNextSession(repoRoot, devDir, indexFile)

		sessionContent := generateSessionContent(
			newSession, opts.Title, evidence, summary, today, marker, pkg, branch,
			opts.Changes, opts.Content, opts.Tests, opts.NextSteps)
		contentLines := len(PyReadLines(sessionContent))

		r.logf("会话: %d", newSession)
		r.logf("标题: %s", opts.Title)
		r.logf("提交: %s", formatCommitDisplay(evidence))
		r.logf("")
		r.logf("当前 journal 文件: %s%d.md", FileJournal, currentNum)
		r.logf("当前行数: %d", currentLines)
		r.logf("新内容行数: %d", contentLines)
		r.logf("追加后总行数: %d", currentLines+contentLines)
		r.logf("")

		targetFile, targetNum = journalFile, currentNum

		if currentLines+contentLines > maxLines {
			targetNum = currentNum + 1
			r.logf("[!] 超过 %d 行，创建 %s%d.md", maxLines, FileJournal, targetNum)
			if err := createNewJournalFile(devDir, targetNum, developer, today, maxLines); err != nil {
				return out, fmt.Errorf("创建 %s%d.md 失败；没有记录任何内容: %w", FileJournal, targetNum, err)
			}
			targetFile = filepath.Join(devDir, fmt.Sprintf("%s%d.md", FileJournal, targetNum))
			r.logf("已创建: %s", targetFile)
		}

		if targetFile == "" {
			return out, fmt.Errorf("没有可追加的 journal 文件。请先运行 `specrune` 的开发者初始化。")
		}

		existing := ""
		if raw, rerr := os.ReadFile(targetFile); rerr == nil {
			existing = string(raw)
		} else if !os.IsNotExist(rerr) {
			return out, fmt.Errorf("无法读取 %s: %w", targetFile, rerr)
		}

		if err := WriteTextHostNewline(targetFile, existing+sessionContent, 0o644); err != nil {
			return out, fmt.Errorf("把会话追加到 %s 失败；原有 journal 内容完好，没有记录任何内容: %w",
				filepath.Base(targetFile), err)
		}
		r.logf("[OK] 已把会话追加到 %s", filepath.Base(targetFile))
		state.State = SessionStateJournalRecorded
	} else {
		if state.File == "" || state.Session <= 0 {
			return out, fmt.Errorf("恢复状态 '%s' 却没有对应的 journal 条目", state.State)
		}
		targetFile = state.File
		newSession = state.Session
		targetNum = 0
		if m := journalFirstNumRe.FindStringSubmatch(strings.TrimSuffix(filepath.Base(targetFile), ".md")); m != nil {
			targetNum, _ = strconv.Atoi(m[1])
		}
		resumed = true
		r.logf("[RESUME] 会话 %d 已经在 %s 里且未提交；从 '%s' 继续，而不是再追加一次。",
			newSession, filepath.Base(targetFile), state.State)
		r.logf("")
	}

	r.logf("")

	// ------------------------------------------------------------------
	// journal-recorded → index-recorded
	// ------------------------------------------------------------------
	activeFile := fmt.Sprintf("%s%d.md", FileJournal, targetNum)
	if state.State == SessionStateJournalRecorded {
		if err := r.updateIndex(indexFile, devDir, opts.Title, evidence, newSession, activeFile, today, branch); err != nil {
			return out, fmt.Errorf(
				"[BLOCKED] 检查点：会话 %d 已经在 %s 里，但 index.md 没有更新（%v）。修好 index.md，然后重跑完全相同的命令即可补上这一行而不会多出一条会话。",
				newSession, activeFile, err)
		}
		state.State = SessionStateIndexRecorded
	} else {
		r.logf("[OK] index.md 已经记录了会话 %d。", newSession)
	}

	r.logf("")
	r.logf("========================================")
	r.logf("[OK] 会话 %d 记录成功！", newSession)
	r.logf("========================================")
	r.logf("")
	r.logf("已更新的文件:")
	r.logf("  - %s", filepath.Base(targetFile))
	r.logf("  - index.md")

	out = SessionRecordResult{
		Session:   newSession,
		Journal:   filepath.Base(targetFile),
		State:     state.State,
		Marker:    marker,
		Resumed:   resumed,
		Branch:    branch,
		Package:   pkg,
		Commits:   evidence,
		IndexPath: indexFile,
	}

	// ------------------------------------------------------------------
	// index-recorded → committed
	// ------------------------------------------------------------------
	if !opts.NoCommit {
		r.logf("")
		outcome := r.autoCommitWorkspace()
		out.Commit = outcome

		if outcome == CommitOutcomeFailed {
			r.printCommitCheckpoint(newSession, filepath.Base(targetFile))
			out.Log = r.buf.String()
			return out, fmt.Errorf("会话 %d 已记录，但自动提交失败", newSession)
		}
		if outcome == CommitOutcomeDone {
			committed := contentAtHead(repoRoot, targetFile)
			if committed == "" || !strings.Contains(committed, marker) {
				r.logf("[WARN] 自动提交报告成功，但 HEAD 上的 %s 里没有这条会话记录。", filepath.Base(targetFile))
				r.printCommitCheckpoint(newSession, filepath.Base(targetFile))
				out.Log = r.buf.String()
				return out, fmt.Errorf("自动提交后的校验未通过")
			}
		}
	}

	out.Log = r.buf.String()
	return out, nil
}
