package cli

// task start 的备选章节闸门（req:task-workflow#design-alias-convention）在 **CLI 层** 的零副作用护栏。
//
// 为什么必须在 CLI 层再验一遍：零副作用是**位置**保证的——闸门排在
// recordStartState / RunTaskHooks / SetActiveTask 全部之前。位置写错了，
// 退出码仍然是 1、报错文案一字不差，只是磁盘上已经留下了一个被改过状态的
// 任务和一个指向它的会话指针。包级测试能看见这些，但这三项正是用户下次
// `task list` / 会话注入会读到的字段，所以在命令边界上钉一道更便宜。

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/specrune"
)

// altProblemText 与生产文案逐字一致。
//
// 刻意**不复用**生产符号：这里要守护的正是那句文案本身，用被守护物去断言
// 它自己等于没断言——改了措辞而两边一起漂移，下一个人不会知道。
const altProblemText = "design.md 缺少备选方案章节（## 备选方案 / ## Alternatives considered）——只写结论等于把决策成本推给下一个会读"

// newAlternativesCLITask 造一个带 design.md（无备选段）的任务。
func newAlternativesCLITask(t *testing.T, slug, design string) (*App, string, string) {
	t.Helper()
	app, root, _, _ := newStatusTestTask(t, slug)
	dir := filepath.Join(specrune.TasksDir(root), time.Now().Format("01-02")+"-"+slug)
	if err := os.WriteFile(filepath.Join(dir, "design.md"), []byte(design), 0o644); err != nil {
		t.Fatalf("写 design.md: %v", err)
	}
	return app, root, dir
}

// TestTaskStartRejectsMissingAlternativesWithoutSideEffects：闸门拒绝时的三项物证。
func TestTaskStartRejectsMissingAlternativesWithoutSideEffects(t *testing.T) {
	app, root, dir := newAlternativesCLITask(t, "altmiss",
		"# design\n\n## 1. 边界\n\n做了 A，也做了 B。\n")

	err := app.cmdTask([]string{"start", "altmiss", "--context-key", "ws-alt"})
	if err == nil {
		t.Fatalf("task start 应被备选章节闸门拒绝")
	}
	if !strings.Contains(err.Error(), altProblemText) {
		t.Errorf("报错文案与规格不一致:\n%s", err)
	}
	// 拒绝文案把用户导向 task validate，所以必须给出这两条可执行指引。
	for _, want := range []string{"修复:", "specrune task validate altmiss"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("拒绝文案缺指引 %q:\n%s", want, err)
		}
	}

	data := readTaskJSON(t, dir)
	if data["status"] != specrune.StatusPlanning {
		t.Errorf("被拒后 status = %v, want planning", data["status"])
	}
	if v, ok := data["branch"]; ok && v != nil && v != "" {
		t.Errorf("被拒后 branch = %v, want null", v)
	}
	if got := sessionFiles(t, root); len(got) != 0 {
		t.Errorf("被拒后 SessionsDir 应为空，实际: %v", got)
	}
}

// TestTaskStartAcceptsAlternativesSection：放行一侧也要验。
//
// 只测拒绝的话，一份「永远拒绝」的实现能让全部用例变绿——闸门变成把
// 每个任务都卡死，而退出码和文案看上去完全正常。
func TestTaskStartAcceptsAlternativesSection(t *testing.T) {
	for _, design := range []string{
		"# design\n\n## 备选方案\n\n否决了 B。\n",
		"# design\n\n## 6. 备选方案\n\n否决了 B。\n",
		"# design\n\n## Alternatives considered\n\nRejected B.\n",
		"# design\n\n## 备选方案 (Alternatives considered)\n\n否决了 B。\n",
		"# design\n\n## Alternatives considered（备选方案）\n\nRejected B.\n",
		"# design\n\n## 6. 备选方案 (Alternatives Considered)\n\n否决了 B。\n",
	} {
		t.Run(strings.SplitN(design, "\n", 3)[1], func(t *testing.T) {
			app, _, _ := newAlternativesCLITask(t, "altok", design)
			if err := app.cmdTask([]string{"start", "altok", "--context-key", "ws-ok"}); err != nil {
				t.Fatalf("有备选章节时不该被拒: %v", err)
			}
		})
	}
}

