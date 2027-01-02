package session

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/spec"
	"specrune/internal/task"
)

// Budget 跟踪已经写入子代理上下文的累计字节数。
//
// MaxTotal <= 0 表示无上限——让「关掉预算」是一个可表达的配置，而不是一个魔法大数。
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

func (b *Budget) Add(size int) { b.Used += size }

// TruncateUTF8 把 data 截到至多 cap 字节，且不切断 UTF-8 多字节序列。
//
// cap <= 0 表示不限制。切断序列会让解码产生替换字符，注入到 prompt 里就是一段损坏的规范。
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
		// cap 窗口全是散续字节（非法 UTF-8 尾部）：一个完整序列都没有。
		return nil
	}
	lead := truncated[i-1]
	if lead&0x80 == 0 {
		// ASCII 末字节：序列长 1，恰好放下，回退循环未启动即整体保留。
		return truncated[:i]
	}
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
	// 首字节的完整序列结束位置。回退到首字节为止（truncated[:i]）会丢掉其后已存在的
	// 续字节，产出非法 UTF-8。
	end := (i - 1) + seqLen
	if end > len(truncated) {
		// 完整序列没放下：连首字节一起丢掉。
		return truncated[:i-1]
	}
	// 完整序列恰好放下：保留包括续字节在内的整个序列。
	return truncated[:end]
}

