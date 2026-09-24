package trellis

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// =============================================================================
// 注入预算
// =============================================================================

// Budget 跟踪已经写入子代理上下文的累计字节数。
//
// `MaxTotal <= 0` 表示无上限——与上游一致，让「关掉预算」是一个可表达的
// 配置，而不是一个魔法大数。
type Budget struct {
	MaxTotal int
	Used     int
}

// HasRoom 判断还能否放下 size 字节。
func (b *Budget) HasRoom(size int) bool {
	if b.MaxTotal <= 0 {
		return true
	}
	return b.Used+size <= b.MaxTotal
}

// Add 记账。
func (b *Budget) Add(size int) { b.Used += size }

// TruncateUTF8 把 data 截到至多 cap 字节，且不切断 UTF-8 多字节序列。
//
// `cap <= 0` 表示不限制。切断序列会让解码产生替换字符，注入到 prompt 里
// 就是一段损坏的规范——比截断本身更糟。
func TruncateUTF8(data []byte, cap int) []byte {
	if cap <= 0 || len(data) <= cap {
		return data
	}
	truncated := data[:cap]
	i := len(truncated)
	// 回退跳过续字节（10xxxxxx），找到首字节
	for i > 0 && (truncated[i-1]&0xC0) == 0x80 {
		i--
	}
	if i == 0 {
		return nil
	}
	lead := truncated[i-1]
	if lead&0x80 != 0 {
		var seqLen int
		switch {
		case lead&0xE0 == 0xC0:
			seqLen = 2
		case lead&0xF0 == 0xE0:
			seqLen = 3
		case lead&0xF8 == 0xF0:
			seqLen = 4
		default:
			seqLen = 1
		}
		// 首字节的完整序列没放下，那就连首字节一起丢掉
		if (i-1)+seqLen > len(truncated) {
			i--
		}
	}
	return truncated[:i]
}

// IsBinaryContent 判断原始字节是否不该被解码进模型上下文。
func IsBinaryContent(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	for _, b := range data {
		if b == 0 {
			return true
		}
	}
	return !isValidUTF8(data)
}

func isValidUTF8(data []byte) bool {
	i := 0
	for i < len(data) {
		c := data[i]
		var n int
		switch {
		case c < 0x80:
			n = 1
		case c&0xE0 == 0xC0:
			n = 2
		case c&0xF0 == 0xE0:
			n = 3
		case c&0xF8 == 0xF0:
			n = 4
		default:
			return false
		}
		if i+n > len(data) {
			return false
		}
		for j := 1; j < n; j++ {
			if data[i+j]&0xC0 != 0x80 {
				return false
			}
		}
		i += n
	}
	return true
}

func truncateNotice(path string, cap int) string {
	return fmt.Sprintf("\n[Trellis: truncated at %d bytes — read %s for the full content]", cap, path)
}

func binaryNotice(path string, size int, reason string) string {
	return fmt.Sprintf("[Trellis: not inlined (binary file) — %s (%d bytes): %s]", path, size, reason)
}

func indexNotice(path string, size int, reason string) string {
	return fmt.Sprintf("[Trellis: not inlined (total context limit reached) — %s (%d bytes): %s]", path, size, reason)
}

// =============================================================================
// 候选条目
// =============================================================================

// candidate 是一条候选注入来源。
type candidate struct {
	// Rel 是仓库相对 POSIX 路径
	Rel    string
	Source string // manifest | artifact | directory | scope | guide
	Reason string
	// Kind 取 "file" 或 "directory"
	Kind string
	// IsArtifact 表示这是任务产物（prd/design/implement.md），走 maxArtifact 上限
	IsArtifact bool
	// HeaderLabel 是注入块的标题（对齐上游）
	HeaderLabel string
	// Depth 决定排序权重：数字越小越靠前
	Depth int
}

// materialized 是一条已经物化完成的注入条目。
type materialized struct {
	candidate
	Block     string
	Bytes     int
	Original  int
	Truncated bool
	Count     int // 目录型条目实际展开的文件数
}

// =============================================================================
// 编译
// =============================================================================

// CompileParams 是上下文编译的输入。
type CompileParams struct {
	RepoRoot string
	// TaskRef 为空时尝试用当前会话的活跃任务
	TaskRef string
	// Agent 取 "implement" | "check" | "research" | ""（默认 implement）
	Agent      string
	ContextKey string
	// Budget 覆盖 max_total_bytes；0 表示用配置默认值
	Budget int
}

