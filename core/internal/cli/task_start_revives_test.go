package cli

// `task start` 捡回 canceled 任务的端到端回归（req:task-workflow#task-start-revives-canceled）。
//
// req:task-workflow#task-start-revives-canceled 要消除的症状是「捡回一个被放弃的任务要两条命令的特定组合，而那个组合没人
// 记得住」。因此这里的断言不是「状态翻过来了」，而是那条自然路径
// `start → 干活 → finish` 全程畅通。
//
// 三个状态分支是同一处的同族形态（planning / canceled / completed），只测一条时
// 漏改的那条必然绿——所以逐条列全：翻、留痕、不翻。

import (
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// reviveNoteLine 是捡回时自动追加的那一行（req:task-workflow#task-start-revives-canceled R2）。
func reviveNoteLine() string {
	return "- [" + specrune.Today() + "] 从 canceled 捡回"
}

// cancelTask 把任务置为 canceled 并预置一条手写备注。
//
// 手写内容**末行不带换行**：appendNote 靠补分隔换行来追加，预置成带换行会让
// 「逐字节保留」这条断言看不出问题。
func cancelTask(t *testing.T, app *App, slug, dir, key, handwritten string) {
	t.Helper()
	startForSession(t, app, slug, key)
	if err := app.cmdTask([]string{"set-status", slug, "canceled", "--note", "方案作废"}); err != nil {
		t.Fatalf("set-status canceled: %v", err)
	}
	data := readTaskJSON(t, dir)
	data["notes"] = handwritten
	if err := specrune.WriteTaskJSON(filepath.Join(dir, "task.json"), data); err != nil {
		t.Fatalf("预置手写 notes: %v", err)
	}
}

// TestStartRevivesCanceledInOneCommand：AC1 + AC2 + R1/R2。
//
// 一条命令完成三件事：翻状态、绑指针、MY TASKS 重新出现。notes 逐字节保留旧
// 内容并追加捡回记录——留痕是这一版与「只翻状态」的分界，丢了它等于覆盖掉 req:task-lifecycle#task-cancel-and-setmeta
// 立 canceled 时要保的那条历史。
func TestStartRevivesCanceledInOneCommand(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "revive")
	const handwritten = "- [2026-01-01] 手写的旧备注，末行故意不带换行"
	cancelTask(t, app, "revive", dir, "ws-revive", handwritten)

	// canceled 会清指针，所以 start 之前确实无绑定——否则这条断言是恒真的。
	if got := sessionFiles(t, app.Cwd); len(got) != 0 {
		t.Fatalf("前提不成立：canceled 后仍有会话指针 %v", got)
	}

	if err := app.cmdTask([]string{"start", "revive", "--context-key", "ws-revive", "--allow-empty-context"}); err != nil {
		t.Fatalf("start 捡回: %v", err)
	}

	if got := readTaskJSON(t, dir)["status"]; got != specrune.StatusInProgress {
		t.Errorf("start 后 status = %v, want in_progress", got)
	}
	if got := sessionFiles(t, app.Cwd); len(got) != 1 {
		t.Errorf("start 捡回后应恰有 1 个会话指针，实际: %v", got)
	}
	want := handwritten + "\n" + reviveNoteLine()
	if got := readTaskJSON(t, dir)["notes"]; got != want {
		t.Errorf("notes = %q, want %q", got, want)
	}
	// canceled 归档保持原状态（req:task-lifecycle#task-cancel-and-setmeta）——它已被翻成 in_progress，归档会写成 completed。
	// 反过来验：捡回后 completedAt 仍是空，没有把「做完的那天」凭空写上。
	if got := readTaskJSON(t, dir)["completedAt"]; got != nil {
		t.Errorf("捡回不该填 completedAt，实际 %v", got)
	}
}

// TestStartOnCanceledThenFinishIsOpen：AC4 —— 本节要消除的那个症状。
//
// req:task-workflow#task-start-revives-canceled 之前这条路径被 FinishTask 挡死，所以「状态翻过来了」并不够：必须有一条
// 用例真的把 finish 跑通，否则守卫一旦回到「拒绝一切」也照样绿。
func TestStartOnCanceledThenFinishIsOpen(t *testing.T) {
	app, _, dir, _ := newStatusTestTask(t, "open")
	cancelTask(t, app, "open", dir, "ws-open", "")

	if err := app.cmdTask([]string{"start", "open", "--context-key", "ws-open", "--allow-empty-context"}); err != nil {
		t.Fatalf("start 捡回: %v", err)
	}
	if err := app.cmdTask([]string{"finish", "--context-key", "ws-open"}); err != nil {
		t.Fatalf("捡回后 finish 应畅通: %v", err)
	}
	if got := readTaskJSON(t, dir)["status"]; got != specrune.StatusCompleted {
		t.Errorf("finish 后 status = %v, want completed", got)
	}
}

