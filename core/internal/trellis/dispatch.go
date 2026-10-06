package trellis

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// dispatch.go 实现 `specrune dispatch`（需求规格 §50）：research 派发底单
// 落盘。§47.1 登记表是调查员的自报（它说自己翻了什么），自报无对账就是笔
// 糊涂账；底单是 core 记的另一本——派发时塞给它什么，白纸黑字。两本账的
// 交叉核对（漏报检测）不在本文件，待后续。

// DispatchRecord 是一张派发底单（§50.2）。
type DispatchRecord struct {
	Slug      string          `json:"slug"`
	Task      string          `json:"task"`
	Agent     string          `json:"agent"`
	Revision  string          `json:"revision"`
	CreatedAt string          `json:"created_at"`
	Context   DispatchContext `json:"context"`
}

// DispatchContext 是底单的核心：一次真实 research 编译的实际输入清单。
type DispatchContext struct {
	Hash    string          `json:"hash"`
	Bytes   int             `json:"bytes"`
	Entries []DispatchEntry `json:"entries,omitempty"`
	Dropped []DispatchDrop  `json:"dropped,omitempty"`
}

type DispatchEntry struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Bytes  int    `json:"bytes"`
}

type DispatchDrop struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// dispatchSlugRe 是 slug 的安全字符集（§50.1）。校验放在 trellis 层而不是
// 只靠 CLI：Dispatch 是导出函数，slug 直接拼进落盘路径，含 `/` 或 `..`
// 就是一次写穿——路径沙箱与 context.go 的 ResolveTaskRef 同一条纪律。
var dispatchSlugRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Dispatch 为一次 research 派发落底单，返回底单绝对路径。
// 清单来自一次真实的 CompileContext(agent=research)——底单与快照同源同刻
// （compile 本就无条件落快照），不另造清单构造逻辑。同 slug 重复派发覆盖
// 前单：补发场景（§47.3）下报告只对最后一单，历史轮次在快照链里可溯。
func Dispatch(repoRoot, taskRef, slug string) (string, error) {
	if !dispatchSlugRe.MatchString(slug) {
		return "", fmt.Errorf("slug %q 含非法字符（合法集：字母/数字/./_/-）", slug)
	}
	taskDir, err := ResolveTaskRef(taskRef, repoRoot)
	if err != nil {
		return "", err
	}
	if info, statErr := os.Stat(taskDir); statErr != nil || !info.IsDir() {
		return "", fmt.Errorf("任务目录不存在：%s", taskRef)
	}

	// agent=research 的编译不需要活跃任务指针，但底单必须有任务（§50.1：
	// 底单的价值在于与任务 research/ 对账），上面已解析出 taskDir。
	res, cerr := CompileContext(CompileParams{RepoRoot: repoRoot, TaskRef: taskRef, Agent: "research"})
	if cerr != nil {
		return "", cerr
	}

	rec := DispatchRecord{
		Slug:      slug,
		Task:      res.TaskRef,
		Agent:     "research",
		Revision:  doctorRevision(repoRoot),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Context: DispatchContext{
			Hash:    res.Hash,
			Bytes:   res.Bytes,
			Entries: make([]DispatchEntry, 0, len(res.Entries)),
			Dropped: make([]DispatchDrop, 0, len(res.Dropped)),
		},
	}
	for _, e := range res.Entries {
		rec.Context.Entries = append(rec.Context.Entries, DispatchEntry{
			File: e.File, Reason: e.Reason, Source: e.Source, Bytes: e.Bytes,
		})
	}
	for _, d := range res.Dropped {
		rec.Context.Dropped = append(rec.Context.Dropped, DispatchDrop{
			File: d.File, Reason: d.Reason,
		})
	}

	dir := filepath.Join(taskDir, DirDispatch)
	if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
		return "", mkErr
	}
	raw, jerr := json.MarshalIndent(rec, "", "  ")
	if jerr != nil {
		return "", jerr
	}
	path := filepath.Join(dir, slug+".json")
	if wErr := WriteFileAtomic(path, append(raw, '\n'), 0o644); wErr != nil {
		return "", wErr
	}
	return path, nil
}
