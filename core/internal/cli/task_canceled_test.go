package cli

// req:task-lifecycle#task-cancel-and-setmeta 的端到端回归：canceled 状态的三条联动 + set-meta 的参数校验。
//
// 两组断言锁的都是**不报错的出错方式**。canceled 这边：状态写了而指针没清
// （会话继续往已放弃的任务注入上下文）、归档把它覆写成 completed（取消这件事
// 从此不可追溯）、MY TASKS 仍把它当在手工作。set-meta 这边：缺值与 K=V 键名
// 静默落盘再打印成功（2026-10-05 实录）。它们都不会抛异常。

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/specrune"
)

// TestTaskSetStatusCanceledUnbindsWithoutCompleting：canceled 是独立状态——
// 解绑会话（不再是在手工作），但不写完成日期（没做完）。
func TestTaskSetStatusCanceledUnbindsWithoutCompleting(t *testing.T) {
	app, root, dir, _ := newStatusTestTask(t, "cnl")
	startForSession(t, app, "cnl", "ws-c")

	if err := app.cmdTask([]string{"set-status", "cnl", "canceled", "--note", "改用别的方案了"}); err != nil {
		t.Fatalf("set-status canceled: %v", err)
	}

	data := readTaskJSON(t, dir)
	if data["status"] != specrune.StatusCanceled {
		t.Errorf("status = %v, want canceled", data["status"])
	}
	// 没做完就不该有完成日期——否则 list 里会显示「已放弃、完成日期已填」。
	if data["completedAt"] != nil {
		t.Errorf("canceled 不应写 completedAt，实际 %v", data["completedAt"])
	}
	notes, _ := data["notes"].(string)
	if want := "- [" + time.Now().Format("2006-01-02") + "] 改用别的方案了"; !strings.Contains(notes, want) {
		t.Errorf("notes 缺取消原因 %q，实际: %q", want, notes)
	}

	// 解绑是这条状态最要害的联动：不解除的话会话会继续注入一个已放弃的任务。
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("canceled 后仍残留会话指针: %v", got)
	}
	if active := specrune.ResolveActiveTask(root, "ws-c"); active.TaskRef != "" {
		t.Errorf("原会话仍解析到活跃任务: %+v", active)
	}
}

// TestTaskArchivePreservesCanceled：归档不得抹掉取消态。归档是这条信息
// 唯一该被长期保留的时刻，覆盖成 completed 等于销毁它。
func TestTaskArchivePreservesCanceled(t *testing.T) {
	app, root, dir, _ := newStatusTestTask(t, "arc")
	startForSession(t, app, "arc", "ws-x")

	if err := app.cmdTask([]string{"set-status", "arc", "canceled"}); err != nil {
		t.Fatalf("set-status canceled: %v", err)
	}
	if err := app.cmdTask([]string{"archive", "arc", "--skip-branch-validation", "--no-commit"}); err != nil {
		t.Fatalf("archive: %v", err)
	}

	archived := readTaskJSON(t, specrune.ArchiveDestinationFor(dir))
	if archived["status"] != specrune.StatusCanceled {
		t.Errorf("归档后 status = %v, want canceled（归档不得覆盖已终止状态）", archived["status"])
	}
	if archived["completedAt"] != nil {
		t.Errorf("归档 canceled 不应写 completedAt，实际 %v", archived["completedAt"])
	}
	// 归档本身要清指针（与既有行为一致，与状态无关）。
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("归档后仍残留会话指针: %v", got)
	}
}