// IsBinaryContent 判断原始字节是否不该被解码进模型上下文。
func IsBinaryContent(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	if slices.Contains(data, 0) {
		return true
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
	return fmt.Sprintf("\n[SpecRune: truncated at %d bytes — read %s for the full content]", cap, path)
}

func binaryNotice(path string, size int, reason string) string {
	return fmt.Sprintf("[SpecRune: not inlined (binary file) — %s (%d bytes): %s]", path, size, reason)
}

func indexNotice(path string, size int, reason string) string {
	return fmt.Sprintf("[SpecRune: not inlined (total context limit reached) — %s (%d bytes): %s]", path, size, reason)
}

// Candidate 是一条候选注入来源。
type Candidate struct {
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
}

// materialized 是一条已经物化完成的注入条目。
type materialized struct {
	Candidate
	Block     string
	Bytes     int
	Original  int
	Truncated bool
	Count     int // 目录型条目实际展开的文件数
	// Inlined 表示正文是否真的写进了 Block。二进制文件与「总预算耗尽、仅保留索引行」两种
	// 情形为 false——它们仍出现在 Block 里（作为说明/索引行），必须在快照里如实计为
	// Dropped（req:injection-chain#injection-snapshot）。
	Inlined bool
	// DropReason 是未内联的原因，仅在 Inlined=false 时有效。
	DropReason string
	// Warning 承载「本该写进块、但预算放不下而只能降级到 res.Warnings」的事实（二进制
	// 索引行 / 候选索引行 / 目录超限裁决三类 notice）。Block 为空表示该块未进入 parts；
	// Warning 非空时由父循环并入 res.Warnings——notice 的可见性必须保留（fail-visible），
	// 但绝不顶穿 max_total_bytes（req:core/injection-chain-impl#byte-budget-table 的硬顶契约）。
	Warning string
	// BudgetDrop 表示这条候选是被**总预算**挡下的，而不是路径写错、文件读不到或二进制内容。
	// 两种故障的处方相反：前者该加 --budget 或精简清单，后者该修清单。逐条比 Reason 文案
	// 可靠——文案会随改写漂移，而这条事实在裁决发生处是已知的。
	BudgetDrop bool
	// Appendix 是末段附录被切出的事实（req:injection-chain#injection-snapshot 的账本透传）：
	// 附录未注入是**有意**的，与 Dropped 的「没读到」不是一回事，必须能在快照里区分。
	Appendix *spec.SnapshotAppendix
}

// CompileParams 是上下文编译的输入。
type CompileParams struct {
	RepoRoot string
	// TaskRef 为空时尝试用当前会话的活跃任务
	TaskRef string
	// Agent 取 "implement" | "check" | "research" | ""（默认 implement）
	Agent string
	// PriorityPkgs 是主题优先的规范包名（req:injection-chain#research-package-priority，仅 research 生效）：
	// 加权轮转中这些包吞吐×2。与实际 spec 目录取交集，拼错的进
	// Warnings——以为优先了实际没有，必须出声。
	PriorityPkgs []string
	ContextKey   string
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

	// BudgetDrops 是因总预算未交付的条目数（含 research 导航的预算遗漏）。
	// 与 len(Dropped) 不同：后者还含路径写错、读取失败、二进制等非预算原因。
	// `context compile --budget` 用它决定是否向 stderr 告警，因此不能靠 Reason 文案反推。
	BudgetDrops int

	Entries []SnapshotEntry
	Dropped []DroppedEntry

	// Stable 表示本次注入块与上一次（同任务同角色）逐字节相同——直接对应「前缀缓存是否
	// 还活着」，systemPrompt 从 byte 0 起失效。
	Stable             bool
	PreviousSnapshotID string
	Hash               string

	CompileMillis int64
	Warnings      []string

	// Snapshot 是本次编译落盘的完整快照（含正文）。
	Snapshot *SnapshotRecord
}

// InjectionSentinel 是注入块的识别标记。
const InjectionSentinel = "<!-- specrune-hook-injected -->"

// HasInjectionSentinel 报告 text 是否含注入哨兵。
//
// 所有「这块是不是注入内容」的判定都走这里，不要直接比较 InjectionSentinel。
func HasInjectionSentinel(text string) bool {
	return strings.Contains(text, InjectionSentinel)
}

// TrimInjectionSentinelPrefix 去掉 text 开头的注入哨兵。
func TrimInjectionSentinelPrefix(text string) (string, bool) {
	return strings.CutPrefix(text, InjectionSentinel)
}

// maxDirectoryFiles 是目录型条目最多展开的文件数（对齐上游）。
const maxDirectoryFiles = 20

// blockSep 是注入块之间分隔符 `"\n\n"` 的字节数。
//
// res.Bytes 是 len(strings.Join(parts, "\n\n")) 的直接度量，分隔符真实占字节。每个 part
// 记 len(block)+blockSep 是保守的（首块多记 2 字节），换来 res.Bytes <= max_total_bytes
// 严格成立：只给块本身记账会漏掉 2×(N-1) 字节，在「候选多、预算小」时足以顶穿上限。
const blockSep = 2

// CompileContext 编译一个角色所需的注入上下文。
//
// 每条候选都带一个明确的取舍结论（Entries / Dropped），而不只是「注入了什么」：
// 规范没进 prompt 时，故障原因可以直接从产物读出。
func CompileContext(p CompileParams) (*CompileResult, error) {
	start := time.Now()
	repoRoot := p.RepoRoot
	if repoRoot == "" {
		repoRoot = disk.FindRepoRoot("")
	}
	cfg, err := config.LoadConfig(repoRoot)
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

	// 规范目录不存在时要明说「尚未初始化」，而不是返回空块——空块会让子代理以为这个项目
	// 没有规范。
	if info, statErr := os.Stat(disk.WorkflowDir(repoRoot)); statErr != nil || !info.IsDir() {
		return nil, fmt.Errorf("这不是一个 SpecRune 项目：%s 不存在。\n  先运行 specrune init 初始化。", disk.WorkflowDir(repoRoot))
	}

	maxFile, maxArtifact, maxTotal := cfg.ContextInjectionLimits()
	if p.Budget > 0 {
		maxTotal = p.Budget
	}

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
		TaskRef:  disk.NormalizeTaskRef(taskRef),
		Budget:   maxTotal,
		Sentinel: InjectionSentinel,
	}

	// 路径沙箱：所有读取都必须经由 ResolveTaskRef，
	// 拒绝逃出仓库的引用——`..` 段曾在会话指针里存活过。
	var taskDir string
	if res.TaskRef != "" {
		abs, rerr := disk.ResolveTaskRef(res.TaskRef, repoRoot)
		if rerr != nil {
			return nil, rerr
		}
		if info, statErr := os.Stat(abs); statErr == nil && info.IsDir() {
			taskDir = abs
			if t, lerr := task.LoadTask(abs); lerr == nil && t != nil {
				res.TaskName = t.Name()
			}
		} else {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("活跃任务指针指向的目录不存在或已失效：%s", res.TaskRef))
			res.TaskRef = ""
		}
	}

	var cands []Candidate
	var researchParts []string
	// 单独留一份：manifestWarnings 要进 prompt 正文；res.Warnings 走 stdout / 快照，
	// 子代理不转述就到不了 prompt 正文。
	var manifestWarnings []string
	// onlineBodyNotice 同理：在线模式缺正文缓存时进 prompt 正文（req:external-tracker#tracker-modes）。
	var onlineBodyNotice string
	if agent == "research" {
		// 两本账闭环（req:injection-chain#research-package-priority）：优先包为 nil（未显式声明）时
		// 采用本任务最近一张派发底单的有效集。显式 --package 优先，底单不覆盖人的决定；
		// 采用来源必须进 Warnings——静默加权等于让对账失真。
		if p.PriorityPkgs == nil {
			if pkgs, recRel := latestDispatchPriority(repoRoot, taskDir); len(pkgs) > 0 {
				p.PriorityPkgs = pkgs
				res.Warnings = append(res.Warnings, fmt.Sprintf(
					"已采用派发底单 %s 的优先包（--package 未显式声明）: %s", recRel, strings.Join(pkgs, ", ")))
			}
		}
		priority := make(map[string]bool, len(p.PriorityPkgs))
		if len(p.PriorityPkgs) > 0 {
			// 拼错的包名告警不静默（req:injection-chain#research-package-priority）：以为优先了实际没有比不传更糟。
			known := specPackageNames(repoRoot)
			for _, name := range p.PriorityPkgs {
				if !known[name] {
					res.Warnings = append(res.Warnings,
						fmt.Sprintf("优先包 %q 不在规范目录里（可用：见 specrune packages），已忽略", name))
					continue
				}
				priority[name] = true
			}
		}
		block, entries, dropped, warnings, omitted, nerr := compileResearchNavigation(repoRoot, priority, maxTotal)
		if nerr != nil {
			return nil, nerr
		}
		researchParts = []string{block}
		res.Entries, res.Dropped = entries, dropped
		res.Warnings = append(res.Warnings, warnings...)
		res.BudgetDrops += omitted
	} else if taskDir != "" {
		manifestEntries, warns, rowWarns := readManifest(repoRoot, taskDir, agent)
		// 告警必须收下：丢弃它们，子代理只会以为自己拿到了完整的规范上下文。
		// 行级告警只进 res.Warnings、不进 manifestWarnings：清单读到了，只是某几行坏了，
		// 不该被说成「规范清单未能读取」。
		res.Warnings = append(append(res.Warnings, warns...), rowWarns...)
		manifestWarnings = warns
		cands = append(cands, manifestEntries...)
		cands = append(cands, ArtifactCandidates(repoRoot, taskDir)...)
		// 在线模式的正文在远端，本地只剩一份可删的缓存。缓存没了又不吭声，子代理会
		// 把「没有 prd」当成「任务没有需求」——所以把缺失说进 prompt 本身
		// （stderr 的告警子代理看不见），并给出恢复命令。
		//
		// 只对已关联 issue 的任务说：未关联的老任务正文仍在本机 md 里、也照旧注入，
		// 这时候说「没有注入」是谎话。
		if config.IsOnlineTracker(repoRoot) {
			rel := task.TaskDocCacheRel(repoRoot, filepath.Base(taskDir))
			if !disk.FileExists(filepath.Join(repoRoot, filepath.FromSlash(rel))) {
				if t, err := task.LoadTask(taskDir); err == nil && task.TaskHasTrackerIssue(t) {
					onlineBodyNotice = fmt.Sprintf("[SpecRune] 在线模式的任务正文缓存缺失（%s）。本次没有注入 prd/design/implement；"+
						"跑 `specrune task doc %s --refresh` 建缓存后重试，或直接用 `specrune task doc %s <文档>` 读正文。",
						rel, filepath.Base(taskDir), filepath.Base(taskDir))
				}
			}
		}
	} else {
		res.Warnings = append(res.Warnings,
			"没有可用的任务目录，本次只注入任务无关的规范上下文。")
	}
	cands = dedupeCandidates(cands)

	// req:sessions-memory#worktree-path-behavior：消费前强制版本核对。HEAD 懒查一次——多数编译没有 research
	// 条目，不该为它们白跑一次 git；空串（非 git）让过期标注整体跳过。
	var headRev string
	headKnown := false
	headOf := func() string {
		if !headKnown {
			headRev = HeadRevision(repoRoot)
			headKnown = true
		}
		return headRev
	}

	budget := &Budget{MaxTotal: maxTotal}
	parts := researchParts

	for _, c := range cands {
		items := materializeCandidate(repoRoot, c, budget, maxFile, maxArtifact)
		if len(items) == 0 {
			// 记录淘汰原因，而不是静默丢弃。不能用清单里声明的 reason——那是「为什么选中
			// 它」，不是「为什么没注入」；沿用它会把一次路径打错显示成「精心挑选」。
			// Dropped 只落快照；解析 stdout 的一方（子代理；inline 模式下是主会话）看到的
			// warnings 是 omitempty，不在这里同记一条，它拿到的就是一份「看起来完整」的结果。
			reason := materializeFailureReason(repoRoot, c)
			res.Dropped = append(res.Dropped, DroppedEntry{
				File:   c.Rel,
				Reason: reason,
				Source: c.Source,
				Bytes:  0,
			})
			res.Warnings = append(res.Warnings, fmt.Sprintf("清单条目未注入 %s：%s", c.Rel, reason))
			continue
		}
		for _, m := range items {
			if m.BudgetDrop {
				res.BudgetDrops++
			}
			if !m.Inlined {
				// 二进制或预算耗尽：块进了 prompt（作索引/说明行），但不含正文。
				res.Dropped = append(res.Dropped, DroppedEntry{
					File:   m.Rel,
					Reason: m.DropReason,
					Source: m.Source,
					Bytes:  m.Original,
				})
			} else {
				// req:sessions-memory#worktree-path-behavior：卡锚定的 rev 落后 HEAD 时，警告写进注入块首段——
				// 「过期」不可能不被看见。重核动作仍归 agent。
				if notice := researchStaleNotice(repoRoot, m, headOf); notice != "" {
					// notice 是物化判定之后加的账，无条件插入会顶穿 max_total_bytes；
					// 放不下时降级为 res.Warnings（fail-visible 但不破顶）。
					if budget.HasRoom(len(notice) + 1) {
						m.Block = insertAfterHeader(m.Block, notice)
						m.Bytes += len(notice) + 1
						budget.Add(len(notice) + 1)
						res.Warnings = append(res.Warnings, fmt.Sprintf(
							"research 报告已过期，注入块内已标注（req:sessions-memory#worktree-path-behavior）: %s", m.Rel))
					} else {
						res.Warnings = append(res.Warnings, fmt.Sprintf(
							"research 报告已过期，但注入预算已耗尽，块内未能标注（req:sessions-memory#worktree-path-behavior）: %s", m.Rel))
					}
				}
				res.Entries = append(res.Entries, SnapshotEntry{
					File:      m.Rel,
					Reason:    m.Reason,
					Source:    m.Source,
					Bytes:     m.Bytes,
					Truncated: m.Truncated,
					Appendix:  m.Appendix,
				})
			}
			// 物化函数把 Block 留空并给出一条 Warning 时：块不进 parts，事实进 Warnings。
			if m.Warning != "" {
				res.Warnings = append(res.Warnings, m.Warning)
			}
			if m.Block != "" {
				parts = append(parts, m.Block)
			}
		}
	}

	// 清单读不到必须说进 prompt 本身（stderr 的告警子代理看不见）。这一条不能交给下面
	// 的「没有条目」分支：清单缺失时任务产物通常照常注入、Entries 非空，子代理看到的
	// 会是一份「看起来完整」的上下文。
	if len(manifestWarnings) > 0 {
		parts = append([]string{fmt.Sprintf(
			"[SpecRune] 规范清单**未能读取**，本次只注入了任务产物上下文，没有注入任何"+
				"清单里挑选的规范/研究条目。原因：%s", strings.Join(manifestWarnings, "；"))}, parts...)
	}
	if onlineBodyNotice != "" {
		parts = append([]string{onlineBodyNotice}, parts...)
		res.Warnings = append(res.Warnings, onlineBodyNotice)
	}

	// 清单为空时同样说进 prompt 本身：stderr 的告警子代理看不见，否则它会把一份空上下文
	// 当成完整的规范上下文。
	if agent != "research" && countManifestEntries(res.Entries) == 0 {
		if len(res.Entries) == 0 {
			parts = append([]string{fmt.Sprintf(
				"[SpecRune] %s 没有未整理的条目，因此没有注入任何规范/研究上下文。开展工作前，"+
					"请自行阅读 .specrune/spec/ 下与你将要改动的代码相关的规范，并把下面的任务产物当作"+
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

	prev, _ := LoadLatestSnapshotMeta(repoRoot, res.TaskRef, agent)
	if prev != nil {
		res.PreviousSnapshotID = prev.ID
		res.Stable = prev.Hash == res.Hash
	}

	rec := &SnapshotRecord{
		Meta: SnapshotMeta{
			ID:           NewSnapshotID(),
			Kind:         SnapshotKindSubagent,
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
		// 告警随记录一起落盘：「这次编译出过什么问题」必须事后仍可回答。
		Warnings: res.Warnings,
		// 三个预算上限随记录落盘，让「为什么被截断」事后可复算。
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
//
// 返回值：候选、整份清单层面的告警（不存在 / 读不了，会变成 prompt 的「规范清单未能读取」头）、
// 以及逐行的告警（坏行没有生效）。两类分开：清单读得好好的，只是某几行坏了，
// 不该被说成整份清单没读到。行判据由 parseManifestRow 统一给出（req:core/injection-chain-impl#Candidate-selection）。
func readManifest(repoRoot, taskDir, agent string) (cands []Candidate, headerWarns []string, rowWarns []string) {
	path := filepath.Join(taskDir, agent+".jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, []string{fmt.Sprintf("%s.jsonl 不存在——子代理只会收到任务产物上下文", agent)}, nil
		}
		return nil, []string{fmt.Sprintf("%s.jsonl 读取失败：%v", agent, err)}, nil
	}

	var out []Candidate
	lineNo := 0
	for line := range strings.SplitSeq(strings.TrimPrefix(string(raw), "\ufeff"), "\n") {
		lineNo++
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		row := task.ParseManifestRow(lineNo, line)
		switch {
		case row.Skipped != "":
			rowWarns = append(rowWarns, manifestRowWarning(agent, row.Line, row.Skipped))
		case row.Example:
		default:
			rel := normalizeCandidatePath(repoRoot, row.File)
			out = append(out, Candidate{
				Rel:         rel,
				Source:      "manifest",
				Reason:      disk.FirstNonEmpty(row.Reason, "-"),
				Kind:        row.Kind,
				HeaderLabel: rel,
			})
		}
	}
	return out, nil, rowWarns
}

// manifestRowWarning 是清单里某一坏行的告警文本，进 res.Warnings / 快照。
func manifestRowWarning(agent string, lineNo int, reason string) string {
	return fmt.Sprintf("清单 %s.jsonl 第 %d 行未生效：%s", agent, lineNo, reason)
}

// dedupeCandidates 按规范化路径去重，保留首次出现的那条：清单的书写顺序就是人的编排意图，
// artifact 候选是兜底追加的，被 manifest 条目覆盖才对。
//
// 同一份文件可能同时来自清单与 ArtifactCandidates，内联两遍就是双倍计费。
// 按规范化后的 Rel 去重而不是 real path：去重发生在读文件之前，而 normalizeCandidatePath
// 已把同一文件的等价写法收敛成同一个 Rel。
//
// IsArtifact 要取并集而不是随首条丢失：它决定单文件上限走 max_artifact_bytes 还是
// max_file_bytes，是「这个文件是什么角色」的事实，与它从哪条路径被发现无关。丢掉它会让
// 「清单里也写了 prd.md」这种最常见的重叠把产物预算悄悄砍半。
func dedupeCandidates(cands []Candidate) []Candidate {
	if len(cands) < 2 {
		return cands
	}
	seen := make(map[string]int, len(cands))
	out := cands[:0]
	for _, c := range cands {
		if i, dup := seen[c.Rel]; dup {
			out[i].IsArtifact = out[i].IsArtifact || c.IsArtifact
			continue
		}
		seen[c.Rel] = len(out)
		out = append(out, c)
	}
	return out
}

// materializeFailureReason 说清「这条候选为什么没能物化成任何注入块」。
//
// 清单声明的 reason 回答的是「为什么选中它」，不是「为什么没注入」——混用会把路径打错
// 显示成「精心挑选」，而 Dropped 记录的用途就是回答后者。
//
// 这里重跑一次读取只为拿到真实错误：materializeFile 读不到时只返回 nil，不携带原因。
// 代价只落在失败路径上。
func materializeFailureReason(repoRoot string, c Candidate) string {
	full := filepath.Join(repoRoot, filepath.FromSlash(c.Rel))
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return c.Reason + "（路径不存在——清单里写的路径可能错了）"
		}
		return c.Reason + fmt.Sprintf("（无法访问：%v）", err)
	}
	// 目录型候选必须单独判：它的失败点（ReadDir 失败、目录下没有 markdown、路径其实是文件）
	// 与文件型的读取失败不同，混用一条路径会说反话。
	if c.Kind == "directory" {
		if !info.IsDir() {
			return c.Reason + "（该路径不是目录，无法展开其中的规范文件）"
		}
		names, rerr := directoryMarkdown(full)
		if rerr != nil {
			return c.Reason + fmt.Sprintf("（目录读取失败：%v）", rerr)
		}
		if len(names) == 0 {
			return c.Reason + "（目录下没有 markdown 文件）"
		}
		return c.Reason + fmt.Sprintf("（目录下 %d 个 markdown 全部未能物化）", len(names))
	}
	if info.IsDir() {
		return c.Reason + "（该路径是目录，清单却按单文件声明）"
	}
	if _, rerr := readContained(repoRoot, full); rerr != nil {
		return c.Reason + fmt.Sprintf("（读取失败：%v）", rerr)
	}
	return c.Reason + "（未能物化为注入块）"
}

// directoryMarkdown 列出目录下的 markdown 文件名（已排序）。
//
// 与 materializeDirectory 共用同一份筛选规则：两处各写一遍的话，裁决理由会
// 悄悄和实际行为分叉——那正是「原因说真话」最容易被自己破坏的地方。
func directoryMarkdown(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var mds []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			mds = append(mds, e.Name())
		}
	}
	sort.Strings(mds)
	return mds, nil
}

// normalizeCandidatePath 把清单里的引用规范化成仓库相对 POSIX 路径。清单里出现过三种写法
// （仓库相对、带 `./`、相对 `.specrune/`），全部收敛到这里，避免下游每处都猜一次基准。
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
	if strings.HasPrefix(ref, disk.DirWorkflow+"/") {
		return ref
	}
	if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(ref))); err == nil {
		return ref
	}
	alt := disk.DirWorkflow + "/" + ref
	if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(alt))); err == nil {
		return alt
	}
	return ref
}

