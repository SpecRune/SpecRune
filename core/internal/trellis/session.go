package trellis

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 本文件实现「记录一次会话」：把收尾证据写成一条逐会话权威记录
// `.specrune/sessions/<id>.md`（req:sessions-memory#session-record-authoritative）。
//
// 为什么值得为它单独写一份「重实现」而不是「调一下上游脚本」：
//
//  1. **它是工作流的收尾动作**。前面所有步骤（建任务、跑子代理、检查）
//     产生的证据，最终都要落到这一份记录上。它给人读，也给下一次会话的
//     model 读。
//  2. **它有重试语义**。一次记录跨了「写记录文件」与「自动提交」两步，
//     任何一步都可能被中断（Ctrl-C、git 报错、断电）。收敛键是记录头里的
//     session 标识：重跑同一条命令覆盖同一条记录，而不是写下第二条。
//  3. **它不依赖全局计数器**。显示序号 `#N` 是读侧（timeline.go）把逐会话
//     记录按时间投影出来的，稳定 ID 才是唯一寻址——
//     并行会话 / worktree 各写各的文件，合并不会撞号。
//
// 复刻清单（任何一条错了都会产生静默的、只在特定路径上出现的差异）：
//
//   - 记录格式 = YAML 风格 frontmatter + 与 journal 同构的正文章节，读侧的
//     字段抽取规则原样可用（sessionrecord.go）。
//   - 自动提交只 stage 明确列举的产品路径（本次记录 + 当前任务目录），且
//     **永不**用 `git add -f` 重试。

// =============================================================================
// 常量与状态
// =============================================================================

const (
	sessionMaxSubjectLen = 500
)