// TestTaskArchiveStillCompletesActiveTasks：回归护栏。归档对**活跃态**任务
// 仍要写 completed——否则进行中的任务会以 planning 状态从 list 里消失。
func TestTaskArchiveStillCompletesActiveTasks(t *testing.T) {
	today := time.Now().Format("2006-01-02")

	for _, slug := range []string{"pln", "prg"} {
		t.Run(slug, func(t *testing.T) {
			app, _, dir, _ := newStatusTestTask(t, slug)
			status := "planning"
			if slug == "prg" {
				status = "in_progress"
			}
			if err := app.cmdTask([]string{"set-status", slug, status}); err != nil {
				t.Fatalf("set-status %s: %v", status, err)
			}
			if err := app.cmdTask([]string{"archive", slug, "--skip-branch-validation", "--no-commit"}); err != nil {
				t.Fatalf("archive: %v", err)
			}
			archived := readTaskJSON(t, specrune.ArchiveDestinationFor(dir))
			if archived["status"] != specrune.StatusCompleted {
				t.Errorf("归档 %s 后 status = %v, want completed", status, archived["status"])
			}
			if archived["completedAt"] != today {
				t.Errorf("归档 %s 后 completedAt = %v, want %s", status, archived["completedAt"], today)
			}
		})
	}
}

