package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSlugifyDeveloperName 锁定开发者名到目录名的转换。
//
// 这个转换的输入是用户手输的名字，可能是任何东西；输出会被直接当作目录名。
// 两边都不能出错：转换失败（空目录名）会让 init 报一个看起来莫名其妙的错，
// 而转换不严（保留 `..` 或路径分隔符）会让文件落到预期之外的位置。
func TestSlugifyDeveloperName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"alice", "alice"},
		{"ALICE", "alice"},
		{"Alice Smith", "alice-smith"},
		{"  spaced  out  ", "spaced-out"},
		{"a.b_c", "a-b-c"},
		{"李四", "李四"},
		{"张三 Zhang San", "张三-zhang-san"},
		// NFKD：预组合字符拆成「基字母 + 组合记号」，而组合记号属于 Mark 类别、
		// 不匹配 Letter，于是落进「非字母数字」那一类。记号在末尾时被 trim 掉，
		// 在中间时变成一个分隔符 —— 后者看着多余，但改它会同时改变所有名字。
		{"José", "jose"},
		{"García", "garci-a"},
		{"José García", "jose-garci-a"},
		{"Ångström", "a-ngstro-m"},
		{"ǅungla", "dz-ungla"},
		// full case mapping：`İ` 拆成 `i` + U+0307，而 simple 映射只给 `i`。
		{"İstanbul", "i-stanbul"},
		// 全标点 / 全空白无法构成目录名，兜底成 "user"。
		{"!!!@@@", "user"},
		{"   ", "user"},
		{"", "user"},
		// 路径分隔符必须被吃掉，不能留下可以上跳的片段。
		{"../../etc", "etc"},
		{"a/b\\c", "a-b-c"},
	}
	for _, c := range cases {
		if got := SlugifyDeveloperName(c.in); got != c.want {
			t.Errorf("SlugifyDeveloperName(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
	// 无论输入如何，结果都不能含有路径分隔符或上跳片段。
	for _, in := range []string{"../x", "a/../b", `..\..\c`, "\\", "/"} {
		got := SlugifyDeveloperName(in)
		if strings.ContainsAny(got, `/\`) || got == "." || got == ".." {
			t.Errorf("SlugifyDeveloperName(%q) = %q 含路径片段", in, got)
		}
	}
}

// TestInitCreatesBootstrapTaskOnFirstRun 锁定首次 init 的引导任务。
func TestInitCreatesBootstrapTaskOnFirstRun(t *testing.T) {
	root := t.TempDir()
	res, err := InitProject(root, InitParams{Developer: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if res.InitTask != BootstrapTaskName {
		t.Fatalf("InitTask = %q, 期望 %q", res.InitTask, BootstrapTaskName)
	}

	taskDir := filepath.Join(root, DirWorkflow, DirTasks, BootstrapTaskName)
	rawTask, err := os.ReadFile(filepath.Join(taskDir, FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	rawPRD, err := os.ReadFile(filepath.Join(taskDir, FilePRD))
	if err != nil {
		t.Fatal(err)
	}

	// 换行与结尾：TS 侧写入者（字面 LF、task.json 无结尾换行）。
	// 与 `specrune task create` 的 CRLF 不同，两条路径对应上游两个不同的写入者。
	for name, b := range map[string][]byte{"task.json": rawTask, "prd.md": rawPRD} {
		if strings.Contains(string(b), "\r") {
			t.Errorf("%s 含 CR（应为纯 LF）", name)
		}
	}
	if strings.HasSuffix(string(rawTask), "\n") {
		t.Error("task.json 结尾不应有换行")
	}

	var task map[string]any
	if err := json.Unmarshal(rawTask, &task); err != nil {
		t.Fatal(err)
	}
	// 规范 24 字段一个都不能少：`字段缺失` 与 `字段为 null` 在读取侧是两回事。
	for _, key := range taskFieldOrder {
		if _, ok := task[key]; !ok {
			t.Errorf("task.json 缺字段 %q", key)
		}
	}
	if n := len(task); n != len(taskFieldOrder) {
		t.Errorf("task.json 有 %d 个字段，期望 %d（规范形状）", n, len(taskFieldOrder))
	}
	checks := map[string]any{
		"id":       BootstrapTaskName,
		"name":     BootstrapTaskName,
		"status":   "in_progress",
		"dev_type": "docs",
		"priority": "P1",
		"creator":  "alice",
		"assignee": "alice",
	}
	for key, want := range checks {
		if got := task[key]; got != want {
			t.Errorf("task.json[%q] = %v, 期望 %v", key, got, want)
		}
	}

	// PRD 必须点名清单项，否则任务归档时无从判断做没做完。
	prd := string(rawPRD)
	for _, want := range []string{"## Status", "- [ ] ", "## Spec files to populate", BootstrapTaskName} {
		if !strings.Contains(prd, want) {
			t.Errorf("prd.md 缺少 %q", want)
		}
	}
	// 本工具没有 Python 运行时，PRD 里出现 `*.py` 指令会把 AI 引向不存在的文件。
	for _, bad := range []string{"task.py", "python3", ".specrune/scripts"} {
		if strings.Contains(prd, bad) {
			t.Errorf("prd.md 含 Python 运行时引用 %q", bad)
		}
	}
}

// TestInitTaskCreationIsIdempotent 锁定「重复 init 不再造任务」。
func TestInitTaskCreationIsIdempotent(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(root, DirWorkflow, DirTasks, BootstrapTaskName)

	// 用户在任务里写了东西，第二次 init 不能把它盖掉。
	prdPath := filepath.Join(taskDir, FilePRD)
	if err := os.WriteFile(prdPath, []byte("user edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if res.InitTask != "" {
		t.Errorf("重复 init 不应创建任务，却报了 %q", res.InitTask)
	}
	got, err := os.ReadFile(prdPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "user edited\n" {
		t.Errorf("重复 init 改写了任务内容: %q", got)
	}
	// 同一开发者重复 init 不该冒出一个 onboarding 任务。
	entries, err := os.ReadDir(filepath.Join(root, DirWorkflow, DirTasks))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), JoinerTaskPrefix) {
			t.Errorf("同一开发者重复 init 创建了 onboarding 任务 %q", e.Name())
		}
	}
}

// TestInitCreatesJoinerTaskWhenDeveloperFileMissing 锁定「新同事 clone 后 init」。
func TestInitCreatesJoinerTaskWhenDeveloperFileMissing(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	// 模拟另一个人 clone：`.specrune/` 在，本机身份文件不在。
	if err := os.Remove(filepath.Join(root, DirWorkflow, FileDeveloper)); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "Bob Lee"})
	if err != nil {
		t.Fatal(err)
	}
	want := JoinerTaskPrefix + "bob-lee"
	if res.InitTask != want {
		t.Fatalf("InitTask = %q, 期望 %q", res.InitTask, want)
	}
	raw, err := os.ReadFile(filepath.Join(root, DirWorkflow, DirTasks, want, FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	var task map[string]any
	if err := json.Unmarshal(raw, &task); err != nil {
		t.Fatal(err)
	}
	if task["assignee"] != "Bob Lee" {
		t.Errorf("assignee = %v, 期望原始拼写 Bob Lee", task["assignee"])
	}
	if !strings.Contains(task["title"].(string), "Bob Lee") {
		t.Errorf("title 应保留原始拼写: %v", task["title"])
	}
}

// TestInitNoBootstrapWhenTasksDirExists 锁定新契约：引导任务只在首次 init 创建。
//
// 核心场景：用户做完并归档引导任务后，tasks 目录只剩 .gitkeep 与 archive/。
// 此后任何一次重跑 init（补平台/重设身份）都不该再冒出一个
// 00-bootstrap-guidelines——旧的「tasks 为空则补」兜底无法区分「中断」与
// 「已归档」，已随 req:scope#what-is-in-scope 的行为修订移除。
func TestInitNoBootstrapWhenTasksDirExists(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	// 模拟归档后的状态：删掉引导任务，只留 .gitkeep 与 archive/（都不是任务）。
	tasksDir := filepath.Join(root, DirWorkflow, DirTasks)
	if err := os.RemoveAll(filepath.Join(tasksDir, BootstrapTaskName)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tasksDir, DirArchive), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if res.InitTask != "" {
		t.Errorf("tasks 目录已存在（即使为空）时重跑 init 不应创建引导任务，却报了 %q", res.InitTask)
	}
	if _, err := os.Stat(filepath.Join(tasksDir, BootstrapTaskName)); !os.IsNotExist(err) {
		t.Error("tasks 目录被清空后重跑 init 仍生成了引导任务")
	}
}

// TestInitJoinerTaskWhenTasksDirEmpty 锁定 joiner 分支不受收窄影响：
// tasks 目录存在且为空 + 本机无 .developer → 加入任务照常创建。
func TestInitJoinerTaskWhenTasksDirEmpty(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	// 模拟「引导任务已归档 + 另一位同事 clone」：tasks 只剩 .gitkeep/archive，
	// 本机身份文件不在。
	tasksDir := filepath.Join(root, DirWorkflow, DirTasks)
	if err := os.RemoveAll(filepath.Join(tasksDir, BootstrapTaskName)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tasksDir, DirArchive), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, DirWorkflow, FileDeveloper)); err != nil {
		t.Fatal(err)
	}

	res, err := InitProject(root, InitParams{Developer: "Bob Lee"})
	if err != nil {
		t.Fatal(err)
	}
	want := JoinerTaskPrefix + "bob-lee"
	if res.InitTask != want {
		t.Fatalf("InitTask = %q, 期望加入任务 %q", res.InitTask, want)
	}
}

// TestBootstrapTaskScopesToProjectType 锁定清单项与 relatedFiles 的类型分派。
func TestBootstrapTaskScopesToProjectType(t *testing.T) {
	cases := []struct {
		name        string
		projectType SpecProjectType
		packages    []InitPackage
		wantItems   []string
		wantFiles   []string
	}{
		{
			name:        "backend",
			projectType: SpecTypeBackend,
			wantItems:   []string{"Fill backend guidelines", removeTemplateItem, "Add code examples"},
			wantFiles:   []string{".specrune/spec/backend/"},
		},
		{
			name:        "frontend",
			projectType: SpecTypeFrontend,
			wantItems:   []string{"Fill frontend guidelines", removeTemplateItem, "Add code examples"},
			wantFiles:   []string{".specrune/spec/frontend/"},
		},
		{
			name:        "fullstack",
			projectType: SpecTypeFullstack,
			wantItems:   []string{"Fill backend guidelines", "Fill frontend guidelines", removeTemplateItem, "Add code examples"},
			wantFiles:   []string{".specrune/spec/backend/", ".specrune/spec/frontend/"},
		},
		{
			name:        "unknown 归一为 fullstack",
			projectType: SpecTypeUnknown,
			wantItems:   []string{"Fill backend guidelines", "Fill frontend guidelines", removeTemplateItem, "Add code examples"},
			wantFiles:   []string{".specrune/spec/backend/", ".specrune/spec/frontend/"},
		},
		{
			name:        "monorepo 逐包一条",
			projectType: SpecTypeFullstack,
			packages: []InitPackage{
				{Name: "@acme/api", Path: "packages/api", Type: SpecTypeBackend},
				{Name: "web", Path: "packages/web", Type: SpecTypeFrontend},
			},
			wantItems: []string{"Fill guidelines for @acme/api", "Fill guidelines for web", removeTemplateItem, "Add code examples"},
			// scope 被剥掉：`@acme/api` 里的斜杠会凭空多出一层目录。
			wantFiles: []string{".specrune/spec/api/", ".specrune/spec/web/"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			items := bootstrapChecklistItems(c.projectType, c.packages)
			if strings.Join(items, "|") != strings.Join(c.wantItems, "|") {
				t.Errorf("清单项 = %v, 期望 %v", items, c.wantItems)
			}
			files := bootstrapRelatedFiles(c.projectType, c.packages)
			if strings.Join(files, "|") != strings.Join(c.wantFiles, "|") {
				t.Errorf("relatedFiles = %v, 期望 %v", files, c.wantFiles)
			}

			// PRD 的清单区块必须与上面的项一一对应——两处不一致时，
			// 使用者会在复选框里看到一条、在任务描述里看到另一条。
			prd := bootstrapPRDContent(c.projectType, c.packages)
			for _, item := range c.wantItems {
				if !strings.Contains(prd, "- [ ] "+item) {
					t.Errorf("prd.md 缺少清单项 %q", item)
				}
			}
			// monorepo 的 PRD 应逐包列出规范目录。
			for _, pkg := range c.packages {
				if !strings.Contains(prd, pkg.Name) {
					t.Errorf("prd.md 未提及包 %q", pkg.Name)
				}
			}
		})
	}
}

// TestBootstrapPRDNamesSkillEntry 锁住「明确给出填写入口」的链路要求：
// 引导任务的 prd 必须指向 specrune-setup 技能这个程序化入口，
// 否则执行任务的 AI 只能靠对话式逐文件问答，容易跑完就归档而规范
// 还是占位（todo #4 的原始症状）。
//
// setup 是 explicit-only 技能：prd 只能请开发者自己显式运行，不能写成
// 执行任务的 AI 直接调用——Claude / Codex 会拒绝自动调用，模型只能干等。
func TestBootstrapPRDNamesSkillEntry(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	prd, err := os.ReadFile(filepath.Join(root, DirWorkflow, DirTasks, BootstrapTaskName, FilePRD))
	if err != nil {
		t.Fatal(err)
	}
	text := string(prd)
	if !strings.Contains(text, "specrune-setup") {
		t.Fatal("引导任务 prd 未指明 specrune-setup 技能入口")
	}
	if !strings.Contains(text, "run it explicitly") {
		t.Error("引导任务 prd 必须请开发者显式运行 specrune-setup（explicit-only 技能不能由 AI 自动调用）")
	}
	if strings.Contains(text, "invoke it and let it drive") {
		t.Error("引导任务 prd 仍在指示 AI 自动调用 specrune-setup")
	}
}

// TestBootstrapPRDInstructsTemplateRemoval 锁住「模板是起点不是清单」的指令链路。
//
// prd 是执行引导任务的 AI 的直接指令。只讲「填」不讲「删」时，无数据库的
// 项目也会被指导填满 database-guidelines.md，而一份描述项目不做之事的规范
// 会被子代理当成项目事实（req:injection-runtime#bootstrap-instruction-contract）。
func TestBootstrapPRDInstructsTemplateRemoval(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	prd, err := os.ReadFile(filepath.Join(root, DirWorkflow, DirTasks, BootstrapTaskName, FilePRD))
	if err != nil {
		t.Fatal(err)
	}
	text := string(prd)
	for _, want := range []string{
		"starting point, not a contract",
		"Delete every template",
		"database-guidelines.md",
		// 删除/改名后必须同步 index.md，否则 Guidelines Index 指向不存在的文件。
		"index.md",
		"- [ ] " + removeTemplateItem,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("prd 缺少去模板指令 %q", want)
		}
	}
}

// TestBootstrapPRDMatchesScaffoldedSpecFiles 锁定 PRD 指向的规范文件真实存在。
//
// 一张指向不存在文件的表格比没有表格更糟：照着做的 AI 会以为规范已经铺好了。
func TestBootstrapPRDMatchesScaffoldedSpecFiles(t *testing.T) {
	for _, tc := range []struct {
		projectType SpecProjectType
		wantDirs    []string
	}{
		{SpecTypeBackend, []string{"backend"}},
		{SpecTypeFrontend, []string{"frontend"}},
		{SpecTypeFullstack, []string{"backend", "frontend"}},
	} {
		root := t.TempDir()
		if _, err := InitProject(root, InitParams{
			Developer:   "alice",
			ProjectType: tc.projectType,
		}); err != nil {
			t.Fatal(err)
		}
		prd, err := os.ReadFile(filepath.Join(root, DirWorkflow, DirTasks, BootstrapTaskName, FilePRD))
		if err != nil {
			t.Fatal(err)
		}
		text := string(prd)

		for _, layer := range tc.wantDirs {
			// 层名是固定的小写单词（backend/frontend），整篇小写比较即可，
			// 无需 strings.Title（Go 1.18 起已废弃）。
			if !strings.Contains(strings.ToLower(text), "### "+strings.ToLower(layer)+" guidelines") {
				continue
			}
			dir := filepath.Join(root, DirWorkflow, DirSpec, layer)
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("PRD 指向的规范目录不存在: %v", err)
			}
			// 表格里列出的每个文件都要在磁盘上。
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == FileRepoIndex {
					continue
				}
				rel := ".specrune/spec/" + layer + "/" + e.Name()
				if !strings.Contains(text, "`"+rel+"`") {
					t.Errorf("%s 类型的 PRD 未列出已铺出的规范文件 %q", tc.projectType, rel)
				}
			}
		}
	}
}
