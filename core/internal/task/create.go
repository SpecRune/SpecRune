package task

import (
	"crypto/rand"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// CreateParams 是创建任务的输入。
type CreateParams struct {
	Title       string
	Description string
	// Slug 必填：任务目录名的主体（ASCII 字母/数字/连字符），不做标题推导（req:task-lifecycle#task-create-slug-required）
	Slug     string
	Assignee string
	Priority string
	// Parent 是父任务的目录名或引用
	Parent string
	// DependsOn 是本任务依赖的兄弟任务（目录名或引用），建任务时一次写完依赖表
	// （req:task-decomposition#task-depends-on-contract）。解析与校验发生在任何写入之前。
	DependsOn []string
	// Package 仅多仓库模式生效
	Package    string
	BaseBranch string
	// Meta 是用户自定义元数据（扁平字符串键值）
	Meta map[string]string
	// Force 允许覆盖已存在任务的 task.json
	Force bool
	// NoStart 跳过自动绑定当前会话
	NoStart bool
	// ContextKey / Platform 用于自动绑定（由调用方解析后传入）
	ContextKey string
	Platform   string
}

// CreateResult 是创建结果。
type CreateResult struct {
	DirName    string
	TaskDir    string
	TaskRef    string // .specrune/tasks/<MM-DD-slug>
	CreatedDir bool
	CreatedJL  bool
	Online     bool // 在线追踪模式：未生成 prd.md，正文在远端 issue
	Activated  bool
	Warnings   []string
}

// CreateTask 创建任务，返回仓库相对引用。
//
// 所有校验都在任何写入之前（与上游一致）：被拒绝的创建必须让工作树保持原样，
// 否则一次失败的请求会留下需要人工清理的半成品。
//
// 会话指针绑定与 after_create 钩子属于跨上下文编排，由 specrune 侧的同名包装
// 在本核心成功返回之后执行。
func CreateTask(repoRoot string, p CreateParams) (*CreateResult, error) {
	title := StripBlank(p.Title)
	if title == "" {
		return nil, fmt.Errorf("标题不能为空（纯空白不算）。\n" +
			"  在这里拦住，代价是重敲一次命令。")
	}
	description := StripBlank(p.Description)
	if description == "" {
		return nil, fmt.Errorf("描述不能为空（纯空白不算）。\n" +
			"  传 --description \"<这个任务交付什么>\"。")
	}

	cfg, err := config.LoadConfig(repoRoot)
	if err != nil {
		return nil, err
	}

	// 在线模式：正文权威在远端 issue，本地只留身份文件（task.json + 两个清单）。
	// 这里只决定「不写 prd.md」，建 issue 由 CLI 层做——store 不认识网络。
	online := false
	if ext, ok := cfg.ExternalTracker(); ok && ext.IsOnline() {
		online = true
	}

	pkg := strings.TrimSpace(p.Package)
	var warnings []string
	if !cfg.IsMonorepo() {
		if pkg != "" {
			warnings = append(warnings, "单仓库项目：--package 已忽略")
		}
		pkg = ""
	} else if pkg != "" {
		if _, ok := cfg.Packages()[pkg]; !ok {
			avail := make([]string, 0)
			for name := range cfg.Packages() {
				avail = append(avail, name)
			}
			sort.Strings(avail)
			list := "(无)"
			if len(avail) > 0 {
				list = strings.Join(avail, ", ")
			}
			return nil, fmt.Errorf("未知的包 %q。可选：%s", pkg, list)
		}
	} else {
		pkg = cfg.DefaultPackage()
	}

	assignee := strings.TrimSpace(p.Assignee)
	if assignee == "" {
		assignee = disk.Developer(repoRoot)
	}
	if assignee == "" {
		return nil, fmt.Errorf("没有设置开发者身份。\n" + disk.DeveloperHint)
	}

	creator := disk.Developer(repoRoot)
	if creator == "" {
		creator = assignee
	}

	slug := strings.TrimSpace(p.Slug)
	if slug == "" {
		return nil, fmt.Errorf("缺少 --slug（必填；标题不用于推导，非 ASCII 标题推导会得到空目录名）。\n" +
			"  传 ASCII 字母/数字/连字符的主体，例如 --slug rate-limit。")
	}
	if strings.ContainsAny(slug, `/\`) || strings.Contains(slug, "..") {
		return nil, fmt.Errorf("--slug 必须是普通名字，不能含路径分隔符或 '..': %s", slug)
	}

	datePrefix := disk.DatePrefix()
	// 防「把完整任务目录名粘进 --slug」，否则会得到 MM-DD-MM-DD-slug（上游 #377）
	if m := taskDirNameRe.FindStringSubmatch(slug); m != nil {
		mm, _ := parseIntSafe(m[1])
		dd, _ := parseIntSafe(m[2])
		if mm >= 1 && mm <= 12 && dd >= 1 && dd <= 31 {
			gotPrefix := m[1] + "-" + m[2]
			if gotPrefix == datePrefix {
				slug = m[3]
				warnings = append(warnings,
					fmt.Sprintf("--slug 不应含 MM-DD 前缀，已规范化为 %q", slug))
			} else {
				return nil, fmt.Errorf("--slug 以日期前缀 (%s-) 开头，但 create 始终使用今天的日期 (%s)。\n"+
					"  只传 slug 主体，例如 --slug %s", gotPrefix, datePrefix, m[3])
			}
		}
	}

	// 父任务在任何写入之前解析：失败即失败的请求，不能留下「看起来成功了」的半成品关系。
	var parentDir string
	var parentData map[string]any
	if strings.TrimSpace(p.Parent) != "" {
		pd, err := ResolveTaskDir(p.Parent, repoRoot)
		if err != nil {
			return nil, fmt.Errorf("父任务无法解析: %s\n  未创建任何任务。请传一个已存在的任务目录。", p.Parent)
		}
		parentJSON := filepath.Join(pd, disk.FileTaskJSON)
		if !disk.FileExists(parentJSON) {
			return nil, fmt.Errorf("父任务的 task.json 不存在: %s\n  未创建任何任务。", p.Parent)
		}
		data, err := disk.ReadJSONMap(parentJSON)
		if err != nil {
			return nil, fmt.Errorf("父任务 task.json 读取失败: %w\n  未创建任何任务。请先修好它再重试。", err)
		}
		parentDir, parentData = pd, data
	}

	// 依赖同样在任何写入之前解析：依赖表是「先后」的唯一表达，写错了要人工比对
	// 两个 task.json 才能发现（req:task-decomposition#task-depends-on-contract）。
	dependsOn, err := resolveCreateDependsOn(p.DependsOn, parentDir, repoRoot)
	if err != nil {
		return nil, err
	}

	if err := disk.EnsureTasksDir(repoRoot); err != nil {
		return nil, err
	}

	dirName := datePrefix + "-" + slug
	taskDir := filepath.Join(disk.TasksDir(repoRoot), dirName)
	taskJSON := filepath.Join(taskDir, disk.FileTaskJSON)

	// 归档同名冲突检查：在任何变更之前
	if archived := findArchivedByName(disk.TasksDir(repoRoot), dirName); archived != "" {
		return nil, fmt.Errorf("该任务已归档: %s\n  归档位置: %s\n  若要新建任务，请换一个 slug。",
			dirName, disk.RepoRel(archived, repoRoot))
	}

	createdDir := true
	if info, err := os.Stat(taskDir); err == nil && info.IsDir() {
		if !p.Force {
			return nil, fmt.Errorf("任务已存在: %s\n  已存在位置: %s\n  请换一个 --slug，或传 --force 覆盖其 task.json。",
				dirName, disk.RepoRel(taskDir, repoRoot))
		}
		warnings = append(warnings,
			fmt.Sprintf("--force：正在覆盖已存在任务的 task.json: %s", dirName))
		createdDir = false
	} else {
		if err := os.MkdirAll(taskDir, 0o755); err != nil {
			return nil, err
		}
	}

	today := disk.Today()

	// 记录 PR 目标分支。优先用仓库真实默认分支（origin/HEAD），
	// 这样从特性分支建的任务不会把自己的分支写成 PR 目标。
	currentBranch := disk.CurrentBranchName(repoRoot)
	if currentBranch == "" {
		currentBranch = "main"
	}
	baseBranch := strings.TrimSpace(p.BaseBranch)
	if baseBranch == "" {
		if resolved := disk.DefaultBranch(repoRoot); resolved != "" {
			baseBranch = resolved
		} else {
			baseBranch = currentBranch
			warnings = append(warnings, fmt.Sprintf(
				"无法解析仓库默认分支（未配置远端、离线等）；base_branch 暂记为当前分支 %q。传 --base-branch 可覆盖。",
				baseBranch))
		}
	}

	meta := map[string]string{}
	maps.Copy(meta, p.Meta)

	taskData := map[string]any{
		"id":            slug,
		"name":          slug,
		"title":         p.Title,
		"description":   description,
		"status":        StatusPlanning,
		"dev_type":      nil,
		"scope":         nil,
		"package":       nilIfEmpty(pkg),
		"priority":      priorityOrDefault(p.Priority),
		"creator":       creator,
		"assignee":      assignee,
		"createdAt":     today,
		"completedAt":   nil,
		"branch":        nil,
		"base_branch":   baseBranch,
		"worktree_path": nil,
		"commit":        nil,
		"pr_url":        nil,
		"subtasks":      []any{},
		"children":      []any{},
		"parent":        nil,
		"relatedFiles":  []any{},
		"notes":         "",
		"meta":          toAnyMap(meta),
	}

	// depends_on 只在有依赖时落键：空数组没有任何信息，却会让每个新 task.json
	// 多出一行，老仓库与新建任务的可读差异平白拉开。读侧两种形态都视为「无依赖」。
	if len(dependsOn) > 0 {
		taskData["depends_on"] = RefsToAny(dependsOn)
	}
	// 同目录重建必须与任务内容一起换代，不能依赖可选的回执写入。
	if !createdDir {
		taskData["instance_id"] = disk.HashValue(rand.Text())
	}

	if err := disk.WriteTaskJSON(taskJSON, taskData); err != nil {
		if createdDir {
			_ = os.Remove(taskDir)
		}
		return nil, fmt.Errorf("写入 task.json 失败: %w\n  未创建任何任务: %s", err, dirName)
	}

	prdPath := filepath.Join(taskDir, disk.FilePRD)
	if !online && !disk.FileExists(prdPath) {
		if err := disk.WriteTextHostNewline(prdPath, disk.DefaultPRDContent(p.Title, description), 0o644); err != nil {
			return nil, fmt.Errorf("写入 prd.md 失败: %w", err)
		}
	}

	createdJL := false
	if HasSubagentPlatform(repoRoot) {
		for _, name := range []string{disk.FileImplementJL, disk.FileCheckJL} {
			jl := filepath.Join(taskDir, name)
			if !disk.FileExists(jl) {
				if err := disk.WriteFileAtomic(jl, nil, 0o644); err != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", name, err)
				}
			}
		}
		createdJL = true
	}

	if parentDir != "" && parentData != nil {
		parentJSON := filepath.Join(parentDir, disk.FileTaskJSON)
		children := ensureChildrenList(parentData)
		found := false
		for _, c := range children {
			if s, ok := c.(string); ok && s == dirName {
				found = true
				break
			}
		}
		if !found {
			children = append(children, dirName)
			parentData["children"] = children
			if err := disk.WriteTaskJSON(parentJSON, parentData); err != nil {
				return nil, fmt.Errorf("写入父任务失败: %w\n"+
					"  任务已在 %s，但未与 %s 建立链接。请用 add-subtask 手动重连。",
					err, disk.RepoRel(taskDir, repoRoot), filepath.Base(parentDir))
			}
		}
		taskData["parent"] = filepath.Base(parentDir)
		if err := disk.WriteTaskJSON(taskJSON, taskData); err != nil {
			return nil, fmt.Errorf("写入 task.json 失败: %w\n"+
				"  链接处于半写状态：%s 已把 %q 记为子任务，但新任务没有记录父任务。",
				err, filepath.Base(parentDir), dirName)
		}
	} else if len(dependsOn) > 0 {
		if err := disk.WriteTaskJSON(taskJSON, taskData); err != nil {
			return nil, fmt.Errorf("写入 task.json 失败: %w\n  未创建任何任务: %s", err, dirName)
		}
	}

	return &CreateResult{
		DirName:    dirName,
		TaskDir:    taskDir,
		TaskRef:    disk.DirWorkflow + "/" + disk.DirTasks + "/" + dirName,
		CreatedDir: createdDir,
		CreatedJL:  createdJL,
		Online:     online,
		Warnings:   warnings,
	}, nil
}

// resolveCreateDependsOn 把 create 收到的依赖引用收敛成完整目录名。
//
// 三条约束在写入任一文件之前判定（req:task-decomposition#task-depends-on-contract）：
//   - 依赖必须能解析到一个存在的任务；
//   - 依赖必须**已属同一父任务**——`--parent` 只在本任务一侧自动挂链，兄弟任务
//     不会跟着被改写，所以「先建父、再按顺序建子」是唯一不会留下跨父依赖的顺序；
//   - 依赖链不得成环（新任务没有后继，成环只可能由依赖之间互相指认造成）。
//
// 第三条留给 `task validate` 兜：这里的任务是新的，任何已有任务都不可能依赖它。
func resolveCreateDependsOn(refs []string, parentDir, repoRoot string) ([]string, error) {
	raw := normalizeTaskRefs(refs)
	if len(raw) == 0 {
		return nil, nil
	}
	parentName := ""
	if parentDir != "" {
		parentName = filepath.Base(parentDir)
	}
	out := make([]string, 0, len(raw))
	for _, ref := range raw {
		dir, err := ResolveTaskDir(ref, repoRoot)
		if err != nil {
			return nil, fmt.Errorf("依赖任务无法解析: %s（%v）\n  未创建任何任务。", ref, err)
		}
		if parentDir != "" && disk.NormForCompare(dir) == disk.NormForCompare(parentDir) {
			return nil, fmt.Errorf("--depends-on %s 指向父任务自己\n"+
				"  父任务是容器，不依赖自己的子任务。未创建任何任务。", ref)
		}
		name := filepath.Base(dir)
		t, lerr := LoadTask(dir)
		if lerr != nil {
			return nil, fmt.Errorf("依赖任务 %s 的 task.json 读取失败: %w\n  未创建任何任务。", name, lerr)
		}
		if t == nil {
			return nil, fmt.Errorf("依赖任务不存在: %s\n  未创建任何任务。", ref)
		}
		if parentName == "" {
			return nil, fmt.Errorf("--depends-on %s 需要同时给 --parent\n"+
				"  依赖表表达的是**同一父任务下**子任务的先后；没有父任务就没有兄弟。"+
				"无关联的切片各自独立建任务，不要加依赖。未创建任何任务。", name)
		}
		if t.Parent != parentName {
			got := t.Parent
			if got == "" {
				got = "（无父任务）"
			}
			return nil, fmt.Errorf("依赖任务 %s 的父任务是 %s，不是 %s\n"+
				"  同父依赖才能表达先后。先把它挂到 %s：specrune task add-subtask %s %s\n"+
				"  未创建任何任务。", name, got, parentName, parentName, parentName, name)
		}
		out = append(out, name)
	}
	return out, nil
}