// TestMyTasksExcludesCanceledAndCompleted：MY TASKS 是注入给 agent 的在手工作。
// req:task-lifecycle#task-cancel-and-setmeta 之前只滤 done，completed 一直混在里面，本任务一并修掉。
// task list 不过滤——用户仍需要看到待归档的取消任务。
func TestMyTasksExcludesCanceledAndCompleted(t *testing.T) {
	app, root, _, _ := newStatusTestTask(t, "mine")

	for _, c := range []struct{ slug, status string }{
		{"live", "in_progress"},
		{"cnled", "canceled"},
		{"fin", "completed"},
	} {
		if err := app.cmdTask([]string{"create", "在办", "--slug", c.slug, "--description", "d", "--no-start"}); err != nil {
			t.Fatalf("create %s: %v", c.slug, err)
		}
		if err := app.cmdTask([]string{"set-status", c.slug, c.status}); err != nil {
			t.Fatalf("set-status %s %s: %v", c.slug, c.status, err)
		}
	}

	ctx, err := specrune.BuildSessionContext(root, "", specrune.SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	var mineDirs []string
	for _, m := range ctx.MyTasks {
		mineDirs = append(mineDirs, m.Dir)
	}
	for _, want := range []string{"live"} {
		found := false
		for _, d := range mineDirs {
			if strings.Contains(d, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("MY TASKS 应含在办任务 %q，实际: %v", want, mineDirs)
		}
	}
	for _, unwanted := range []string{"cnled", "fin"} {
		for _, d := range mineDirs {
			if strings.Contains(d, unwanted) {
				t.Errorf("MY TASKS 不应含 %q（已取消/已完成都不是在手工作），实际: %v", unwanted, mineDirs)
			}
		}
	}

	// task list 仍要能看到未归档的取消任务，否则用户无从归档。
	out := app.Stdout.(*strings.Builder)
	out.Reset()
	if err := app.cmdTask([]string{"list"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(out.String(), "cnled") {
		t.Errorf("task list 应仍列出未归档的 canceled 任务:\n%s", out.String())
	}
	// --status 过滤是纯字符串比对，加进词表即可用（无需额外改动）。
	out.Reset()
	if err := app.cmdTask([]string{"list", "--status", "canceled"}); err != nil {
		t.Fatalf("list --status canceled: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "cnled") || strings.Contains(got, "live") {
		t.Errorf("--status canceled 筛选有误:\n%s", got)
	}
}

// TestSetMetaRejectsAmbiguousForms：set-meta 的两条误用都必须以用法错误
// （退出码 2）报出，且不碰盘。当前实现缺值静默写入空串、K=V 键名原样落盘，
// 两者都还打印「✓ 成功」。
func TestSetMetaRejectsAmbiguousForms(t *testing.T) {
	app, root, dir, _ := newStatusTestTask(t, "meta")

	for _, args := range [][]string{
		{"set-meta", "meta", "probe_key"},        // 缺值
		{"set-meta", "meta", "probe_key", ""},    // 空值
		{"set-meta", "meta", "probe_key", "   "}, // 纯空白值
		{"set-meta", "meta", "probe_key=probe"},  // 2026-10-05 实录：K=V 键名
		{"set-meta", "meta", "k=v", "值"},         // 键名含 = 且给了值
		{"set-meta", "meta", "   ", "值"},         // 纯空白键名
	} {
		err := app.cmdTask(args)
		var ue *UsageError
		if !errors.As(err, &ue) {
			t.Errorf("%v 应返回 UsageError，得到: %v", args, err)
			continue
		}
		// req:cli-contract#cli-discovery-contract：一次报错即可自我纠错——必须说清键与值是两个独立参数，
		// 并点明 K=V 是 create 的形态（这正是用户踩的那一步）。
		if !strings.Contains(ue.Msg, "<键> <值>") {
			t.Errorf("%v 报错未给出参数形态: %s", args, ue.Msg)
		}
		if !strings.Contains(ue.Msg, "task create --meta") {
			t.Errorf("%v 报错未点明 K=V 是 create 的形态: %s", args, ue.Msg)
		}
		if code := app.Run(append([]string{"task"}, args...)); code != 2 {
			t.Errorf("%v 退出码 = %d, want 2", args, code)
		}
	}

	// 被拒的调用不许碰盘：meta 必须还是空的。
	data := readTaskJSON(t, dir)
	meta, _ := data["meta"].(map[string]any)
	if len(meta) != 0 {
		t.Errorf("被拒的调用写进了 meta: %v", meta)
	}
	_ = root
}

func TestSetMetaWritesKeyAndValue(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "okmeta")

	if err := app.cmdTask([]string{"set-meta", "okmeta", "owner", "@alice"}); err != nil {
		t.Fatalf("set-meta: %v", err)
	}
	data := readTaskJSON(t, dir)
	meta, _ := data["meta"].(map[string]any)
	if meta["owner"] != "@alice" {
		t.Errorf("meta.owner = %v, want @alice", meta["owner"])
	}

	// 值里带 = 是合法的——只有键名不许带。
	if err := app.cmdTask([]string{"set-meta", "okmeta", "query", "a=1&b=2"}); err != nil {
		t.Fatalf("值含 = 应被接受: %v", err)
	}
	data = readTaskJSON(t, dir)
	meta, _ = data["meta"].(map[string]any)
	if meta["query"] != "a=1&b=2" {
		t.Errorf("meta.query = %v, want a=1&b=2", meta["query"])
	}

	// JSON 形态读回，确认落盘结构正确。
	raw, err := os.ReadFile(filepath.Join(dir, "task.json"))
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("解析 task.json: %v", err)
	}
	if len(back["meta"].(map[string]any)) != 2 {
		t.Errorf("meta 应有 2 项，实际: %v", back["meta"])
	}
}

// TestSetMetaUsageBeatsEnvironmentError：用法错误必须以退出码 2 报出，
// 不能先被「这里不是 SpecRune 项目」的环境错误抢答——agent 靠一次报错
// 自我纠错（req:cli-contract#cli-discovery-contract）。与 taskSetStatus 是同一条纪律。
//
// 四条形态都要覆盖，缺一不可：**只**测缺引用的话，键值校验被留在
// requireRepo 之后照样全绿——那正是本任务改之前的样子（req:task-lifecycle#cancel-contract）。
func TestSetMetaUsageBeatsEnvironmentError(t *testing.T) {
	app := newHelpApp(t) // Cwd 是无 .specrune 的临时目录

	for _, args := range [][]string{
		{"set-meta"},                     // 缺引用
		{"set-meta", "some-task"},        // 缺键
		{"set-meta", "some-task", "k"},   // 缺值
		{"set-meta", "some-task", "k=v"}, // K=V 键名
	} {
		err := app.cmdTask(args)
		var ue *UsageError
		if !errors.As(err, &ue) {
			t.Errorf("%v 应返回 UsageError，得到: %v", args, err)
			continue
		}
		if !strings.Contains(ue.Msg, "<键> <值>") {
			t.Errorf("%v 报错未给出参数形态: %s", args, ue.Msg)
		}
		if code := app.Run(append([]string{"task"}, args...)); code != 2 {
			t.Errorf("%v 退出码 = %d, want 2", args, code)
		}
	}
}