// ArtifactCandidates 返回任务产物候选（prd / design / implement）。
//
// 顺序与上游一致：prd 必在 design 之前、design 必在 implement 之前。
func ArtifactCandidates(repoRoot, taskDir string) []Candidate {
	relDir := disk.RepoRel(taskDir, repoRoot)
	specs := []struct {
		name   string
		label  string
		reason string
	}{
		{disk.FilePRD, relDir + "/" + disk.FilePRD + " (Requirements)", "需求文档"},
		{disk.FileDesign, relDir + "/" + disk.FileDesign + " (Technical Design)", "技术设计文档"},
		{disk.FileImplement, relDir + "/" + disk.FileImplement + " (Execution Plan)", "执行计划文档"},
	}
	var out []Candidate
	for _, s := range specs {
		if !disk.FileExists(filepath.Join(taskDir, s.name)) {
			continue
		}
		out = append(out, Candidate{
			Rel:         relDir + "/" + s.name,
			Source:      "artifact",
			Reason:      s.reason,
			Kind:        "file",
			IsArtifact:  true,
			HeaderLabel: s.label,
		})
	}
	// 在线模式：三份正文都在远端 issue body，本地只有一份缓存快照，整体注入一个块。
	// 注入绝不联网——缓存缺失就退回本地 md（退化），由 `task doc --refresh` 补。
	//
	// 模式必须参与判定：只按「三份 md 都不存在」回退会让本地模式（例如回滚
	// mode 后残留的 .runtime 缓存）被缓存污染；反过来在线任务若残留 prd.md，
	// 也不能让残留 md 压过权威缓存。
	if config.IsOnlineTracker(repoRoot) {
		if rel := task.TaskDocCacheRel(repoRoot, filepath.Base(taskDir)); disk.FileExists(filepath.Join(repoRoot, filepath.FromSlash(rel))) {
			return []Candidate{{
				Rel:         rel,
				Source:      "artifact",
				Reason:      "远端正文缓存（prd/design/implement 分节）",
				Kind:        "file",
				IsArtifact:  true,
				HeaderLabel: rel + " (Remote Body Cache)",
			}}
		}
		// 已关联 issue 的在线任务：正文只在远端，缓存缺失时残留 md 不得冒充权威
		// （req:external-tracker#tracker-body-sections）。空手退回，由 prompt 首行的
		// onlineBodyNotice 说明怎么补。未关联 issue 的老任务仍以本地 md 为正文。
		if t, err := task.LoadTask(taskDir); err == nil && task.TaskHasTrackerIssue(t) {
			return nil
		}
	}
	return out
}

