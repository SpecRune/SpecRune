package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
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

// TestInitCreatesNoTaskOnFirstRun 锁定首次 init 不再生成引导任务。
func TestInitCreatesNoTaskOnFirstRun(t *testing.T) {
	root := t.TempDir()
	res, err := InitProject(root, InitParams{Developer: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if res.InitTask != "" {
		t.Fatalf("首次 init 不应创建任务，却报了 %q", res.InitTask)
	}
	tasksDir := filepath.Join(root, disk.DirWorkflow, disk.DirTasks)
	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != disk.DirArchive {
			t.Errorf("首次 init 的任务目录不应有任务，却发现 %q", e.Name())
		}
	}
}

// TestInitTaskCreationIsIdempotent 锁定「重复 init 不再造任务、不覆盖已有内容」。
func TestInitTaskCreationIsIdempotent(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}

	// 用户在任务目录里放了自己的东西，第二次 init 不能把它盖掉。
	taskDir := filepath.Join(root, disk.DirWorkflow, disk.DirTasks, "01-user-task")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	prdPath := filepath.Join(taskDir, disk.FilePRD)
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
		t.Errorf("重复 init 改写了用户任务内容: %q", got)
	}
	// 同一开发者重复 init 不该冒出一个 onboarding 任务。
	entries, err := os.ReadDir(filepath.Join(root, disk.DirWorkflow, disk.DirTasks))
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
	if err := os.Remove(filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper)); err != nil {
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
	taskDir := filepath.Join(root, disk.DirWorkflow, disk.DirTasks, want)
	rawTask, err := os.ReadFile(filepath.Join(taskDir, disk.FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	rawPRD, err := os.ReadFile(filepath.Join(taskDir, disk.FilePRD))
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
	for _, key := range disk.TaskFieldOrder {
		if _, ok := task[key]; !ok {
			t.Errorf("task.json 缺字段 %q", key)
		}
	}
	if n := len(task); n != len(disk.TaskFieldOrder) {
		t.Errorf("task.json 有 %d 个字段，期望 %d（规范形状）", n, len(disk.TaskFieldOrder))
	}
	if task["assignee"] != "Bob Lee" {
		t.Errorf("assignee = %v, 期望原始拼写 Bob Lee", task["assignee"])
	}
	if !strings.Contains(task["title"].(string), "Bob Lee") {
		t.Errorf("title 应保留原始拼写: %v", task["title"])
	}
	for _, token := range []string{"## Suggested opening line", "specrune task archive " + want} {
		if !strings.Contains(string(rawPRD), token) {
			t.Errorf("prd.md 缺少 %q", token)
		}
	}
}

// TestInitJoinerTaskWhenTasksDirEmpty 锁定 joiner 分支：tasks 目录存在且为空 +
// 本机无 .developer → 加入任务照常创建。
func TestInitJoinerTaskWhenTasksDirEmpty(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	// 模拟另一位同事 clone：tasks 只剩 .gitkeep/archive，本机身份文件不在。
	tasksDir := filepath.Join(root, disk.DirWorkflow, disk.DirTasks)
	if err := os.MkdirAll(filepath.Join(tasksDir, disk.DirArchive), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper)); err != nil {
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
