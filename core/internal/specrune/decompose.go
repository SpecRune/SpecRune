package specrune

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 本文件承载「复杂任务拆分机制」的判据与查询（req:task-decomposition#task-decomposition-keys）：
//
//	TaskComplexity  数 PRD 的结构化信号，判定是否超阈值
//	DepSatisfied    依赖满足的判据（终态即满足，canceled 不算）
//	NextSubtasks    当前可开工的子任务
//
// 判据只有一个来源：`task start` 的闸门与 `task validate` 的条款都读这里的函数，
// 引导面（brainstorm skill / workflow 模板）照同一套阈值写，不许各算一遍。

// 复杂度阈值缺省值。写死在这里，可被 `task.json.meta.decompose_threshold`（形如 `5/3`）覆盖。
const (
	DefaultAcceptanceThreshold  = 5
	DefaultDeliverableThreshold = 3
	decomposeThresholdMetaKey   = "decompose_threshold"
	deliverableHeadingZH        = "交付物"
	deliverableHeadingEN        = "Deliverables"
)

// Complexity 是一次复杂度判定的结果。
//
// 字段名与设计稿一致（Acceptance / Deliverables / ThresholdAcc / ThresholdDel），
// Over 是唯一的结论位，Reasons 是给人读的「哪个信号超了多少」。
type Complexity struct {
	Acceptance   int
	Deliverables int
	ThresholdAcc int
	ThresholdDel int
	Over         bool
	Reasons      []string
}

// TaskComplexity 解析任务目录的 prd.md，数结构化信号并判定是否超阈值。
//
// 只数结构，不数语义：`## 验收标准` / `## Acceptance Criteria` 下的 checkbox 行数与
// `## 交付物` / `## Deliverables` 下的列表行数。这才是 agent 无法用「写长一点」绕开、
// 也不用读正文就能复算的信号。
//
// 解析失败一律计 0、不报错：PRD 的章节格式是自由的（老仓库里什么写法都有），
// 闸门不能因为它不够规整就误拦。错过的一道闸由 `decompose_reason` 层兜住。
func TaskComplexity(prdPath string) Complexity {
	raw, err := os.ReadFile(prdPath)
	if err != nil {
		return Complexity{ThresholdAcc: DefaultAcceptanceThreshold, ThresholdDel: DefaultDeliverableThreshold}
	}
	return complexityOfText(string(raw))
}

// complexityOfText 是 TaskComplexity 的纯文本入口：在线模式下正文来自缓存，
// 闸门要能在没有 prd.md 的仓库里跑同一套计数。
func complexityOfText(text string) Complexity {
	c := Complexity{ThresholdAcc: DefaultAcceptanceThreshold, ThresholdDel: DefaultDeliverableThreshold}
	c.Acceptance = countAcceptanceCriteria(text)
	c.Deliverables = countDeliverables(scanMarkdownSections(text))
	return c
}

// applyThreshold 套用在 TaskComplexity 之上：给定阈值的来源（task.json 的 meta）后
// 重算 Over 与 Reasons。闸门与 validate 都从这一步取结论，避免两处各写一遍比较。
func (c Complexity) applyThreshold(threshold string) Complexity {
	acc, del, ok := ParseDecomposeThreshold(threshold)
	if ok {
		c.ThresholdAcc, c.ThresholdDel = acc, del
	}
	c.Over = false
	c.Reasons = nil
	if c.Acceptance > c.ThresholdAcc {
		c.Over = true
		c.Reasons = append(c.Reasons,
			fmt.Sprintf("验收标准 %d 条（阈值 %d）", c.Acceptance, c.ThresholdAcc))
	}
	if c.Deliverables > c.ThresholdDel {
		c.Over = true
		c.Reasons = append(c.Reasons,
			fmt.Sprintf("交付物 %d 个（阈值 %d）", c.Deliverables, c.ThresholdDel))
	}
	return c
}