// specPackageNames 返回 spec 树下的包目录名集合（req:injection-chain#research-package-priority 优先信号的校验源）。
func specPackageNames(repoRoot string) map[string]bool {
	out := map[string]bool{}
	entries, err := os.ReadDir(disk.SpecDir(repoRoot, ""))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() {
			out[e.Name()] = true
		}
	}
	return out
}

// pkgGroup 是一轮转组：一个规范包的文件级候选 + 它是否为主题优先包。
type pkgGroup struct {
	files    []Candidate
	priority bool
}

// interleaveGroups 把多组候选加权轮转交错（req:injection-chain#research-package-priority）：优先组每轮各取第
// round 个，普通组每 2 轮取第 round/2 个——声明包吞吐翻倍；无优先组时
// 普通组逐轮取第 round 个，与 req:sessions-memory#journal-to-session-conversion 的纯轮转逐位一致（回归测试双锁）。
// 组内相对序不变；round=0 时普通组同样取到自己的 index.md，保底不破。
// 循环上限预先算定而不是靠「空轮退出」：优先组先取尽时奇数轮天然为空
// （普通组只在偶数轮取），那不是全部取尽。
func interleaveGroups(groups []pkgGroup) []Candidate {
	hasPriority := false
	for _, g := range groups {
		if g.priority {
			hasPriority = true
			break
		}
	}
	maxRound := 0
	for _, g := range groups {
		limit := len(g.files)
		if hasPriority && !g.priority {
			limit *= 2
		}
		maxRound = max(maxRound, limit)
	}
	var out []Candidate
	for round := 0; round < maxRound; round++ {
		for _, g := range groups {
			if g.priority && round < len(g.files) {
				out = append(out, g.files[round])
			}
		}
		if hasPriority {
			if round%2 == 0 {
				idx := round / 2
				for _, g := range groups {
					if !g.priority && idx < len(g.files) {
						out = append(out, g.files[idx])
					}
				}
			}
		} else {
			for _, g := range groups {
				if round < len(g.files) {
					out = append(out, g.files[round])
				}
			}
		}
	}
	return out
}

