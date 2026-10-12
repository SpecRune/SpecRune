package trellis

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	// 首字节的完整序列结束位置。此前在「序列恰好放下」时只返回到首字节
	// 为止（`truncated[:i]`），丢掉其后**已存在的续字节**，产出非法 UTF-8
	// ——注入到 prompt 里的规范变成乱码（比截断本身更糟）。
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
}

// materialized 是一条已经物化完成的注入条目。
type materialized struct {
	candidate
	Block     string
	Bytes     int
	Original  int
	Truncated bool
	Count     int // 目录型条目实际展开的文件数
	// Inlined 表示正文是否真的写进了 Block。二进制文件与「总预算耗尽、仅保留
	// 索引行」两种情形为 false——它们仍出现在 Block 里（作为说明/索引行），但不含
	// 正文，必须在快照里如实计为 Dropped（req:injection-chain#injection-snapshot）。此前靠字符串前缀嗅探判定，
	// 而 Block 以 "=== … ===" 开头，判断永不命中，两类都错记成了 Entries。
	Inlined bool
	// DropReason 是未内联的原因，仅在 Inlined=false 时有效。
	DropReason string
	// Warning 承载「本该写进块、但预算放不下而只能降级到 res.Warnings」的
	// 事实（二进制索引行 / 候选索引行 / 目录超限裁决三类 notice）。
	// Block 为空时表示该块未进入 parts；Warning 非空时由父循环并入
	// res.Warnings——notice 的可见性必须保留（fail-visible），但绝不顶穿
	// max_total_bytes（req:backend/injection-chain#byte-budget-table 的硬顶契约）。
	Warning string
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

// blockSep 是注入块之间分隔符 `"\n\n"` 的字节数。
//
// `res.Bytes` 是 `len(strings.Join(parts, "\n\n"))` 的直接度量，分隔符真实占字节。
// 每个 part 记 `len(block)+blockSep` 是保守的（首块多记 2 字节），换来
// `res.Bytes <= max_total_bytes` 的严格成立——只给块本身记账会漏掉
// `2×(N-1)` 字节，在「候选多、预算小」的场景里足以逐条顶穿上限
// （审计实测：候选 38、`max_total_bytes=900` 时 `res.Bytes=6106`）。
const blockSep = 2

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
	// manifestWarnings 单独留一份：它要进 prompt 正文（见下方），而
	// res.Warnings 只走 stderr——子代理读不到 stderr。
	var manifestWarnings []string
	if agent == "research" {
		// 两本账闭环（req:injection-chain#research-package-priority）：未显式声明优先包（nil）时，采用本任务最近
		// 一张派发底单的有效集——dispatch 落账与 compile 消账共用同一份
		// 信号，派发命令只要带 --task（三平台扩展现状如此）就自动闭环。
		// 显式 --package 优先，底单不覆盖人的决定；采用来源必须出声
		// （Warnings），静默加权等于让对账失真。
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
		cands = researchCandidates(repoRoot, priority)
	} else if taskDir != "" {
		// 告警必须收下：readManifest 刻意构造了「清单不存在」与「读取失败」
		// 两种不同的失败（见其 428/430 行），丢弃返回值等于把它们一起丢进
		// 地板——子代理只会以为自己拿到了完整的规范上下文（上游 #573 的教训）。
		manifestEntries, warns := readManifest(repoRoot, taskDir, agent)
		res.Warnings = append(res.Warnings, warns...)
		manifestWarnings = warns
		cands = append(cands, manifestEntries...)
		cands = append(cands, artifactCandidates(repoRoot, taskDir)...)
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
			headRev = headRevision(repoRoot)
			headKnown = true
		}
		return headRev
	}

	budget := &Budget{MaxTotal: maxTotal}
	var parts []string

	for _, c := range cands {
		items := materializeCandidate(repoRoot, c, budget, maxFile, maxArtifact)
		if len(items) == 0 {
			// 记录淘汰原因，而不是静默丢弃。**不能用清单里声明的 reason**：
			// 那是「为什么选中它」，不是「为什么没注入」。路径打错时沿用声明
			// 理由会把一次故障显示成「精心挑选」，而 Dropped 的唯一用途就是
			// 回答「为什么某条规范没被注入」。
			res.Dropped = append(res.Dropped, DroppedEntry{
				File:   c.Rel,
				Reason: materializeFailureReason(repoRoot, c),
				Source: c.Source,
				Bytes:  0,
			})
			continue
		}
		for _, m := range items {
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
				// 「过期」不可能不被看见。重核动作仍归 agent，core 只做
				// 提示词覆盖不了的版本差计算。
				if notice := researchStaleNotice(repoRoot, m, headOf); notice != "" {
					// 预算护栏：notice 是在物化判定之后加的账，无条件插入
					// 会顶穿 max_total_bytes——放不下时降级为 res.Warnings，
					// fail-visible 但不破顶。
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
				})
			}
			// notice 放不下时物化函数把 Block 留空并给出一条 Warning：块不进
			// parts，事实进 Warnings——notice 的可见性保留，但绝不顶穿上限。
			if m.Warning != "" {
				res.Warnings = append(res.Warnings, m.Warning)
			}
			if m.Block != "" {
				parts = append(parts, m.Block)
			}
		}
	}

	// 清单读不到必须说进 prompt 本身：stderr 的告警进不了任何会话（上游 #573
	// 的真实教训）。而这一条不能由下面的「没有条目」分支代劳——清单缺失时
	// 任务产物（prd/design/implement）通常照常注入，Entries 非空，分支不触发，
	// 子代理看到的是一份「看起来完整」的上下文，完全看不出规范清单根本没读到。
	if len(manifestWarnings) > 0 {
		parts = append([]string{fmt.Sprintf(
			"[Trellis] 规范清单**未能读取**，本次只注入了任务产物上下文，没有注入任何"+
				"清单里挑选的规范/研究条目。原因：%s", strings.Join(manifestWarnings, "；"))}, parts...)
	}

	// 清单为空时把这件事说进 prompt 本身：stderr 的告警进不了任何会话
	// （上游 #573 的真实教训），子代理只会以为规范上下文是完整的。
	if agent != "research" && countManifestEntries(res.Entries) == 0 {
		if len(res.Entries) == 0 {
			parts = append([]string{fmt.Sprintf(
				"[Trellis] %s 没有未整理的条目，因此没有注入任何规范/研究上下文。开展工作前，"+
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

	// 字节稳定性：与上一次同任务同角色的快照比较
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
		// 告警随记录一起落盘：「这次编译出过什么问题」必须在事后仍可回答。
		Warnings: res.Warnings,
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
	for line := range strings.SplitSeq(string(raw), "\n") {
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
		})
	}
	return out, nil
}

// dedupeCandidates 按规范化路径去重，保留**首次**出现的那条。
//
// 同一份文件可能被收进来两次：清单里手写了一遍、artifactCandidates 又收了一遍，
// 或同一路径在多行里重复。后果是正文内联两遍并双倍计费——上游 #532 实测过一次
// 单次注入 1,015,618 字节（约 253,905 tokens）。
//
// 按规范化后的 Rel 去重而不是 real path：真实路径要在读文件时才解析得到，
// 而去重发生在读之前。清单里同一份文件被写成两种等价写法时 normalizeCandidatePath
// 已把它们收敛成同一个 Rel，那正是需要消掉的重复。
//
// 保留首次而非最后一条：清单的书写顺序就是人的编排意图，artifact 候选是兜底
// 追加的，被 manifest 条目覆盖才是对的。
//
// 但产物身份要**并集**而不是随首条丢失：IsArtifact 决定单文件上限走
// max_artifact_bytes 还是 max_file_bytes（默认 64KB vs 32KB），它是「这个文件
// 是什么角色」的事实，与它是被清单还是被兜底发现出来的无关。丢掉它会让
// 「清单里也写了 prd.md」这种最常见的重叠把产物预算悄悄砍半——去重本是为了
// 少注入一份，不该顺带少注入内容。
func dedupeCandidates(cands []candidate) []candidate {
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
// 清单声明的 reason 回答的是「为什么选中它」，不是「为什么没注入」——两者混用
// 会把路径打错显示成「精心挑选」，而 Dropped 记录的全部价值就是回答后者
// （快照契约第 2 问：为什么某个规范没被注入）。
//
// 这里重跑一次读取只为拿到真实错误：materializeFile 读不到时只返回 nil，
// 不携带原因。代价只落在失败路径上（成功路径一次都不执行）。
func materializeFailureReason(repoRoot string, c candidate) string {
	full := filepath.Join(repoRoot, filepath.FromSlash(c.Rel))
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return c.Reason + "（路径不存在——清单里写的路径可能错了）"
		}
		return c.Reason + fmt.Sprintf("（无法访问：%v）", err)
	}
	// 目录型候选必须单独判：materializeDirectory 的失败点全在 ReadDir 与
	// 「目录里没有 markdown」上，与文件型的读取失败毫无关系。混用一条路径会
	// 说反话——空目录会被报成「读取失败：is a directory」（目录其实好得很），
	// 而「声明成目录的路径其实是个文件」会被报成「未能物化」（真实原因是
	// 类型不符）。两者都恰好是 W5 要消灭的那类张冠李戴。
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

// normalizeCandidatePath 把清单里的引用规范化成仓库相对 POSIX 路径。
//
// 清单里的路径历史上出现过三种写法（仓库相对、带 `./`、相对 `.specrune/`），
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
	// 退一步：当作相对 `.specrune/` 解析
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
		})
	}
	return out
}

