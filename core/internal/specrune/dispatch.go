package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"specrune/internal/disk"
)

// dispatch.go 实现 `specrune dispatch`（req:injection-chain#research-package-priority）：research 派发底单
// 落盘。req:cli-commands#option-registration-background 登记表是调查员的自报（它说自己翻了什么），自报无对账就是笔
// 糊涂账；底单是 core 记的另一本——派发时塞给它什么，白纸黑字。两本账的
// 交叉核对（漏报检测）不在本文件，待后续。

// DispatchRecord 是一张派发底单（req:injection-chain#research-package-priority）。PriorityPkgs 是本次派发的
// 主题优先包（req:injection-chain#research-package-priority，--package 显式 ∪ slug 提升后的有效集），落盘供两本
// 账对账；Path/Warnings 是给 CLI 的派生信息，不进 JSON。
type DispatchRecord struct {
	Slug         string          `json:"slug"`
	Task         string          `json:"task"`
	Agent        string          `json:"agent"`
	Revision     string          `json:"revision"`
	CreatedAt    string          `json:"created_at"`
	PriorityPkgs []string        `json:"priorityPkgs,omitempty"`
	Path         string          `json:"-"`
	Warnings     []string        `json:"-"`
	Context      DispatchContext `json:"context"`
}

// DispatchContext 是底单的核心：一次真实 research 编译的实际输入清单。
type DispatchContext struct {
	Hash    string          `json:"hash"`
	Bytes   int             `json:"bytes"`
	Entries []DispatchEntry `json:"entries,omitempty"`
	Dropped []DispatchDrop  `json:"dropped,omitempty"`
}