func materializeCandidate(repoRoot string, c Candidate, budget *Budget, maxFile, maxArtifact int) []materialized {
	if c.Kind == "directory" {
		return materializeDirectory(repoRoot, c, budget, maxFile, maxArtifact)
	}
	m := materializeFile(repoRoot, c, budget, maxFile, maxArtifact)
	if m == nil {
		return nil
	}
	return []materialized{*m}
}

// materializeFile 把一个文件候选物化成注入块。
//
// 附录约定（design「切分规则」）：非 artifact 文件的末段 `## 附录`/`## Appendix`
// 先在截断之前切出，块内只留一行指针指向 `read <rel>:start-end`。
func materializeFile(repoRoot string, c Candidate, budget *Budget, maxFile, maxArtifact int) *materialized {
	full := filepath.Join(repoRoot, filepath.FromSlash(c.Rel))
	data, err := readContained(repoRoot, full)
	if err != nil {
		return nil
	}
	size := len(data)

	if IsBinaryContent(data) {
		notice := binaryNotice(c.Rel, size, c.Reason)
		block := "=== " + c.HeaderLabel + " ===\n" + notice
		if !budget.HasRoom(len(block) + blockSep) {
			// 预算放不下索引行：内容不进块，事实降级到 Warnings（fail-visible 但不破顶），
			// 候选裁决仍如实落 Dropped。
			return &materialized{
				Candidate:  c,
				Original:   size,
				Inlined:    false,
				DropReason: c.Reason + "（二进制文件，未内联；预算已耗尽，索引行亦未注入）",
				Warning:    fmt.Sprintf("二进制文件索引行因注入预算耗尽未写入块内: %s", c.Rel),
				BudgetDrop: true,
			}
		}
		budget.Add(len(block) + blockSep)
		return &materialized{
			Candidate:  c,
			Block:      block,
			Bytes:      len(notice),
			Original:   size,
			Inlined:    false,
			DropReason: c.Reason + "（二进制文件，未内联）",
		}
	}

	cap := maxFile
	if c.IsArtifact {
		cap = maxArtifact
	}
	// 附录先切、截断后施加：max_file_bytes 的两份实现（上游与 design）都只说「正文」
	// 预算，把附录算进 cap 会让一个纯附录文件把正文挤成截断提示。任务产物不切——
	// 作者与读者是同一批人，切了会找不到自己刚写的验收标准（design「适用范围」）。
	body, appendix, appendixWarning := data, (*spec.SnapshotAppendix)(nil), ""
	if !c.IsArtifact {
		body, appendix, appendixWarning = spec.SplitAppendix(data)
	}
	if appendixWarning != "" {
		appendixWarning = fmt.Sprintf("%s: %s", appendixWarning, c.Rel)
	}
	truncated := TruncateUTF8(body, cap)
	content := string(truncated)
	wasTruncated := len(truncated) < len(body)
	if wasTruncated {
		content += truncateNotice(c.Rel, cap)
	}
	// 指针紧跟在正文之后：截断提示必须贴着被截断处，附录指针排在它后面。
	if appendix != nil {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += spec.AppendixNotice(c.Rel, appendix)
	}
	withWarn := func(w string) string {
		switch {
		case w == "":
			return appendixWarning
		case appendixWarning == "":
			return w
		default:
			return w + "；" + appendixWarning
		}
	}

	block := "=== " + c.HeaderLabel + " ===\n" + content
	if appendix != nil && !budget.HasRoom(len(block)+blockSep) {
		// 指针行放不下：正文照旧注入，附录事实降级到 Warnings 并清空 appendix——账本不能
		// 在指针没进块时声称「已汇报」。
		content = string(truncated)
		if wasTruncated {
			content += truncateNotice(c.Rel, cap)
		}
		block = "=== " + c.HeaderLabel + " ===\n" + content
		appendixWarning = fmt.Sprintf("appendix pointer dropped: budget exhausted: %s", c.Rel)
		appendix = nil
	}
	if !budget.HasRoom(len(block) + blockSep) {
		notice := indexNotice(c.Rel, size, c.Reason)
		noticeBlock := "=== " + c.HeaderLabel + " ===\n" + notice
		if !budget.HasRoom(len(noticeBlock) + blockSep) {
			// 连索引行都放不下：内容不进块，事实降级到 Warnings；候选仍落
			// Dropped，原因点明预算耗尽（否则模型以为规范「没被选中」）。
			return &materialized{
				Candidate:  c,
				Original:   size,
				Truncated:  true,
				Inlined:    false,
				DropReason: c.Reason + "（总预算已耗尽，索引行亦未注入）",
				Warning:    withWarn(fmt.Sprintf("候选因注入预算耗尽被淘汰，索引行亦未能写入块内: %s", c.Rel)),
				BudgetDrop: true,
				Appendix:   appendix,
			}
		}
		budget.Add(len(noticeBlock) + blockSep)
		return &materialized{
			Candidate:  c,
			Block:      noticeBlock,
			Bytes:      len(notice),
			Original:   size,
			Truncated:  true,
			Inlined:    false,
			DropReason: c.Reason + "（总预算已耗尽，仅保留索引行）",
			BudgetDrop: true,
			Warning:    appendixWarning,
			Appendix:   appendix,
		}
	}
	budget.Add(len(block) + blockSep)
	return &materialized{
		Candidate: c,
		Block:     block,
		Bytes:     len(block),
		Original:  size,
		Truncated: wasTruncated,
		Inlined:   true,
		Warning:   appendixWarning,
		Appendix:  appendix,
	}
}