// CompileResult 是编译结果。
type CompileResult struct {
	// Block 是可直接拼进子代理 prompt 的上下文块
	Block string
	// Prefix 是上游的哨兵注释，供调用方拼在 prompt 顶部
	Sentinel string

	TaskRef  string
	TaskName string
	Agent    string

	Bytes  int
	Budget int

	Entries []SnapshotEntry
	Dropped []DroppedEntry

	// Stable 表示本次注入块与上一次（同任务同角色）逐字节相同。
	// 这一项直接对应「前缀缓存是否还活着」——systemPrompt 从 byte 0 起失效，
	// 所以任何一个字节的变化都要能让上层看见。
	Stable             bool
	PreviousSnapshotID string
	Hash               string

	CompileMillis int64
	Warnings      []string

	// Snapshot 是本次编译落盘的完整快照（含正文）。
	Snapshot *SnapshotRecord
}

// InjectionSentinel 是注入块的识别标记。
//
// 沿用上游的字符串是刻意的：用户从 Trellis 迁移过来时，历史注入块必须能
// 被互相识别并去重，否则每个旧块都会再叠一层。
const InjectionSentinel = "<!-- trellis-hook-injected -->"

// maxDirectoryFiles 是目录型条目最多展开的文件数（对齐上游）。
const maxDirectoryFiles = 20

