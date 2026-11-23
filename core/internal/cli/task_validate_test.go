package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 锁住 `task validate` 的退出码契约（req:task-validate-contract#task-validate-contract）。
//
// 判据是**同一份 problem 集合下两侧退出码一致**，不是「`--json` 能跑通」：
// 输出形态是载荷的表现，退出码才是契约。修复前 json 侧对「有 problems」也返回 0，
// 载荷里却带着 `ok:false`——退出码与载荷互相矛盾，读退出码的那一侧拿到错的结论。
//
// 四个格子逐格断言（有/无 problems × json/文本），不是只测一侧：同族断言漏改时，
// 只测其中一条的测试必然全绿——漏改的正是没被断言的那条（quality-guidelines.md）。
func TestTaskValidateExitCodeIndependentOfOutputForm(t *testing.T) {
	cases := []struct {
		name     string
		problems bool // 任务目录带 design.md 却缺备选方案章节 → ValidateProject 报问题
		json     bool
	}{
		{"有 problems × --json", true, true},
		{"有 problems × 文本", true, false},
		{"无 problems × --json", false, true},
		{"无 problems × 文本", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, app := initProject(t)
			ref := setupValidateTask(t, root, tc.problems)

			var out strings.Builder
			app.Stdout = &out
			app.Stderr = &strings.Builder{}
			args := []string{ref}
			if tc.json {
				args = append(args, "--json")
			}

			// 走 App.Run 拿真实退出码：silentExit 的 code 在 Run 的第 7 条判定
			// 才落成进程退出码（cli.go:145-147），直接断言 error 非空抓不到它。
			code := app.Run(append([]string{"task", "validate"}, args...))
			wantCode := 0
			if tc.problems {
				wantCode = 1
			}
			if code != wantCode {
				t.Fatalf("退出码应为 %d，实际 %d；输出：\n%s", wantCode, code, out.String())
			}

			if !tc.json {
				return
			}
			// 载荷必须完整：有 problems 时 ok:false 且清单非空。
			// req:task-validate-contract#task-validate-contract 要求退出码与载荷同时正确——只修退出码会把清单弄丢，那也是破契约。
			var parsed struct {
				OK       bool     `json:"ok"`
				Problems []string `json:"problems"`
			}
			raw := strings.TrimSpace(out.String())
			if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
				t.Fatalf("--json 应输出合法 JSON: %v\n%s", err, raw)
			}
			if tc.problems {
				if parsed.OK {
					t.Fatalf("有 problems 时 ok 应为 false: %s", raw)
				}
				if len(parsed.Problems) == 0 {
					t.Fatalf("有 problems 时清单不得为空: %s", raw)
				}
			} else if !parsed.OK || len(parsed.Problems) != 0 {
				t.Fatalf("无 problems 时应为 ok:true + 空清单: %s", raw)
			}
		})
	}
}

// TestTaskValidateJSONProblemsReturnSilentExit 钉住失败形态：
// 有 problems 时 json 侧返回 `*silentExit{1}` 而不是普通 error。
//
// 断言这一条是为了顺带锁住 `silentExit` 的用法——普通 error 会被 Run 渲染成
// 一行红色错误，把已经输出过的清单再报一遍（与 context.go 的两侧同一理由）。
func TestTaskValidateJSONProblemsReturnSilentExit(t *testing.T) {
	root, app := initProject(t)
	ref := setupValidateTask(t, root, true)

	var out strings.Builder
	app.Stdout = &out
	app.Stderr = &strings.Builder{}
	err := app.taskValidate([]string{ref, "--json"})

	var se *silentExit
	if !errors.As(err, &se) {
		t.Fatalf("有 problems 的 --json 路径应返回 *silentExit，实际 %v", err)
	}
	if se.code != 1 {
		t.Fatalf("silentExit 的 code 应为 1，实际 %d", se.code)
	}
	if !strings.Contains(out.String(), `"ok":false`) && !strings.Contains(out.String(), `"ok": false`) {
		t.Fatalf("silentExit 必须零打印，所以载荷仍须完整输出: %s", out.String())
	}
}

// TestTaskValidateUsageBeatsEnvironmentError 覆盖 req:task-validate-contract#task-validate-contract 契约表的第三行：
// 缺任务引用 = 2，且**两种形态都是 2**——house rule（req:task-validate-contract#house-rule-exit-code）对用法错同样成立，
// `--json` 不能把「用法错」降级成「有 problems」的 1。
//
// 断言点三个，不能只挑一个（error-handling.md）：① `*UsageError`；
// ② `App.Run` 退出码 2；③ 跑在 **Cwd 无 `.specrune`** 的 App 上——这是「顺序契约」
// 的判据，`requireRepo` 抢答的话退出码是 1，用例照样能跑完，只是拿到错的码。
func TestTaskValidateUsageBeatsEnvironmentError(t *testing.T) {
	for _, json := range []bool{false, true} {
		t.Run(fmt.Sprintf("json=%v", json), func(t *testing.T) {
			app := newHelpApp(t) // Cwd 是无 .specrune 的临时目录

			// taskValidate 收到的 args 已由 cmdTask 剥掉子命令名（task.go:60），
			// 这里直接给「缺引用」形态——多传一个 token 会被当成任务引用。
			var args []string
			if json {
				args = append(args, "--json")
			}
			err := app.taskValidate(args)

			var ue *UsageError
			if !errors.As(err, &ue) {
				t.Fatalf("缺任务引用应返回 *UsageError，得到: %v", err)
			}
			if !strings.Contains(ue.Msg, "<任务>") {
				t.Fatalf("报错未给出参数形态: %s", ue.Msg)
			}
			if code := app.Run(append([]string{"task"}, args...)); code != 2 {
				t.Fatalf("缺任务引用的退出码 = %d, want 2（非仓库目录 + 缺参数不得报环境错误）", code)
			}
		})
	}
}

// setupValidateTask 造一个任务目录，返回其 ref。
//
// 有 problems：写一份只有结论、没有备选方案章节的 design.md（req:task-workflow#design-alias-convention 的判定）。
// 无 problems：补上章节——**同一份夹具只差 design.md 的章节**，
// 这样两个格子比的是判定结果，不是仓库长得不一样。
func setupValidateTask(t *testing.T, root string, withProblems bool) string {
	t.Helper()
	ref := "10-05-validate-exit-code"
	taskDir := filepath.Join(specrune.TasksDir(root), ref)
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"title":"校验退出码","description":"d","status":"planning"}`
	if err := os.WriteFile(filepath.Join(taskDir, specrune.FileTaskJSON), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	design := "# design\n\n## 1. 边界\n\n做了 A，也做了 B。\n\n## 2. 实现\n\n细节。\n"
	if !withProblems {
		design = "# design\n\n## 1. 边界\n\n做了 A，也做了 B。\n\n## 备选方案\n\n否决 A，用 B。\n"
	}
	if err := os.WriteFile(filepath.Join(taskDir, specrune.FileDesign), []byte(design), 0o644); err != nil {
		t.Fatal(err)
	}
	return ref
}