func materializeDirectory(repoRoot string, c Candidate, budget *Budget, maxFile, maxArtifact int) []materialized {
	full := filepath.Join(repoRoot, filepath.FromSlash(c.Rel))
	mds, err := directoryMarkdown(full)
	if err != nil {
		return nil
	}
	var out []materialized
	if len(mds) > maxDirectoryFiles {
		// 上限截断必须留下裁决记录：否则被砍掉的文件既不在 Entries 也不在 Dropped，读者
		// 无从区分「目录里就只有这么多」与「还有，但被上限砍了」。
		omitted := len(mds) - maxDirectoryFiles
		notice := fmt.Sprintf(
			"[SpecRune] 目录 %s 下共有 %d 个 markdown，上限 %d，只注入了排序后的前 %d 个；"+
				"其余 %d 个（%s 起）未被注入。",
			c.Rel, len(mds), maxDirectoryFiles, maxDirectoryFiles, omitted, mds[maxDirectoryFiles])
		block := "=== " + c.HeaderLabel + " ===\n" + notice
		verdict := fmt.Sprintf("目录 markdown 数量超过上限 %d，%d 个未注入", maxDirectoryFiles, omitted)
		if budget.HasRoom(len(block) + blockSep) {
			budget.Add(len(block) + blockSep)
			out = append(out, materialized{
				Candidate:  c,
				Block:      block,
				Bytes:      len(notice),
				Original:   len(mds),
				Truncated:  true,
				Inlined:    false,
				DropReason: verdict,
			})
		} else {
			// 截断裁决本身也放不下：内容不进块，事实降级到 Warnings；上限内的文件继续
			// 按截断后的列表逐个走预算。
			out = append(out, materialized{
				Candidate:  c,
				Original:   len(mds),
				Truncated:  true,
				Inlined:    false,
				DropReason: verdict,
				Warning:    fmt.Sprintf("目录 %s 的超限截断裁决因注入预算耗尽未写入块内", c.Rel),
				BudgetDrop: true,
			})
		}
		mds = mds[:maxDirectoryFiles]
	}
	for _, name := range mds {
		sub := c
		sub.Rel = c.Rel + "/" + name
		sub.Kind = "file"
		sub.HeaderLabel = sub.Rel
		if m := materializeFile(repoRoot, sub, budget, maxFile, maxArtifact); m != nil {
			out = append(out, *m)
		}
	}
	return out
}