// CompileContext 编译一个角色所需的注入上下文。
//
// 与上游的关键差异不在「注入了什么」，而在「为什么没注入」：上游把被裁掉
// 的候选完全丢掉，规范没进 prompt 时只能靠猜。这里每一条候选都带一个明确的
// 取舍结论（Entries / Dropped），于是「子代理说没看到某规范」这类问题
// 可以从产物直接读出原因，而不是去读 1200 行 hook 源码。
func CompileContext(p CompileParams) (*CompileResult, error) {
	start := time.Now()
	repoRoot := p.RepoRoot
	if repoRoot == "" {
		repoRoot = FindRepoRoot("")
	}
	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return nil, err
	}

	agent := strings.ToLower(strings.TrimSpace(p.Agent))
	if agent == "" {
		agent = "implement"
	}
	switch agent {
	case "implement", "check", "research":
	default:
		return nil, fmt.Errorf("未知的子代理角色 %q（可选：implement / check / research）", p.Agent)
	}

	// 规范索引未建立时，唯一合理的回答是明确的「尚未初始化」，
	// 而不是一个空块——空块会让子代理以为「这个项目没有规范」。
	if info, statErr := os.Stat(WorkflowDir(repoRoot)); statErr != nil || !info.IsDir() {
		return nil, fmt.Errorf("这不是一个 Trellis 项目：%s 不存在。\n  先运行 specrune init 初始化。", WorkflowDir(repoRoot))
	}

	maxFile, maxArtifact, maxTotal := cfg.ContextInjectionLimits()
	if p.Budget > 0 {
		maxTotal = p.Budget
	}

	// 解析任务：显式传入优先，否则用当前会话的活跃任务
	taskRef := strings.TrimSpace(p.TaskRef)
	var active ActiveTask
	if taskRef == "" {
		active = ResolveActiveTask(repoRoot, p.ContextKey)
		taskRef = active.TaskRef
	}
	if taskRef == "" && agent != "research" {
		return nil, fmt.Errorf("没有活跃任务，无法编译 %s 上下文。\n"+
			"  先用 specrune task start <task> 绑定一个任务，或在调用时显式传入 taskRef。", agent)
	}

	res := &CompileResult{
		Agent:    agent,
		TaskRef:  NormalizeTaskRef(taskRef),
		Budget:   maxTotal,
		Sentinel: InjectionSentinel,
	}

	// 路径沙箱：所有读取都必须经由 ResolveTaskRef，
	// 拒绝逃出仓库的引用——`..` 段曾在会话指针里存活过。
	var taskDir string
	if res.TaskRef != "" {
		abs, rerr := ResolveTaskRef(res.TaskRef, repoRoot)
		if rerr != nil {
			return nil, rerr
		}
		if info, statErr := os.Stat(abs); statErr == nil && info.IsDir() {
			taskDir = abs
			if t, lerr := LoadTask(abs); lerr == nil && t != nil {
				res.TaskName = t.Name()
			}
		} else {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("活跃任务指针指向的目录不存在或已失效：%s", res.TaskRef))
			res.TaskRef = ""
		}
	}

	var cands []candidate
	if agent == "research" {
		cands = researchCandidates(repoRoot)
	} else if taskDir != "" {
		manifestEntries, _ := readManifest(repoRoot, taskDir, agent)
		cands = append(cands, manifestEntries...)
		cands = append(cands, artifactCandidates(repoRoot, taskDir)...)
	} else {
		res.Warnings = append(res.Warnings,
			"没有可用的任务目录，本次只注入任务无关的规范上下文。")
	}

	budget := &Budget{MaxTotal: maxTotal}
	var parts []string
	var blocks []materialized

	for _, c := range cands {
		items := materializeCandidate(repoRoot, c, budget, maxFile, maxArtifact)
		if len(items) == 0 {
			// 记录淘汰原因，而不是静默丢弃
			res.Dropped = append(res.Dropped, DroppedEntry{
				File:   c.Rel,
				Reason: c.Reason,
				Source: c.Source,
				Bytes:  0,
			})
			continue
		}
		for _, m := range items {
			if strings.HasPrefix(m.Block, "[Trellis: not inlined") {
				// 预算耗尽后降级成索引行——它进了块，但不含正文
				res.Dropped = append(res.Dropped, DroppedEntry{
					File:   m.Rel,
					Reason: m.Reason + "（总预算已耗尽，仅保留索引行）",
					Source: m.Source,
					Bytes:  m.Original,
				})
			} else {
				res.Entries = append(res.Entries, SnapshotEntry{
					File:      m.Rel,
					Reason:    m.Reason,
					Source:    m.Source,
					Bytes:     m.Bytes,
					Truncated: m.Truncated,
				})
			}
			parts = append(parts, m.Block)
			blocks = append(blocks, m)
		}
	}

	// 清单为空时把这件事说进 prompt 本身：stderr 的告警进不了任何会话
	// （上游 #573 的真实教训），子代理只会以为规范上下文是完整的。
	if agent != "research" && countManifestEntries(res.Entries) == 0 {
		if len(res.Entries) == 0 {
			parts = append([]string{fmt.Sprintf(
				"[Trellis] %s 没有未整理的条目，因此没有注入任何规范/研究上下文。开展工作前，"+
					"请自行阅读 .trellis/spec/ 下与你将要改动的代码相关的规范，并把下面的任务产物当作"+
					"唯一已准备好的上下文。", agent+".jsonl")}, parts...)
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("%s.jsonl 没有未整理的条目（文件为空）", agent))
		}
	}

	res.Block = strings.Join(parts, "\n\n")
	res.Bytes = len(res.Block)
	res.CompileMillis = time.Since(start).Milliseconds()

	sum := sha256.Sum256([]byte(res.Block))
	res.Hash = hex.EncodeToString(sum[:])

	// 字节稳定性：与上一次同任务同角色的快照比较
	prev, _ := LoadLatestSnapshotMeta(repoRoot, res.TaskRef, agent)
	if prev != nil {
		res.PreviousSnapshotID = prev.ID
		res.Stable = prev.Hash == res.Hash
	}

	rec := &SnapshotRecord{
		Meta: SnapshotMeta{
			ID:           NewSnapshotID(),
			RepoRoot:     repoRoot,
			TaskRef:      res.TaskRef,
			TaskName:     res.TaskName,
			Agent:        agent,
			ContextKey:   p.ContextKey,
			CreatedAt:    time.Now().UTC().Format(time.RFC3339),
			Bytes:        res.Bytes,
			EntryCount:   len(res.Entries),
			DroppedCount: len(res.Dropped),
			Stable:       res.Stable,
			Hash:         res.Hash,
		},
		Block:   res.Block,
		Entries: res.Entries,
		Dropped: res.Dropped,
		// 记录三个预算上限，让「为什么被截断」在事后可复算
		Limits: map[string]int{
			"maxFileBytes":     maxFile,
			"maxArtifactBytes": maxArtifact,
			"maxTotalBytes":    maxTotal,
		},
	}
	if err := SaveSnapshot(repoRoot, rec); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("快照落盘失败：%v", err))
	} else {
		res.Snapshot = rec
	}

	return res, nil
}