// researchCandidates 返回研究代理的候选：规范目录树概览（req:sessions-memory#journal-to-session-conversion/req:injection-chain#research-package-priority）。
//
// 研究代理不要求任务目录，它的价值在于「先看清项目有哪些规范」，
// 所以候选就是 spec 树本身。形态是文件级候选跨包加权轮转：包内
// index.md 优先（其余字典序），跨包按包名字典序交错——优先包（req:injection-chain#research-package-priority：
// --package 声明或 slug 提升的主题信号）每轮取 1 个、普通包每 2 轮
// 取 1 个（吞吐×2），无优先包时逐位退化为 req:sessions-memory#journal-to-session-conversion 纯轮转。预算截断时
// 每包至少入口文件先进入，调查员拿全仓地图、细节按需自读。曾经的
// 包级先到先得让字典序靠前的包吃光预算、其余包整包降级索引行，
// 装配供给与调研对象错位（dropped 仍如实记录，语义不变）。
func researchCandidates(repoRoot string, priority map[string]bool) []candidate {
	specRoot := SpecDir(repoRoot, "")
	if info, err := os.Stat(specRoot); err != nil || !info.IsDir() {
		return nil
	}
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
	// 每包展开文件级候选：文件筛选复用 directoryMarkdown，保证与 manifest
	// 声明 directory 时的展开规则一致；index.md 提到首位。
	groups := make([]pkgGroup, 0, len(names))
	for _, name := range names {
		mds, merr := directoryMarkdown(filepath.Join(specRoot, name))
		if merr != nil || len(mds) == 0 {
			continue
		}
		for i, md := range mds {
			if md == "index.md" && i > 0 {
				mds = append([]string{"index.md"}, append(mds[:i:i], mds[i+1:]...)...)
				break
			}
		}
		files := make([]candidate, 0, len(mds))
		for _, md := range mds {
			rel := DirWorkflow + "/" + DirSpec + "/" + name + "/" + md
			files = append(files, candidate{
				Rel:         rel,
				Source:      "scope",
				Reason:      "规范包 " + name,
				Kind:        "file",
				HeaderLabel: rel,
			})
		}
		groups = append(groups, pkgGroup{files: files, priority: priority[name]})
	}
	return interleaveGroups(groups)
}