// TaskComplexityFor 读任务的 prd.md 并按任务的 meta.decompose_threshold 判定。
//
// meta 里没有这个键就按缺省阈值算；值写坏了同样退回缺省（同一纪律：闸门不因为
// 元数据格式错误就卡死整个流程）。
func TaskComplexityFor(t *TaskInfo) Complexity {
	c := TaskComplexity(t.PRDPath())
	// 在线模式没有 prd.md：正文缓存的 prd 分节是唯一可数的地方。缓存缺失就计 0
	// （与解析失败同纪律：闸门不因为读不到就误拦）。模式参与判定：本地模式
	// 不读缓存（残留缓存不得污染计数），在线模式优先缓存（残留 md 不得压过权威）。
	if root := FindRepoRoot(t.Directory); root != "" && IsOnlineTracker(root) {
		if taskHasTrackerIssue(t) {
			// 已关联 issue 的任务：残留 md 不得参与计数，缓存缺失就是 0。
			c = Complexity{}
			if cached, ok := TaskCachedBody(root, t); ok {
				if section, ok := DocSection(cached.Body, DocPRD); ok {
					c = complexityOfText(section)
				}
			}
		} else if cached, ok := ReadCachedBody(root, t.DirName); ok {
			// 切到在线模式但还没关联 issue 的老任务：仍以本地 md 为正文。
			if section, ok := DocSection(cached.Body, DocPRD); ok {
				c = complexityOfText(section)
			}
		}
	}
	return c.applyThreshold(str(t.Meta()[decomposeThresholdMetaKey]))
}

// ParseDecomposeThreshold 解析 `5/3` 形态的阈值（验收/交付物）。两份都必须是非负整数。
//
// 用 `math.MaxInt` 表达「热关闭」：设计稿的回滚路径是「把阈值调到不可能触发」，
// 允许写一个很大的数比另加一个开关便宜。
func ParseDecomposeThreshold(raw string) (acc, del int, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0, false
	}
	left, right, found := strings.Cut(raw, "/")
	if !found {
		return 0, 0, false
	}
	a, okA := parseNonNegativeInt(left)
	d, okD := parseNonNegativeInt(right)
	if !okA || !okD {
		return 0, 0, false
	}
	return a, d, true
}

func parseNonNegativeInt(s string) (int, bool) {
	s = strings.TrimSpace(s)
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > math.MaxInt32 {
		return 0, false
	}
	return n, true
}

// 交付物沿用首个匹配章节的列表行数，普通列表也算。
func countDeliverables(sections []markdownSection) int {
	for _, sec := range sections {
		if !headingMatchesAny(sec.Heading, []string{deliverableHeadingZH, deliverableHeadingEN}) {
			continue
		}
		n := 0
		for line := range strings.SplitSeq(sec.Body, "\n") {
			if isDeliverableLine(line) {
				n++
			}
		}
		return n
	}
	return 0
}

var orderedItemRe = regexp.MustCompile(`^\d+[.)]\s+`)

func isDeliverableLine(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
		return true
	}
	return orderedItemRe.MatchString(trimmed)
}

// 依赖判据（req:task-decomposition#dep-satisfied）

// DepSatisfied 报告依赖 ref 是否已满足：满足 ⇔ 它处于 IsTerminalStatus。
//
// `canceled` 不满足——放弃的切片不算做完，后继任务依赖它时应当被人看见并重新
// 判定，而不是自动放行。这与 ChildrenProgress 把已归档 canceled 计为完成是
// **两条不同的谓词**（一个答「能不能往下做」，一个答「进度条显示多少」）。
//
// 依赖指向的任务在活跃树里找不到时按**未满足**处理：它可能已归档（那就读归档那边）。
// 归档任务里也找不到 = 悬空，未满足是唯一安全的方向。
func DepSatisfied(root, ref string) bool {
	if strings.TrimSpace(ref) == "" {
		return true
	}
	lookup := dependencyLookup{root: root}
	t, _, err := lookup.read(ref)
	return err == nil && t != nil && IsTerminalStatus(t.Status)
}

// 只在活跃目录已移走时查归档。一次取活共用目录索引，不为每条边解析全部历史任务。
// 先按实际目录项判重，再读命中的记录，避免坏记录在列表中过滤掉后留下一个假唯一项。
type dependencyLookup struct {
	root              string
	archives          map[string]string
	archiveErr        error
	validatingArchive bool
}