// isResearchDoc 判定一条候选是否 research 报告（req:sessions-memory#worktree-path-behavior）：路径在
// .specrune/tasks/<task>/research/ 下。不问来源——只认路径。
func isResearchDoc(rel string) bool {
	return strings.HasPrefix(rel, disk.DirWorkflow+"/"+disk.DirTasks+"/") &&
		strings.Contains(rel, "/"+disk.DirResearch+"/")
}

// researchStaleNotice 按 req:sessions-memory#worktree-path-behavior 判定一份已物化的 research 报告是否过期，
// 过期则返回注入块内的警告文本；空串表示不标注——无卡（旧格式）、卡缺 revision、非 git
// （head 为空串）或锚定的 rev 与当前 HEAD 相符（等值或短缩写前缀）。全部 fail-soft：
// 环境问题与「没写卡」都不是过期。
func researchStaleNotice(repoRoot string, m materialized, head func() string) string {
	if !isResearchDoc(m.Rel) {
		return ""
	}
	data, err := readContained(repoRoot, filepath.Join(repoRoot, filepath.FromSlash(m.Rel)))
	if err != nil {
		return ""
	}
	card := ParseEvidenceCard(string(data))
	cardRev := strings.TrimSpace(card.Revision)
	if !card.Has || cardRev == "" {
		return ""
	}
	cur := head()
	// 短缩写也算新鲜：卡里常见 7~12 位短 rev，与 HEAD 等值或为其前缀都算锚定当前——
	// 全量比对会把短 rev 永久误标过期。
	if cur == "" || cardRev == cur || strings.HasPrefix(cur, cardRev) {
		return ""
	}
	return fmt.Sprintf("> [SpecRune] 证据卡过期（req:sessions-memory#worktree-path-behavior）：报告锚定 rev %s，当前 HEAD %s。"+
		"引用的 file:line 可能已漂移——先重核再依赖；重核不通过按未确立处理（req:cli-commands#init-options-documented 过期不猜）。",
		shortRev(cardRev), shortRev(cur))
}