// TestTaskStartRejectsNonAliasParenHeading：双语双锚没被放宽过头。
//
// 放宽只到「尾部注记**本身**是另一个别名」为止。这三种写法任意一种被放行，
// 就等于滑回 2026-10-05 刻意堵掉的模糊匹配——specrune 层单测已经守着，这里在
// 命令边界再证一次：闸门真的拦在 start 上，而不只是包级函数返回 false。
func TestTaskStartRejectsNonAliasParenHeading(t *testing.T) {
	cases := []struct{ name, heading string }{
		{"注记不是别名", "## 备选方案（补充）"},
		{"注记不在末尾", "## 备选方案 (Alternatives considered) 与风险"},
		{"基础部分被括号切开", "## 备选方案 (X) (Alternatives considered)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app, _, _ := newAlternativesCLITask(t, "altbad",
				"# design\n\n## 1. 边界\n\n做了 A。\n\n"+c.heading+"\n\n正文。\n")
			if err := app.cmdTask([]string{"start", "altbad", "--context-key", "ws-bad"}); err == nil {
				t.Errorf("%q 应判红（放宽过头），实际放行", c.heading)
			}
		})
	}
}

// TestTaskStartNoDesignStillStarts：没有 design.md 的任务照常启动。
func TestTaskStartNoDesignStillStarts(t *testing.T) {
	app, _, _, _ := newStatusTestTask(t, "altprd")
	if err := app.cmdTask([]string{"start", "altprd", "--context-key", "ws-prd"}); err != nil {
		t.Fatalf("无 design.md 的任务不该被拒: %v", err)
	}
}

// TestTaskValidateAgreesWithStart：两侧同进同退，且给出非零退出。
//
// 闸门的拒绝文案把用户导向 `task validate`。一个对拼错任务名恒绿的校验器
// 不是校验器——留着这个洞，新门的报错就指给用户一条死路。
func TestTaskValidateAgreesWithStart(t *testing.T) {
	app, root, _ := newAlternativesCLITask(t, "altval",
		"# design\n\n## 1. 边界\n\n做了 A。\n")
	out := app.Stdout.(*strings.Builder)
	// validate 走 ResolveTaskRef，对裸名只做字面拼接，所以它的规范引用是
	// **完整目录名**（与 task list / CanonicalTaskRef 一致），不是 slug。
	// start 走 ResolveTaskDir，支持后缀匹配——两侧接受的形式本来就不同。
	ref := time.Now().Format("01-02") + "-altval"

	err := app.cmdTask([]string{"validate", ref})
	if err == nil {
		t.Fatalf("task validate 应报出问题")
	}
	// validate 把 problem 打到 stdout 并返回静默退出码（silentExit 无消息），
	// 所以文案要断言在输出上而不是 err 上。
	if !strings.Contains(out.String(), altProblemText) {
		t.Errorf("validate 侧文案与 start 侧不同源:\n%s", out.String())
	}
	var silent *silentExit
	if !errors.As(err, &silent) || silent.code != 1 {
		t.Errorf("validate 应以退出码 1 返回，实际: %#v", err)
	}

	// 拼错的引用不再静默通过：以前它会去校验一个不存在的路径，
	// LoadTask 返回 (nil, nil) 被当成「没问题」。
	out.Reset()
	if err := app.cmdTask([]string{"validate", "typo-name"}); err == nil {
		t.Errorf("校验一个不存在的任务应报错")
	}
	if !strings.Contains(out.String(), "找不到任务") {
		t.Errorf("报错未说明找不到任务:\n%s", out.String())
	}

	// 补上章节后两侧都放行。
	dir := filepath.Join(specrune.TasksDir(root), ref)
	if err := os.WriteFile(filepath.Join(dir, "design.md"),
		[]byte("# design\n\n## 备选方案\n\n否决了 B。\n"), 0o644); err != nil {
		t.Fatalf("改写 design.md: %v", err)
	}
	out.Reset()
	if err := app.cmdTask([]string{"validate", ref}); err != nil {
		t.Errorf("补上章节后 validate 应通过，输出:\n%s", out.String())
	}
}