// 记录操作的状态。旧的三段式（journal-recorded → index-recorded → committed）
// 随 index 退役收敛为单一「记录已落盘」态：提交是否完成由记录 status 字段表达。
const (
	// SessionStateRecorded：记录文件已经写到磁盘。
	SessionStateRecorded = "recorded"
	// SessionStatePending：记录已落盘但自动提交未完成（status: Pending）。
	SessionStatePending = "pending"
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
	commitTokenRe = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	// idempotencyKeyRe 校验调用方给的幂等键；它随记录文件持久化（可选键）。
	idempotencyKeyRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// =============================================================================
// 输入与输出
// =============================================================================

// CommitEvidence 是一条「提交 OID + 它的真实主题」。
//
// 两个字段必须成对出现，且主题必须来自本地对象库或调用方显式给出。
// 上游在这一点上很硬：解析不了的 OID 直接让整条命令失败，**不写占位文案**。
// 理由是一旦允许「无法解析」写成一句人话，记录里就会混进永远查不实的
// 证据，而记录的价值恰恰在于它可被追溯。
type CommitEvidence struct {
	OID     string `json:"oid"`
	Subject string `json:"subject"`
}

// SessionRecordOptions 是一次「记录会话」的输入。
type SessionRecordOptions struct {
	// Title 是会话标题（记录的 title 字段与时间线标题）。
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
	// NoCommit 为真时跳过自动提交（记录文件仍会落盘）。
	NoCommit bool
	// Package 是显式包名；空串时从活跃任务与 default_package 推断。
	Package string
	// Branch 是显式分支名；空串时按「任务分支 → 当前分支」推断。
	Branch string
	// CommitSubjects 是 `oid=subject` 形式的显式主题，用于本地解析不了的
	// 提交（已 amend、尚未 fetch）。必须与 Commit 一对一。
	CommitSubjects []string
	// IdempotencyKey 是调用方给的幂等键，随记录文件持久化（可选键）。重试
	// 收敛本身按 `session` 标识（req:sessions-memory#record-write-flow-retry）；幂等键用于跨会话识别「同一笔记录」。
	IdempotencyKey string
	// ContextKey 指定会话身份（重试收敛键 + 确定自动提交该 stage 哪个任务目录）。
	ContextKey string
	// Platform 是调用方**已经解析出**的平台名（记录 frontmatter 的 platform）。
	//
	// 为什么由调用方传：本层的 DetectPlatform() 只认环境变量与可执行文件路径，
	// 而 OpenCode 的 bash 里三者皆无——平台信息在 CLI 边界就已经算出来了
	// （ResolveSessionFor 内建 contextKey 前缀兜底），在这层重算是丢掉它。
	// 空串表示未解析，由本层按 contextKey 前缀 → DetectPlatform() 依次回落。
	Platform string
	// Log 是进度输出目标。同样的内容也会进返回结果的 Log 字段。
	Log io.Writer
}

// SessionRecordResult 是一次记录的结果。
type SessionRecordResult struct {
	// Session 是记录在合并投影里的显示序号（#N，读侧派生；写入后即时计算）。
	Session int `json:"session"`
	// Record 是记录文件名（`<id>.md`）。
	Record string `json:"record"`
	// State 是记录状态（recorded / pending / committed）。
	State string `json:"state"`
	// Commit 是自动提交的结局（committed / skipped / blocked / failed）。
	Commit string `json:"commit,omitempty"`
	// Resumed 表示本次覆盖了同 session 的既有记录，而不是新写一条。
	Resumed bool `json:"resumed,omitempty"`
	// Branch / Package 是本次解析出的落盘取值（便于调用方与看板对齐）。
	Branch  string           `json:"branch,omitempty"`
	Package string           `json:"package,omitempty"`
	Commits []CommitEvidence `json:"commits,omitempty"`
	// Log 是累积的进度输出（含警告与阻塞检查点）。
	Log string `json:"log,omitempty"`
}

// recorder 承载一次记录过程中共享的状态与输出。
type recorder struct {
	repoRoot string
	opts     SessionRecordOptions
	cfg      *Config

	// recordRel 是本次要 stage 的记录文件（仓库相对 POSIX 路径）。自动提交只
	// stage 它 + 当前任务目录，不扫整个 sessions 目录（req:sessions-memory#record-write-flow-retry / 上游 #303）。
	recordRel string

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
//     差这一条，行数统计会永远多 1。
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

// journalFiles 返回 devDir 下所有 journal-*.md，按编号升序。
//
// 仅供一次性转换器（legacyjournal.go）使用：读侧（timeline.go）已收敛为只读
// 逐会话记录，不再引用它。保留在包内与转换器同处，保证「什么算一个条目」与
// 迁移前读侧是同一份定义。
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
	for part := range strings.SplitSeq(raw, ",") {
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
		before, after, ok := strings.Cut(raw, "=")
		if !ok {
			return nil, fmt.Errorf("非法的 --commit-subject %q：需要 <oid>=<subject> 形式", raw)
		}
		oidPart, subject := before, after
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
		found := slices.Contains(tokens, oid)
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

// resolveSessionBranch 解析记录里要写的分支，不轻信过期的 task.json。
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

// contentAtHead 返回 path 在 HEAD 上的内容；HEAD 上没有它时返回 ""。
//
// `./` 前缀让路径按 cwd 解析。单独的 `HEAD:<path>` 是相对 **git 顶层** 的，
// 而 git 顶层不总是 repo_root——Trellis 根是「最近的一个含 `.specrune/`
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

// =============================================================================
// 自动提交
// =============================================================================

// SafeTrellisPathsToAdd 返回自动提交该 stage 的仓库相对路径。
//
// 只包含磁盘上确实存在的路径，避免把不存在的参数交给 git。
//
// 范围契约（对应上游 #303 / req:sessions-memory#record-write-flow-retry）：stage 范围 = **本次新写的记录文件** +
// 当前任务目录（传了 taskName 时只 stage 那一个目录，绝不 `tasks/` 全量遍历）。
// 不再 stage workspace：journal 停止写入、index 不再生成，旧文件由 import 迁移（req:sessions-memory#journal-to-session-conversion）。
// sessionRecord 是仓库相对 POSIX 路径（如 `.specrune/sessions/<id>.md`）；为空
// 或文件不存在时跳过。
func SafeTrellisPathsToAdd(repoRoot, taskName, sessionRecord string) []string {
	var paths []string

	if sessionRecord != "" {
		abs := filepath.Join(repoRoot, filepath.FromSlash(sessionRecord))
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			paths = append(paths, sessionRecord)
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

// autoCommitWorkspace 只 stage 本次记录文件与当前任务目录后提交。
//
// 路径范围限制在明确列举的产品上：本次新写的 `.specrune/sessions/<id>.md`
// 以及**仅**当前任务目录。绝不 `git add` 整棵 `.specrune/`，也绝不遍历所有
// 活跃任务目录（上游 #303：并行窗口里别的任务目录的脏改动不能被卷进来）。
// 若 `.gitignore` 挡住了这些具体路径，就告警并跳过——**永不**用 `-f` 重试。
//
// 遵守 `session_auto_commit`：为 false 时立即返回，不碰 git（记录仍已落盘）。
func (r *recorder) autoCommitWorkspace() string {
	if !r.cfg.SessionAutoCommit() {
		r.logf("[OK] session_auto_commit: false —— 跳过 git stage/commit。")
		return CommitOutcomeSkipped
	}

	// 根本不是 git 仓库：与「被 gitignore」一样，这是用户配置出来的环境，
	// 不是一次瞬时的 git 错误——重试永远不会成功，所以不能走 FAILED。
	if code, _, _, err := RunGitFull([]string{"rev-parse", "--is-inside-work-tree"}, r.repoRoot, gitTimeout); err != nil || code != 0 {
		r.logf("[WARN] 不是 git 仓库 —— 记录已写入，跳过自动提交。")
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
		paths = SafeTrellisPathsToAdd(r.repoRoot, taskName, r.recordRel)
	} else {
		// 当前任务未知（0 个或 ≥2 个并行会话——正是 #303 说的场景）。
		// 不要退回「遍历 tasks_dir」的老路，那会把别的任务的脏目录漏进来。
		for _, p := range SafeTrellisPathsToAdd(r.repoRoot, "", r.recordRel) {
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
// 关键是要写出那句**否定示例** `Do NOT use `git add -f .specrune/“：
// 上游记录过一次真实事故——一个 AI 读到「git add 失败」后自作主张改用
// `git add -f .specrune/`，把 548 个文件、83474 行缓存与备份提交进了仓库。
func (r *recorder) printGitignoreWarning(paths []string) {
	r.logf("[WARN] git add 失败：这些 .specrune/ 路径被你的 .gitignore 忽略了。")
	r.logf("[WARN] 跳过自动提交。记录/任务文件仍然写到了磁盘上，")
	r.logf("[WARN] git 没有被改动。")
	r.logf("[WARN]")
	r.logf("[WARN] Trellis 管理的这些具体路径应当被跟踪：")
	for _, p := range paths {
		r.logf("[WARN]   %s", p)
	}
	r.logf("[WARN]")
	r.logf("[WARN] 建议：把 .gitignore 里的 `.specrune/` 换成应当保留忽略的具体子路径，例如：")
	for _, sub := range []string{".specrune/.backup-*", ".specrune/worktrees/", ".specrune/.template-hashes.json", ".specrune/.runtime/", ".specrune/.cache/"} {
		r.logf("[WARN]   %s", sub)
	}
	r.logf("[WARN]")
	r.logf("[WARN] 或者，如果你确实想让 .specrune/ 只留在本地，就在 .specrune/config.yaml 里设置：")
	r.logf("[WARN]   session_auto_commit: false")
	r.logf("[WARN] 这样各命令会完全跳过 git，你可以自己用 `git status` / `git add` / `git commit` 复核。")
	r.logf("[WARN]")
	r.logf("[WARN] 不要用 `git add -f .specrune/` —— 它会把备份、worktree 与运行时缓存都拉进来，")
	r.logf("[WARN] 而那些东西永远不该被提交。")
}

func (r *recorder) printCommitCheckpoint(recordName string) {
	r.logf("")
	r.logf("[BLOCKED] 检查点：记录 %s 已经写到磁盘，但自动提交没有完成（status: Pending）。", recordName)
	r.logf("[BLOCKED] 这条待完成的记录按原样保留 —— 没有任何东西被回滚。")
	r.logf("[BLOCKED] 修好上面的 git 错误，然后重跑完全相同的命令：它会覆盖同一条记录并重试提交，不会多出一条。")
}

// =============================================================================
// 主流程
// =============================================================================

// AddSession 记录一次会话为独立的逐会话记录文件（req:sessions-memory#record-write-flow-retry）。
//
// 重试收敛：记录头带 `session` 标识，同 session 已存在的记录被覆盖（沿用原 id
// 与 created）而非新写一条。无身份时记录照常写，developer 字段为空（R8）。
func AddSession(repoRoot string, opts SessionRecordOptions) (SessionRecordResult, error) {
	r := &recorder{repoRoot: repoRoot, opts: opts}
	out := SessionRecordResult{}

	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return out, err
	}
	r.cfg = cfg

	// 身份不再是写入前置（req:sessions-memory#record-identity-metadata）：developer 只是记录内标签，可空。
	developer := Developer(repoRoot)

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

	summary := opts.Summary
	if summary == "" {
		summary = "Session summary was not supplied."
	}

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

	session := sessionRecordIdentity(opts.ContextKey)
	taskRef := ""
	if activeRef.TaskRef != "" {
		taskRef = filepath.Base(filepath.FromSlash(activeRef.TaskRef))
	}

	// 重试收敛：同 session 记录覆盖，否则新 ID。
	existingPath, existingRec, exists := findSessionRecordBySession(repoRoot, session)
	now := time.Now()
	id, created := existingRec.ID, existingRec.Created
	if !exists {
		dir := SessionRecordsDir(repoRoot)
		id = generateSessionRecordID(now, func(candidate string) bool {
			_, statErr := os.Stat(filepath.Join(dir, candidate+".md"))
			return statErr == nil
		})
		created = now.Format(time.RFC3339)
	}

	// platform 优先用调用方解析出的值，只在解析不出时才回落。曾经的写法是
	// 无条件 DetectPlatform()，于是 CLI 边界刚算出的 `opencode` 在这里被重算
	// 成空串——DetectPlatform() 只认环境变量与可执行文件路径，而 OpenCode 的
	// bash 里两者皆无。重算等于丢弃信息，且丢得毫无报错。
	//
	// 回落用 session（**已解析的身份**）而不是 opts.ContextKey：后者可能为空而
	// session 由 TRELLIS_CONTEXT_ID 补上（Pi 走注入变量而非 --context-key），
	// 只看 opts.ContextKey 会让这条路仍然落空。
	platform := opts.Platform
	if platform == "" {
		platform = platformFromContextKey(session)
	}
	if platform == "" {
		platform = DetectPlatform()
	}

	rec := SessionRecord{
		Schema:         sessionRecordSchema,
		ID:             id,
		Session:        session,
		Created:        created,
		Developer:      developer,
		Platform:       platform,
		Branch:         branch,
		Task:           taskRef,
		Status:         sessionRecordStatusCompleted,
		Title:          opts.Title,
		IdempotencyKey: opts.IdempotencyKey,
		Commits:        evidence,
		Summary:        summary,
		Changes:        opts.Changes,
		Content:        opts.Content,
		Tests:          opts.Tests,
		NextSteps:      opts.NextSteps,
	}

	recordPath := filepath.Join(SessionRecordsDir(repoRoot), id+".md")
	r.recordRel = DirWorkflow + "/" + DirSessions + "/" + id + ".md"

	r.logf("========================================")
	r.logf("ADD SESSION")
	r.logf("========================================")
	r.logf("")
	r.logf("记录: %s", id+".md")
	r.logf("标题: %s", opts.Title)
	r.logf("提交: %s", formatCommitDisplay(evidence))
	if exists {
		r.logf("[RESUME] 会话标识 %q 已有记录 %s；覆盖同一条并重试提交。",
			session, filepath.Base(existingPath))
	}
	r.logf("")

	if err := WriteTextHostNewline(recordPath, renderSessionRecord(rec), 0o644); err != nil {
		return out, fmt.Errorf("写入会话记录 %s 失败；没有记录任何内容: %w", id+".md", err)
	}
	r.logf("[OK] 已写入 %s", id+".md")

	out = SessionRecordResult{
		Session: sessionRecordNum(repoRoot, id),
		Record:  id + ".md",
		State:   SessionStateRecorded,
		Resumed: exists,
		Branch:  branch,
		Package: pkg,
		Commits: evidence,
	}

	if opts.NoCommit {
		out.Log = r.buf.String()
		return out, nil
	}

	r.logf("")
	outcome := r.autoCommitWorkspace()
	out.Commit = outcome

	if outcome == CommitOutcomeBlocked || outcome == CommitOutcomeFailed {
		// 记录已落盘但未提交：改写 status 为 Pending，让磁盘如实反映「在途」。
		// 重跑同 session 会覆盖并重试提交（req:sessions-memory#record-write-flow-retry）。
		rec.Status = sessionRecordStatusPending
		if werr := WriteTextHostNewline(recordPath, renderSessionRecord(rec), 0o644); werr != nil {
			r.logf("[WARN] 改写 status 为 Pending 失败: %v", werr)
		}
		out.State = SessionStatePending
		r.printCommitCheckpoint(id + ".md")
		out.Log = r.buf.String()
		return out, fmt.Errorf("会话记录 %s 已写入，但自动提交未完成", id+".md")
	}
	if outcome == CommitOutcomeDone {
		committed := contentAtHead(repoRoot, recordPath)
		if committed == "" || !strings.Contains(committed, "id: "+id) {
			r.logf("[WARN] 自动提交报告成功，但 HEAD 上的 %s 里没有这条记录。", id+".md")
			r.printCommitCheckpoint(id + ".md")
			out.Log = r.buf.String()
			return out, fmt.Errorf("自动提交后的校验未通过")
		}
		out.State = SessionStateCommitted
	}

	out.Log = r.buf.String()
	return out, nil
}
