package cli

// req:task-lifecycle#task-create-slug-required：slug 是必填输入，缺省 Slugify 推导已废除。这里锁两件事：
// 缺 --slug 必须报错且文案引导传 slug；报错发生在任何写入之前，
// 不留下半成品任务目录。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTaskCreateSlugRequired(t *testing.T) {
	app, root, _ := newGapTestApp(t)

	tasksDir := filepath.Join(root, ".specrune", "tasks")
	snapshot := func() map[string]bool {
		t.Helper()
		names := map[string]bool{}
		entries, err := os.ReadDir(tasksDir)
		if err != nil && !os.IsNotExist(err) {
			t.Fatalf("读 tasks 目录: %v", err)
		}
		for _, e := range entries {
			names[e.Name()] = true
		}
		return names
	}
	before := snapshot()

	err := app.cmdTask([]string{"create", "中文标题", "--description", "d", "--no-start"})
	if err == nil {
		t.Fatal("缺 --slug 的 create 必须报错")
	}
	if !strings.Contains(err.Error(), "--slug") {
		t.Fatalf("报错应引导传 --slug，得到: %v", err)
	}

	// 校验在任何写入之前：被拒绝的创建不得新增任务目录。
	// （全量对比而不是数目录数——init 的引导任务也可能落在 tasks/ 下。）
	if after := snapshot(); len(after) != len(before) {
		for name := range after {
			if !before[name] {
				t.Fatalf("被拒绝的创建不应留下任务目录，发现: %s", name)
			}
		}
	}

	// 显式路径不受影响：补上 --slug 应当成功，目录名用今天的日期前缀。
	if err := app.cmdTask([]string{"create", "中文标题", "--slug", "slug-guard", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("显式 --slug 的 create 应成功: %v", err)
	}
	dir := filepath.Join(tasksDir, time.Now().Format("01-02")+"-slug-guard")
	if _, err := os.Stat(filepath.Join(dir, "task.json")); err != nil {
		t.Fatalf("task.json 应存在: %v", err)
	}
}