func indexArchivedDependencies(root string) (map[string]string, error) {
	dir := ArchiveDir(root)
	paths := map[string]string{}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return paths, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("请核对归档目录 %s", dir)
	}
	months, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, month := range months {
		if month.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("归档月份 %s 是链接，无法核实唯一性", month.Name())
		}
		if !month.IsDir() {
			continue
		}
		folder := filepath.Join(dir, month.Name())
		entries, err := os.ReadDir(folder)
		if err != nil {
			return nil, err
		}
		_, monthErr := time.Parse("2006-01", month.Name())
		for _, entry := range entries {
			name := entry.Name()
			if _, duplicate := paths[name]; duplicate || !entry.IsDir() || monthErr != nil {
				paths[name] = ""
				continue
			}
			paths[name] = filepath.Join(folder, name)
		}
	}
	return paths, nil
}

func (l *dependencyLookup) read(name string) (task *TaskInfo, archived bool, err error) {
	if !filepath.IsLocal(name) || strings.ContainsAny(name, `/\`) || name == "." || name == DirArchive {
		return nil, false, fmt.Errorf("请填写完整的兄弟任务目录名")
	}
	dir := filepath.Join(TasksDir(l.root), name)
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		if l.archives == nil && l.archiveErr == nil {
			l.archives, l.archiveErr = indexArchivedDependencies(l.root)
		}
		if l.archiveErr != nil {
			return nil, false, l.archiveErr
		}
		var found bool
		dir, found = l.archives[name]
		if !found {
			return nil, false, nil
		}
		if dir == "" {
			return nil, false, fmt.Errorf("归档目录异常或重名，请核对归档记录")
		}
		archived = true
	} else if err != nil {
		return nil, false, err
	} else if !info.IsDir() {
		return nil, false, fmt.Errorf("活跃任务目录异常，请核对目录")
	}
	path := filepath.Join(dir, FileTaskJSON)
	if fi, err := os.Lstat(path); err != nil {
		return nil, false, err
	} else if !fi.Mode().IsRegular() {
		return nil, false, fmt.Errorf("请核对 %s，要求普通文件", path)
	}
	if !archived && !l.validatingArchive {
		t, err := LoadTask(dir)
		return t, false, err
	}
	t, err := readDependencyRecord(dir, l.validatingArchive)
	return t, archived, err
}

func readDependencyRecord(dir string, strictLists bool) (*TaskInfo, error) {
	raw, err := os.ReadFile(filepath.Join(dir, FileTaskJSON))
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := jsonv2.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("归档 task.json 读取失败：%w", err)
	}
	if strictLists {
		for _, key := range []string{"children", "depends_on"} {
			if _, exists := data[key]; !exists {
				continue
			}
			list, ok := data[key].([]any)
			if !ok {
				return nil, fmt.Errorf("%s 应为任务目录名列表", key)
			}
			for _, item := range list {
				if strings.TrimSpace(str(item)) == "" {
					return nil, fmt.Errorf("%s 含无效任务目录名", key)
				}
			}
		}
	}
	return &TaskInfo{
		DirName: filepath.Base(dir), Directory: dir, Parent: str(data["parent"]),
		Status: str(data["status"]), Children: toStringSlice(data["children"]),
	}, nil
}

// task next（req:task-decomposition#task-next-contract）

// NextReady 是一条「可开工」记录。
type NextReady struct {
	Ref    string `json:"ref"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// NextBlocked 是一条「还不能开工」记录：被哪些依赖挡住了。
type NextBlocked struct {
	Ref       string   `json:"ref"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	WaitingOn []string `json:"waitingOn"`
}

// NextResult 是 `task next` 的完整结果。字段顺序即 --json 输出顺序。
type NextResult struct {
	Parent   string        `json:"parent"`
	Ready    []NextReady   `json:"ready"`
	Blocked  []NextBlocked `json:"blocked"`
	Warnings []string      `json:"warnings"`
}

// NextSubtasks 列出父任务下当前可开工的子任务。
//
// 可开工 ⇔ IsActiveTask(status) ∧ depends_on 全部 DepSatisfied。
// 输出按 children 顺序稳定排序——`task next` 会成为 agent 循环的取活入口，
// 顺序抖动会让「同一次输入两次查询得到不同第一个」变成不可复现的行为。
//
// 脏数据（依赖指向不存在的任务、依赖跨父）**忽略该依赖并告警**，不让 agent
// 卡死在一条只有 validate 能看见的坏记录上：`task next` 是纯读命令，它的职责
// 是让循环转起来；硬报留给 `task validate`（req:task-decomposition#task-depends-on-contract）。
func NextSubtasks(root, parentRef string) (*NextResult, error) {
	parentDir, err := ResolveTaskDir(parentRef, root)
	if err != nil {
		return nil, err
	}
	parent, err := LoadTask(parentDir)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, fmt.Errorf("找不到父任务: %s", parentRef)
	}

	res := &NextResult{
		Parent:   parent.DirName,
		Ready:    []NextReady{},
		Blocked:  []NextBlocked{},
		Warnings: []string{},
	}

	lookup := dependencyLookup{root: root}
	siblings := map[string]*TaskInfo{}
	var active []*TaskInfo
	for _, name := range parent.Children {
		t, archived := lookup.sibling(res, "子任务", name)
		siblings[name] = t
		if t != nil && !archived && IsActiveTask(t.Status) {
			active = append(active, t)
		}
	}

	// 父任务已终结时没有「可开工」这回事：它的全部子任务都失去了推进者。
	parentClosed := !IsActiveTask(parent.Status)

	for _, t := range active {
		waiting := []string{}
		for _, dep := range t.DependsOn {
			target, listed := siblings[dep]
			if !listed {
				target, _ = lookup.sibling(res, t.DirName+" 的依赖", dep)
				if target != nil {
					res.Warnings = append(res.Warnings, fmt.Sprintf("%s 的依赖 %s 未列入父任务，请核对子任务列表", t.DirName, dep))
				}
				siblings[dep] = target
			}
			if target != nil && !IsTerminalStatus(target.Status) {
				waiting = append(waiting, dep)
			}
		}
		entry := NextReady{Ref: t.DirName, Title: t.Title, Status: t.Status}
		if len(waiting) > 0 || parentClosed {
			res.Blocked = append(res.Blocked, NextBlocked{
				Ref: entry.Ref, Title: entry.Title, Status: entry.Status, WaitingOn: waiting,
			})
			continue
		}
		res.Ready = append(res.Ready, entry)
	}

	if parentClosed {
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("父任务 %s 已是 %s，没有可开工的子任务", parent.DirName, parent.Status))
	}
	return res, nil
}

func (l *dependencyLookup) sibling(res *NextResult, label, name string) (*TaskInfo, bool) {
	t, archived, err := l.read(name)
	switch {
	case err != nil:
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s 读取失败，已跳过（%v）", label, name, err))
	case t == nil:
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s 不存在，请核对任务目录", label, name))
	case t.Parent != res.Parent:
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s 属于父任务 %s，不是 %s 的兄弟，已跳过",
			label, name, firstNonEmpty(t.Parent, "（无父任务）"), res.Parent))
	default:
		if archived && !IsTerminalStatus(t.Status) {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s %s 已归档但未完成，请核对归档状态", label, name))
		}
		return t, archived
	}
	return nil, false
}

// 循环检测（req:task-decomposition#task-depends-on-contract）

// FindDependencyCycle 在给定邻接表里找一条环，返回环路径（首尾同名，如
// `[a b a]`）。没有环时返回 nil。
//
// 邻接表由 validate 从活跃任务构造，只含存在且同父的边：悬空与跨父的边各有
// 自己的条款，混进来只会让环路径里出现不存在的节点。
func FindDependencyCycle(adj map[string][]string) []string {
	// 节点顺序固定，输出才可复现：同一张图两次 validate 报的环必须一样。
	nodes := make([]string, 0, len(adj))
	for n := range adj {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)

	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var stack []string

	var visit func(string) []string
	visit = func(n string) []string {
		color[n] = gray
		stack = append(stack, n)
		for _, next := range adj[n] {
			switch color[next] {
			case gray:
				for i, s := range stack {
					if s == next {
						cycle := append(append([]string{}, stack[i:]...), next)
						return cycle
					}
				}
			case white:
				if cycle := visit(next); cycle != nil {
					return cycle
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		return nil
	}

	for _, n := range nodes {
		if color[n] == white {
			if cycle := visit(n); cycle != nil {
				return cycle
			}
		}
	}
	return nil
}