// specPackageNames 返回 spec 树下的包目录名集合（req:injection-chain#research-package-priority 优先信号的校验源）。
func specPackageNames(repoRoot string) map[string]bool {
	out := map[string]bool{}
	entries, err := os.ReadDir(SpecDir(repoRoot, ""))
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
	files    []candidate
	priority bool
}

// interleaveGroups 把多组候选加权轮转交错（req:injection-chain#research-package-priority）：优先组每轮各取第
// round 个，普通组每 2 轮取第 round/2 个——声明包吞吐翻倍；无优先组时
// 普通组逐轮取第 round 个，与 req:sessions-memory#journal-to-session-conversion 的纯轮转逐位一致（回归测试双锁）。
// 组内相对序不变；round=0 时普通组同样取到自己的 index.md，保底不破。
// 循环上限预先算定而不是靠「空轮退出」：优先组先取尽时奇数轮天然为空
// （普通组只在偶数轮取），那不是全部取尽。
func interleaveGroups(groups []pkgGroup) []candidate {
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
	var out []candidate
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
		block := "=== " + c.HeaderLabel + " ===\n" + notice
		if !budget.HasRoom(len(block) + blockSep) {
			// 预算放不下索引行：内容不进块，事实降级到 Warnings（fail-visible
			// 但不破顶）；候选裁决仍如实落 Dropped，原因含「预算已耗尽」。
			return &materialized{
				candidate:  c,
				Original:   size,
				Inlined:    false,
				DropReason: c.Reason + "（二进制文件，未内联；预算已耗尽，索引行亦未注入）",
				Warning:    fmt.Sprintf("二进制文件索引行因注入预算耗尽未写入块内: %s", c.Rel),
			}
		}
		budget.Add(len(block) + blockSep)
		return &materialized{
			candidate:  c,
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
	truncated := TruncateUTF8(data, cap)
	content := string(truncated)
	wasTruncated := len(truncated) < size
	if wasTruncated {
		content += truncateNotice(c.Rel, cap)
	}

	block := "=== " + c.HeaderLabel + " ===\n" + content
	if !budget.HasRoom(len(block) + blockSep) {
		notice := indexNotice(c.Rel, size, c.Reason)
		noticeBlock := "=== " + c.HeaderLabel + " ===\n" + notice
		if !budget.HasRoom(len(noticeBlock) + blockSep) {
			// 连索引行都放不下：内容不进块，事实降级到 Warnings；候选仍落
			// Dropped，原因点明预算耗尽（否则模型以为规范「没被选中」）。
			return &materialized{
				candidate:  c,
				Original:   size,
				Truncated:  true,
				Inlined:    false,
				DropReason: c.Reason + "（总预算已耗尽，索引行亦未注入）",
				Warning:    fmt.Sprintf("候选因注入预算耗尽被淘汰，索引行亦未能写入块内: %s", c.Rel),
			}
		}
		budget.Add(len(noticeBlock) + blockSep)
		return &materialized{
			candidate:  c,
			Block:      noticeBlock,
			Bytes:      len(notice),
			Original:   size,
			Truncated:  true,
			Inlined:    false,
			DropReason: c.Reason + "（总预算已耗尽，仅保留索引行）",
		}
	}
	budget.Add(len(block) + blockSep)
	return &materialized{
		candidate: c,
		Block:     block,
		Bytes:     len(block),
		Original:  size,
		Truncated: wasTruncated,
		Inlined:   true,
	}
}

func materializeDirectory(repoRoot string, c candidate, budget *Budget, maxFile, maxArtifact int) []materialized {
	full := filepath.Join(repoRoot, filepath.FromSlash(c.Rel))
	mds, err := directoryMarkdown(full)
	if err != nil {
		return nil
	}
	var out []materialized
	if len(mds) > maxDirectoryFiles {
		// 上限截断必须留下裁决记录。被砍掉的文件此前既不在 Entries 也不在
		// Dropped，读者无从区分「这个目录里就只有这么多规范」与「还有，但被
		// 上限砍了」——后者是会随上限调整而变化的实质缺失。
		omitted := len(mds) - maxDirectoryFiles
		notice := fmt.Sprintf(
			"[Trellis] 目录 %s 下共有 %d 个 markdown，上限 %d，只注入了排序后的前 %d 个；"+
				"其余 %d 个（%s 起）未被注入。",
			c.Rel, len(mds), maxDirectoryFiles, maxDirectoryFiles, omitted, mds[maxDirectoryFiles])
		block := "=== " + c.HeaderLabel + " ===\n" + notice
		verdict := fmt.Sprintf("目录 markdown 数量超过上限 %d，%d 个未注入", maxDirectoryFiles, omitted)
		if budget.HasRoom(len(block) + blockSep) {
			budget.Add(len(block) + blockSep)
			out = append(out, materialized{
				candidate:  c,
				Block:      block,
				Bytes:      len(notice),
				Original:   len(mds),
				Truncated:  true,
				Inlined:    false,
				DropReason: verdict,
			})
		} else {
			// 截断裁决本身也放不下：内容不进块，事实降级到 Warnings（裁决仍须
			// 可见），但上限内的文件继续按截断后的列表逐个走预算。
			out = append(out, materialized{
				candidate:  c,
				Original:   len(mds),
				Truncated:  true,
				Inlined:    false,
				DropReason: verdict,
				Warning:    fmt.Sprintf("目录 %s 的超限截断裁决因注入预算耗尽未写入块内", c.Rel),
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
// .trellis/tasks/<task>/research/ 下的文件。不问来源——manifest 引用、
// scope 追加、目录展开进来的都算，消费侧只认路径。
func isResearchDoc(rel string) bool {
	return strings.HasPrefix(rel, DirWorkflow+"/"+DirTasks+"/") &&
		strings.Contains(rel, "/"+DirResearch+"/")
}

// researchStaleNotice 按 req:sessions-memory#worktree-path-behavior 判定一份已物化的 research 报告是否过期，
// 过期则返回注入块内的警告文本；空串表示不标注——无卡（旧格式，
// doctor 已单独警告）、卡缺 revision、非 git（head 为空串）或锚定的
// rev 与当前 HEAD 相符（等值或短缩写前缀）。全部 fail-soft：环境问题
// 与「没写卡」都不是过期。
func researchStaleNotice(repoRoot string, m materialized, head func() string) string {
	if !isResearchDoc(m.Rel) {
		return ""
	}
	data, err := readContained(repoRoot, filepath.Join(repoRoot, filepath.FromSlash(m.Rel)))
	if err != nil {
		return ""
	}
	card := parseEvidenceCard(string(data))
	cardRev := strings.TrimSpace(card.revision)
	if !card.has || cardRev == "" {
		return ""
	}
	cur := head()
	// 缩写也算新鲜：卡里的 revision 可能是 HEAD 的缩写形态（手写卡、
	// 外部工具落盘都常见 7~12 位短 rev），与 HEAD 等值或为其前缀都算
	// 锚定当前——全量比对会把短 rev 永久误标过期。
	if cur == "" || cardRev == cur || strings.HasPrefix(cur, cardRev) {
		return ""
	}
	return fmt.Sprintf("> [Trellis] 证据卡过期（req:sessions-memory#worktree-path-behavior）：报告锚定 rev %s，当前 HEAD %s。"+
		"引用的 file:line 可能已漂移——先重核再依赖；重核不通过按未确立处理（req:cli-commands#init-options-documented 过期不猜）。",
		shortRev(cardRev), shortRev(cur))
}

// insertAfterHeader 把警告插进注入块标题行之后——警告要出现在报告正文的
// 第一段，agent 想跳过都跳不掉（req:sessions-memory#worktree-path-behavior 的全部意义）。
func insertAfterHeader(block, notice string) string {
	header, rest, _ := strings.Cut(block, "\n")
	return header + "\n" + notice + "\n" + rest
}

// shortRev 缩写 rev 到 12 位：警告是给人/agent 扫读的，全 40 位只会把
// 两个 rev 的对比埋掉。新鲜比对容忍卡侧短缩写（前缀即锚定当前，见
// researchStaleNotice），缩写在文案里也只有展示意义（req:sessions-memory#worktree-path-behavior）。
func shortRev(rev string) string {
	if len(rev) > 12 {
		return rev[:12]
	}
	return rev
}

// readContained 读取文件，并保证它没有通过符号链接逃出仓库。
//
// `.specrune` 本身可能是指向仓库外共享存储的软链（上游 #567），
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