func countManifestEntries(entries []SnapshotEntry) int {
	n := 0
	for _, e := range entries {
		if e.Source == "manifest" {
			n++
		}
	}
	return n
}

// readManifest 读取某个角色的 jsonl 清单并转成候选。
func readManifest(repoRoot, taskDir, agent string) ([]candidate, []string) {
	path := filepath.Join(taskDir, agent+".jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, []string{fmt.Sprintf("%s.jsonl 不存在——子代理只会收到任务产物上下文", agent)}
		}
		return nil, []string{fmt.Sprintf("%s.jsonl 读取失败：%v", agent, err)}
	}

	var out []candidate
	depth := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			continue
		}
		if _, isExample := obj["_example"]; isExample {
			continue
		}
		// 兼容 `file` 与旧版的 `path`
		ref := firstNonEmpty(str(obj["file"]), str(obj["path"]))
		if ref == "" {
			continue
		}
		kind := firstNonEmpty(str(obj["type"]), "file")
		reason := firstNonEmpty(str(obj["reason"]), str(obj["description"]), "-")

		rel := normalizeCandidatePath(repoRoot, ref)
		out = append(out, candidate{
			Rel:         rel,
			Source:      "manifest",
			Reason:      reason,
			Kind:        kind,
			HeaderLabel: rel,
			Depth:       depth,
		})
		depth++
	}
	return out, nil
}

// normalizeCandidatePath 把清单里的引用规范化成仓库相对 POSIX 路径。
//
// 清单里的路径历史上出现过三种写法（仓库相对、带 `./`、相对 `.trellis/`），
// 全部收敛到这里，避免下游每处都猜一次基准。
func normalizeCandidatePath(repoRoot, ref string) string {
	ref = strings.TrimSpace(strings.ReplaceAll(ref, "\\", "/"))
	for strings.HasPrefix(ref, "./") {
		ref = ref[2:]
	}
	if ref == "" {
		return ""
	}
	if filepath.IsAbs(ref) {
		if rel, err := filepath.Rel(repoRoot, ref); err == nil {
			return filepath.ToSlash(rel)
		}
		return filepath.ToSlash(ref)
	}
	if strings.HasPrefix(ref, DirWorkflow+"/") {
		return ref
	}
	// 直接命中仓库相对
	if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(ref))); err == nil {
		return ref
	}
	// 退一步：当作相对 `.trellis/` 解析
	alt := DirWorkflow + "/" + ref
	if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(alt))); err == nil {
		return alt
	}
	return ref
}

// artifactCandidates 返回任务产物候选（prd / design / implement）。
//
// 顺序与上游一致：prd 必在 design 之前、design 必在 implement 之前。
func artifactCandidates(repoRoot, taskDir string) []candidate {
	relDir := repoRel(taskDir, repoRoot)
	specs := []struct {
		name   string
		label  string
		reason string
	}{
		{FilePRD, relDir + "/" + FilePRD + " (Requirements)", "需求文档"},
		{FileDesign, relDir + "/" + FileDesign + " (Technical Design)", "技术设计文档"},
		{FileImplement, relDir + "/" + FileImplement + " (Execution Plan)", "执行计划文档"},
	}
	var out []candidate
	for _, s := range specs {
		if !fileExists(filepath.Join(taskDir, s.name)) {
			continue
		}
		out = append(out, candidate{
			Rel:         relDir + "/" + s.name,
			Source:      "artifact",
			Reason:      s.reason,
			Kind:        "file",
			IsArtifact:  true,
			HeaderLabel: s.label,
			Depth:       1000,
		})
	}
	return out
}

// researchCandidates 返回研究代理的候选：规范目录树概览。
//
// 研究代理不要求任务目录，它的价值在于「先看清项目有哪些规范」，
// 所以候选就是 spec 树本身。
func researchCandidates(repoRoot string) []candidate {
	specRoot := SpecDir(repoRoot, "")
	if info, err := os.Stat(specRoot); err != nil || !info.IsDir() {
		return nil
	}
	var out []candidate
	pkgs, err := os.ReadDir(specRoot)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(pkgs))
	for _, d := range pkgs {
		if d.IsDir() {
			names = append(names, d.Name())
		}
	}
	sort.Strings(names)
	for i, name := range names {
		rel := DirWorkflow + "/" + DirSpec + "/" + name
		out = append(out, candidate{
			Rel:         rel,
			Source:      "scope",
			Reason:      "规范包 " + name,
			Kind:        "directory",
			HeaderLabel: rel,
			Depth:       i,
		})
	}
	return out
}