type DispatchEntry struct {
	Kind   string `json:"kind,omitempty"`
	File   string `json:"file"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Bytes  int    `json:"bytes"`
}

type DispatchDrop struct {
	Kind   string `json:"kind,omitempty"`
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// dispatchSlugRe 是 slug 的安全字符集（req:injection-chain#research-package-priority）。校验放在 specrune 层而不是
// 只靠 CLI：Dispatch 是导出函数，slug 直接拼进落盘路径，含 `/` 或 `..`
// 就是一次写穿——路径沙箱与 context.go 的 ResolveTaskRef 同一条纪律。
var dispatchSlugRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// dispatchSegRe 是 slug 的段分隔符（req:injection-chain#research-package-priority）：主题命名习惯用 - 连接，
// _ 与 . 也接受，切出的段恰为规范包名即提升。
var dispatchSegRe = regexp.MustCompile(`[-_.]`)

// Dispatch 为一次 research 派发落底单，返回底单记录（Path 为绝对路径）。
// 清单来自一次真实的 CompileContext(agent=research)——底单与快照同源同刻
// （compile 本就无条件落快照），不另造清单构造逻辑。explicitPriority 是
// CLI 层 --package 的显式声明（req:injection-chain#research-package-priority）；slug 含包名段的自动提升在此合并。
// 同 slug 重复派发覆盖前单：补发场景（req:cli-commands#spec-side-options-registered）下报告只对最后一单，
// 历史轮次在快照链里可溯。
func Dispatch(repoRoot, taskRef, slug string, explicitPriority []string) (DispatchRecord, error) {
	if !dispatchSlugRe.MatchString(slug) {
		return DispatchRecord{}, fmt.Errorf("slug %q 含非法字符（合法集：字母/数字/./_/-）", slug)
	}
	taskDir, err := disk.ResolveTaskRef(taskRef, repoRoot)
	if err != nil {
		return DispatchRecord{}, err
	}
	if info, statErr := os.Stat(taskDir); statErr != nil || !info.IsDir() {
		return DispatchRecord{}, fmt.Errorf("任务目录不存在：%s", taskRef)
	}

	priority := mergePriorityPkgs(explicitPriority, slugPriorityPkgs(repoRoot, slug))
	if priority == nil {
		// 派发语境的「无信号」是显式结论（--package 与 slug 都算过了），
		// 不是「未声明」：转空切片，防止 CompileContext 的底单回填把
		// 上一张底单的主题继承进本次编译——加权了却不落账，两本账
		// 反向断裂。nil 只属于没有派发语境的裸 compile。
		priority = []string{}
	}

	// agent=research 的编译不需要活跃任务指针，但底单必须有任务（req:injection-chain#research-package-priority：
	// 底单的价值在于与任务 research/ 对账），上面已解析出 taskDir。
	res, cerr := CompileContext(CompileParams{
		RepoRoot:     repoRoot,
		TaskRef:      taskRef,
		Agent:        "research",
		PriorityPkgs: priority,
	})
	if cerr != nil {
		return DispatchRecord{}, cerr
	}

	rec := DispatchRecord{
		Slug:      slug,
		Task:      res.TaskRef,
		Agent:     "research",
		Revision:  doctorRevision(repoRoot),
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Warnings:  res.Warnings,
		Context: DispatchContext{
			Hash:    res.Hash,
			Bytes:   res.Bytes,
			Entries: make([]DispatchEntry, 0, len(res.Entries)),
			Dropped: make([]DispatchDrop, 0, len(res.Dropped)),
		},
	}
	for _, e := range res.Entries {
		rec.Context.Entries = append(rec.Context.Entries, DispatchEntry{
			File: e.File, Reason: e.Reason, Source: e.Source, Bytes: e.Bytes, Kind: e.Kind,
		})
	}
	for _, d := range res.Dropped {
		rec.Context.Dropped = append(rec.Context.Dropped, DispatchDrop{
			File: d.File, Reason: d.Reason, Kind: d.Kind,
		})
	}

	dir := filepath.Join(taskDir, disk.DirDispatch)
	if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
		return DispatchRecord{}, mkErr
	}
	// PriorityPkgs 只记 CompileContext 验证后的有效集（拼错的已告警剔除），
	// 随底单落盘供两本账对账。
	valid := make([]string, 0, len(priority))
	known := specPackageNames(repoRoot)
	for _, name := range priority {
		if known[name] {
			valid = append(valid, name)
		}
	}
	sort.Strings(valid)
	rec.PriorityPkgs = valid
	raw, jerr := json.MarshalIndent(rec, "", "  ")
	if jerr != nil {
		return DispatchRecord{}, jerr
	}
	path := filepath.Join(dir, slug+".json")
	if wErr := disk.WriteFileAtomic(path, append(raw, '\n'), 0o644); wErr != nil {
		return DispatchRecord{}, wErr
	}
	rec.Path = path
	return rec, nil
}

// latestDispatchPriority 读 taskDir/.dispatch/ 下最新一张底单（按
// created_at 解析后的时间序，见 Dispatch 落盘时的亚秒精度），返回其有效
// 优先包与底单相对仓库根的路径。没有底单、最新底单无信号、任务目录缺席、
// 解析失败一律返回空——采用失败就退化纯轮转，不报错：旧底单 schema 漂移
// 不是消费侧的错。无信号也返回空（不回溯更早的有信号底单——最近
// 一次派发没带主题，就是明确的「无主题」）。
func latestDispatchPriority(repoRoot, taskDir string) ([]string, string) {
	if taskDir == "" {
		return nil, ""
	}
	dir := filepath.Join(taskDir, disk.DirDispatch)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, ""
	}
	var newest DispatchRecord
	var newestAt time.Time
	var newestName string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			continue
		}
		var rec DispatchRecord
		if jerr := json.Unmarshal(raw, &rec); jerr != nil {
			continue
		}
		// 比较解析后的时间而非字符串：created_at 带亚秒后字段宽度可变，
		// 字典序不再等于时间序（旧秒精度底单仍可解析）。解析失败得零值，
		// 自然排在有效时间之前。
		at, _ := time.Parse(time.RFC3339, rec.CreatedAt)
		if newestName == "" || at.After(newestAt) {
			newest, newestName, newestAt = rec, e.Name(), at
		}
	}
	if newestName == "" || len(newest.PriorityPkgs) == 0 {
		return nil, ""
	}
	rel, _ := filepath.Rel(repoRoot, filepath.Join(dir, newestName))
	return newest.PriorityPkgs, filepath.ToSlash(rel)
}

// slugPriorityPkgs 把 slug 的分隔段（-_. 切开）恰为规范包名的提升为
// 优先包（req:injection-chain#research-package-priority）：api-remote-terminal → api。slug 是调查主题的
// 自由命名，段名撞上包名即为最强主题信号。
func slugPriorityPkgs(repoRoot, slug string) []string {
	known := specPackageNames(repoRoot)
	var out []string
	for _, seg := range dispatchSegRe.Split(slug, -1) {
		if seg != "" && known[seg] && !containsStr(out, seg) {
			out = append(out, seg)
		}
	}
	return out
}

// mergePriorityPkgs 合并显式声明与 slug 提升并去重，保持首次出现序。
func mergePriorityPkgs(parts ...[]string) []string {
	var out []string
	for _, part := range parts {
		for _, name := range part {
			if !containsStr(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}

func containsStr(list []string, s string) bool {
	return slices.Contains(list, s)
}