// TestStartOnCanceledPromptsForProgress：AC3 + R3。
//
// 提示不是锦上添花：Phase 内进度这一层没有任何字段可读（仓库里不存在 resume /
// lastStep 一类键），面包屑说的只是 Phase 起点。少了这句，捡回就是静默从起点
// 重走——能走，但走错。
func TestStartOnCanceledPromptsForProgress(t *testing.T) {
	app, _, dir, out := newStatusTestTask(t, "prompt")
	cancelTask(t, app, "prompt", dir, "ws-prompt", "")

	out.Reset()
	if err := app.cmdTask([]string{"start", "prompt", "--context-key", "ws-prompt", "--allow-empty-context"}); err != nil {
		t.Fatalf("start 捡回: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "--note") {
		t.Errorf("捡回提示未要求用 --note 说明进度:\n%s", got)
	}
	// 来源状态必须如实写：沿用硬编码的 `planning → in_progress` 就是在说谎。
	if !strings.Contains(got, "canceled → in_progress") {
		t.Errorf("捡回提示未写明来源状态是 canceled:\n%s", got)
	}
	if strings.Contains(got, "planning → in_progress") {
		t.Errorf("捡回提示仍在声称从 planning 翻过来:\n%s", got)
	}
}

// TestStartOnCanceledPromptsForProgressInDegradedMode：R3 的第二半。
//
// 降级模式（拿不到会话身份）同样会翻状态、同样会写留痕——只有指针没绑。原实现在
// 降级分支提前 return，于是捡回连同「你得自己说明进度」一起静默发生：正是 R3 要
// 防的「能走，但静默走错」。前提断言先钉住「降级模式确实翻了」，否则这条用例会在
// 没走进降级分支时空跑。
func TestStartOnCanceledPromptsForProgressInDegradedMode(t *testing.T) {
	app, _, dir, out := newStatusTestTask(t, "degraded")
	cancelTask(t, app, "degraded", dir, "ws-degraded", "")

	out.Reset()
	// 不传 --context-key：newStatusTestTask 已清空 SPECRUNE_CONTEXT_ID → 降级模式。
	if err := app.cmdTask([]string{"start", "degraded", "--allow-empty-context"}); err != nil {
		t.Fatalf("start 捡回: %v", err)
	}
	// 前提：降级模式下状态照样翻了（这正是必须提示的原因）。
	if got := readTaskJSON(t, dir)["status"]; got != specrune.StatusInProgress {
		t.Fatalf("前提不成立：降级模式应同样翻状态，实际 %v", got)
	}
	if got := out.String(); !strings.Contains(got, "--note") {
		t.Errorf("降级模式捡回未提示用 --note 说明进度:\n%s", got)
	}
}

// TestStartLeavesNonPickableStatusesAlone：AC6 的反向断言。
//
// 与上面的用例同属一个分支的同族形态：completed 不该被翻回进行中（那是「假装
// 在做」），planning 的既有翻转不得回归，且**两者都不该留痕**——留痕只属于捡回。
func TestStartLeavesNonPickableStatusesAlone(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{"planning", specrune.StatusInProgress}, // 既有行为，无回归
		{"completed", specrune.StatusCompleted}, // 不被翻
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _, dir, _ := newStatusTestTask(t, "keep-"+tc.name)
			startForSession(t, app, "keep-"+tc.name, "ws-"+tc.name)
			if tc.name == "completed" {
				if err := app.cmdTask([]string{"set-status", "keep-" + tc.name, "completed"}); err != nil {
					t.Fatalf("set-status completed: %v", err)
				}
			}

			if err := app.cmdTask([]string{"start", "keep-" + tc.name, "--context-key", "ws-" + tc.name, "--allow-empty-context"}); err != nil {
				t.Fatalf("start: %v", err)
			}
			if got := readTaskJSON(t, dir)["status"]; got != tc.want {
				t.Errorf("start %s 后 status = %v, want %v", tc.name, got, tc.want)
			}
			if notes, _ := readTaskJSON(t, dir)["notes"].(string); strings.Contains(notes, "捡回") {
				t.Errorf("start %s 不该留下捡回留痕: %q", tc.name, notes)
			}
		})
	}
}