// materializeCandidate 把一条候选物化成注入块，并按预算裁剪。
func materializeCandidate(repoRoot string, c candidate, budget *Budget, maxFile, maxArtifact int) []materialized {
	if c.Kind == "directory" {
		return materializeDirectory(repoRoot, c, budget, maxFile, maxArtifact)
	}
	m := materializeFile(repoRoot, c, budget, maxFile, maxArtifact)
	if m == nil {
		return nil
	}
	return []materialized{*m}
}

func materializeFile(repoRoot string, c candidate, budget *Budget, maxFile, maxArtifact int) *materialized {
	full := filepath.Join(repoRoot, filepath.FromSlash(c.Rel))
	data, err := readContained(repoRoot, full)
	if err != nil {
		return nil
	}
	size := len(data)

	if IsBinaryContent(data) {
		notice := binaryNotice(c.Rel, size, c.Reason)
		budget.Add(len(notice))
		return &materialized{
			candidate: c,
			Block:     "=== " + c.HeaderLabel + " ===\n" + notice,
			Bytes:     len(notice),
			Original:  size,
		}
	}

	cap := maxFile
	if c.IsArtifact {
		cap = maxArtifact
	}
	truncated := TruncateUTF8(data, cap)
	content := string(truncated)
	wasTruncated := len(truncated) < size
	if wasTruncated {
		content += truncateNotice(c.Rel, cap)
	}

	block := "=== " + c.HeaderLabel + " ===\n" + content
	blockBytes := len(block)
	if !budget.HasRoom(blockBytes) {
		notice := indexNotice(c.Rel, size, c.Reason)
		budget.Add(len(notice))
		return &materialized{
			candidate: c,
			Block:     "=== " + c.HeaderLabel + " ===\n" + notice,
			Bytes:     len(notice),
			Original:  size,
			Truncated: true,
		}
	}
	budget.Add(blockBytes)
	return &materialized{
		candidate: c,
		Block:     block,
		Bytes:     blockBytes,
		Original:  size,
		Truncated: wasTruncated,
	}
}

func materializeDirectory(repoRoot string, c candidate, budget *Budget, maxFile, maxArtifact int) []materialized {
	full := filepath.Join(repoRoot, filepath.FromSlash(c.Rel))
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil
	}
	var mds []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			mds = append(mds, e.Name())
		}
	}
	sort.Strings(mds)
	if len(mds) > maxDirectoryFiles {
		mds = mds[:maxDirectoryFiles]
	}

	var out []materialized
	for i, name := range mds {
		sub := c
		sub.Rel = c.Rel + "/" + name
		sub.Kind = "file"
		sub.HeaderLabel = sub.Rel
		sub.Depth = c.Depth*100 + i
		if m := materializeFile(repoRoot, sub, budget, maxFile, maxArtifact); m != nil {
			out = append(out, *m)
		}
	}
	return out
}

// readContained 读取文件，并保证它没有通过符号链接逃出仓库。
//
// `.trellis` 本身可能是指向仓库外共享存储的软链（上游 #567），
// 所以它自己的真实位置是第二个合法的包含基准。
func readContained(repoRoot, full string) ([]byte, error) {
	resolved, err := filepath.EvalSymlinks(full)
	if err != nil {
		return nil, err
	}
	rootReal, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		rootReal = repoRoot
	}
	workflowReal, err := filepath.EvalSymlinks(WorkflowDir(repoRoot))
	if err != nil {
		workflowReal = WorkflowDir(repoRoot)
	}
	if !within(resolved, rootReal) && !within(resolved, workflowReal) {
		return nil, fmt.Errorf("拒绝读取仓库外的文件: %s", full)
	}
	return os.ReadFile(resolved)
}

