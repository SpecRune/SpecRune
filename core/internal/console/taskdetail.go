package console

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/trellis"
)

// 任务详情端点（GET /api/task?root=&ref=）。
//
// 控制台是观测工具：任务看板不能只有一行标题，prd / design 的正文、
// 上下文清单的「为什么选中这条」必须点开就能看到，否则「注入了什么」
// 依旧是个黑盒（需求规格 §18）。
//
// 读面收敛在两层：
//  1. ref 经 trellis.ResolveTaskRef（EvalSymlinks + within 仓库）解析；
//  2. 解析结果必须再 within .trellis/tasks——ResolveTaskRef 只保证不逃出
//     仓库，对「读文件」的端点来说太宽，控制台只服务任务目录。
//
// docs 按固定文件名枚举（prd / design / implement / record），不列举任务
// 目录：列举会把目录里的任意文件变成 API 可读面，违反最小暴露。

// maxDocBytes 是单个产物正文的截断上限。
//
// 任务产物正常在几十 KB 量级；上限只挡异常输入（比如有人把日志粘进了
// prd.md），超过它浏览器渲染也没有意义。
const maxDocBytes = 1 << 20

// TaskDetail 是 /api/task 的响应。字段契约的唯一锚点是
// .trellis/spec/backend/console-api.md（前端已迁出至 github.com/52mzd/SpecRune，
// fork 侧按该规范对齐；需求规格 §18.2）。
type TaskDetail struct {
	// Ref 是归一化后的任务引用（活跃 = 目录名；归档 = archive/<月>/<目录>）
	Ref  string `json:"ref"`
	Dir  string `json:"dir"`
	Path string `json:"path"` // 仓库内 POSIX 相对路径
	// Meta 是 task.json 原样 map：控制台是观测工具，不挑拣字段，
	// 上游或未来版本新增的字段原样透出
	Meta map[string]any `json:"meta"`
	// Files 是各产物的存在性，键为 prd / design / implement / record
	Files map[string]bool `json:"files"`
	// Docs 只含存在的产物正文
	Docs map[string]Doc `json:"docs"`
	// Context 是 implement.jsonl / check.jsonl 的解析条目
	Context TaskContext `json:"context"`
}

// Doc 是一份产物正文。截断时 Truncated 为 true，正文是截断后的前缀。
type Doc struct {
	Content   string `json:"content"`
	Bytes     int    `json:"bytes"`
	Truncated bool   `json:"truncated,omitempty"`
}

// TaskContext 是任务的两份上下文清单。
type TaskContext struct {
	Implement []CtxRow `json:"implement"`
	Check     []CtxRow `json:"check"`
}

// CtxRow 是清单里的一行。示例行（research 代理写出的变体）保留并标注，
// 不静默过滤——「为什么上下文少了这条」本身就是观测信息。
type CtxRow struct {
	File    string `json:"file"`
	Reason  string `json:"reason"`
	Example bool   `json:"example,omitempty"`
}

// taskDocNames 是 docs 的固定枚举顺序（也决定 Files 键）。
var taskDocNames = []string{"prd", "design", "implement", "record"}

func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("root"))
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if root == "" || ref == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 root 与 ref 参数"})
		return
	}
	if info, err := os.Stat(trellis.WorkflowDir(root)); err != nil || !info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "不是一个 SpecRune 项目: " + root})
		return
	}

	abs, err := trellis.ResolveTaskRef(ref, root)
	if err != nil {
		// 解析失败含「空引用」「逃出仓库」两类，都是调用方的输入问题
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	// 收窄到任务目录。EvalSymlinks 后比较：.trellis 或 tasks 本身是符号链接时
	// 字面路径会分叉，比较必须落在真实路径上。
	tasksReal := trellis.TasksDir(root)
	if resolved, err := filepath.EvalSymlinks(tasksReal); err == nil {
		tasksReal = resolved
	}
	if !withinTaskDir(abs, tasksReal) {
		// 越界与不存在统一 404：控制台无鉴权，区分二者只是给外部探测者
		// 确认仓库布局（需求规格 §18.2）
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "任务不存在: " + ref})
		return
	}

	task, err := trellis.LoadTask(abs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "读取 task.json 失败: " + err.Error()})
		return
	}
	if task == nil {
		// 没有 task.json 的目录不是任务
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "任务不存在: " + ref})
		return
	}

	// 仓库根本身可能是符号链接（Windows 目录联接），而 abs 已是解析后的
	// 真实路径；相对路径必须从同一基准算，否则会带出 .. 段。
	rootReal := root
	if resolved, rerr := filepath.EvalSymlinks(root); rerr == nil {
		rootReal = resolved
	}
	relToTasks, rerr := filepath.Rel(tasksReal, abs)
	if rerr != nil {
		relToTasks = task.DirName
	}
	normRef := filepath.ToSlash(relToTasks)

	files := map[string]bool{}
	docs := map[string]Doc{}
	for _, name := range taskDocNames {
		files[name] = false
	}
	docFiles := map[string]string{
		"prd":       trellis.FilePRD,
		"design":    trellis.FileDesign,
		"implement": trellis.FileImplement,
		"record":    trellis.FileRecord,
	}
	for key, fname := range docFiles {
		raw, err := os.ReadFile(filepath.Join(abs, fname))
		if err != nil {
			continue
		}
		files[key] = true
		if len(raw) > maxDocBytes {
			docs[key] = Doc{Content: string(raw[:maxDocBytes]), Bytes: len(raw), Truncated: true}
			continue
		}
		docs[key] = Doc{Content: string(raw), Bytes: len(raw)}
	}

	ctx := TaskContext{Implement: []CtxRow{}, Check: []CtxRow{}}
	for key, fname := range map[string]string{"implement": trellis.FileImplementJL, "check": trellis.FileCheckJL} {
		rows, err := trellis.ReadContextFile(filepath.Join(abs, fname))
		if err != nil {
			continue
		}
		out := make([]CtxRow, 0, len(rows))
		for _, row := range rows {
			out = append(out, CtxRow{File: row.File, Reason: row.Reason, Example: row.Example})
		}
		if key == "implement" {
			ctx.Implement = out
		} else {
			ctx.Check = out
		}
	}

	relPath, rerr := filepath.Rel(rootReal, abs)
	if rerr != nil {
		relPath = task.DirName
	}

	writeJSON(w, http.StatusOK, TaskDetail{
		Ref:     normRef,
		Dir:     task.DirName,
		Path:    filepath.ToSlash(relPath),
		Meta:    task.Raw,
		Files:   files,
		Docs:    docs,
		Context: ctx,
	})
}

// withinTaskDir 判断 path（已 EvalSymlinks）是否落在真实任务目录之内。
func withinTaskDir(path, tasksDir string) bool {
	normPath := filepath.Clean(path)
	normDir := filepath.Clean(tasksDir)
	if normPath == normDir {
		return false // 任务目录本身不是任务
	}
	return strings.HasPrefix(normPath, normDir+string(filepath.Separator))
}