// insertAfterHeader 把警告插进注入块标题行之后：警告要出现在报告正文第一段，agent 想跳过
// 都跳不掉（req:sessions-memory#worktree-path-behavior 的全部意义）。
func insertAfterHeader(block, notice string) string {
	header, rest, _ := strings.Cut(block, "\n")
	return header + "\n" + notice + "\n" + rest
}

// shortRev 缩写 rev 到 12 位：警告是给人/agent 扫读的，全 40 位会把两个 rev 的对比埋掉。
func shortRev(rev string) string {
	if len(rev) > 12 {
		return rev[:12]
	}
	return rev
}

// readContained 读取文件，并保证它没有通过符号链接逃出仓库。
//
// `.specrune` 本身可能是指向仓库外共享存储的软链，所以它自己的真实位置是第二个合法的
// 包含基准。
func readContained(repoRoot, full string) ([]byte, error) {
	resolved, err := resolveContained(repoRoot, full)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(resolved)
}

// resolveContained is shared by research directory traversal and file reads.
func resolveContained(repoRoot, full string) (string, error) {
	resolved, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		rootReal = repoRoot
	}
	workflowReal, err := filepath.EvalSymlinks(disk.WorkflowDir(repoRoot))
	if err != nil {
		workflowReal = disk.WorkflowDir(repoRoot)
	}
	if !disk.Within(resolved, rootReal) && !disk.Within(resolved, workflowReal) {
		return "", fmt.Errorf("拒绝读取仓库外的文件: %s", full)
	}
	return resolved, nil
}