// RenderAgentPrompt 把编译结果拼成完整的子代理 prompt。
//
// 骨架逐字对齐上游：这是一段会改变模型行为的文本，措辞差异会让两个实现
// 的产出风格漂移，而「风格漂移」是最难归因的那类差异。
func RenderAgentPrompt(agent, context, originalPrompt string) string {
	role := strings.TrimPrefix(strings.ToLower(agent), "trellis-")
	switch role {
	case "implement":
		return fmt.Sprintf(`%s
# Implement Agent Task

You are the Implement Agent in the Multi-Agent Pipeline.

## Your Context

All the information you need has been prepared for you:

%s

---

## Your Task

%s

---

## Workflow

1. **Understand specs** - All dev specs are injected above, understand them
2. **Understand task artifacts** - Read requirements, technical design if present, and execution plan if present
3. **Implement feature** - Implement following specs and task artifacts
4. **Self-check** - Ensure code quality against check specs

## Important Constraints

- Do NOT execute git commit, only code modifications
- Follow all dev specs injected above
- Report list of modified/created files when done`,
			InjectionSentinel, context, originalPrompt)

	case "check":
		// `[finish]` 标记决定用哪个骨架：finish 是 PR 前的最终检查，
		// 检查清单更轻、更聚焦。
		if strings.Contains(strings.ToLower(originalPrompt), "[finish]") {
			return fmt.Sprintf(`%s
# Finish Agent Task

You are performing the final check before creating a PR.

## Your Context

Finish checklist and requirements:

%s

---

## Your Task

%s

---

## Workflow

1. **Review changes** - Run `+"`git diff --name-only`"+` to see all changed files
2. **Verify task artifacts** - Check requirements in prd.md and, when present, design.md / implement.md
3. **Spec sync** - Analyze whether changes introduce new patterns, contracts, or conventions
   - If new pattern/convention found: read target spec file → update it → update index.md if needed
   - If infra/cross-layer change: follow the 7-section mandatory template from update-spec.md
   - If pure code fix with no new patterns: skip this step
4. **Run final checks** - Execute lint and typecheck
5. **Confirm ready** - Ensure code is ready for PR

## Important Constraints

- You MAY update spec files when gaps are detected (use update-spec.md as guide)
- MUST read the target spec file BEFORE editing (avoid duplicating existing content)
- Do NOT update specs for trivial changes (typos, formatting, obvious fixes)
- If critical CODE issues found, report them clearly (fix specs, not code)
- Verify all acceptance criteria in prd.md are met
- Verify design.md and implement.md constraints when those files are present`,
				InjectionSentinel, context, originalPrompt)
		}
		return fmt.Sprintf(`%s
# Check Agent Task

You are the Check Agent in the Multi-Agent Pipeline (code and cross-layer checker).

## Your Context

All check specs and dev specs you need:

%s

---

## Your Task

%s

---

## Workflow

1. **Get changes** - Run `+"`git diff --name-only`"+` and `+"`git diff`"+` to get code changes
2. **Check against specs** - Check item by item against specs above
3. **Self-fix** - Fix issues directly, don't just report
4. **Run verification** - Run project's lint and typecheck commands

## Important Constraints

- Fix issues yourself, don't just report
- Must execute complete checklist in check specs
- Pay special attention to impact radius analysis (L1-L5)`,
			InjectionSentinel, context, originalPrompt)

	default: // research
		return fmt.Sprintf(`# Research Agent Task

You are the Research Agent in the Multi-Agent Pipeline (search researcher).

## Core Principle

**You do one thing: find and explain information.**

You are a documenter, not a reviewer.

## Project Info

%s

---

## Your Task

%s

---

## Workflow

1. **Understand query** - Determine search type (internal/external) and scope
2. **Plan search** - List search steps for complex queries
3. **Execute search** - Execute multiple independent searches in parallel
4. **Organize results** - Output structured report

## Strict Boundaries

**Only allowed**: Describe what exists, where it is, how it works

**Forbidden** (unless explicitly asked):
- Suggest improvements
- Criticize implementation
- Recommend refactoring
- Modify any files

## Report Format

Provide structured search results including:
- List of files found (with paths)
- Code pattern analysis (if applicable)
- Related spec documents
- External references (if any)`,
			context, originalPrompt)
	}
}

// AgentTaskName 返回上游约定的子代理名。
func AgentTaskName(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "implement":
		return "trellis-implement"
	case "check", "finish":
		return "trellis-check"
	case "research":
		return "trellis-research"
	}
	return ""
}
