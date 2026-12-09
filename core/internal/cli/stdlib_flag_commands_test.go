package cli

// 三条走 stdlib flag 的命令（req:core/cli-command-surface#stdlib-flag-commands）与
// parseArgs 路径的两处差异：
//
//	位置参数：upgrade 显式拒绝（用法错，退出码 2）；platforms / workflow 静默忽略。
//	未定义 flag：三处都把 flag 的解析错误原样 return → 退出码 1，不是 2。
//
// 「静默忽略」是待裁决项的现状快照：裁决改成「也拒绝」时本文件跟着改，
// 不是把现状升格为契约。

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// runRootCLI 从根命令入口跑，取退出码与两个输出流（与 runMemCLI 同形，但不要求仓库）。
func runRootCLI(t *testing.T, args ...string) cliResult {
	t.Helper()
	var out, errOut bytes.Buffer
	app := &App{Version: "test", Stdout: &out, Stderr: &errOut, Stdin: strings.NewReader(""), Cwd: t.TempDir()}
	code := app.Run(args)
	return cliResult{Stdout: out.String(), Stderr: errOut.String(), Code: code}
}

func TestStdlibFlagCommandsPositionalArgs(t *testing.T) {
	t.Run("upgrade 显式拒绝", func(t *testing.T) {
		res := runRootCLI(t, "upgrade", "extra")
		if res.Code != 2 || !strings.Contains(res.Stderr, "upgrade 不接受位置参数") {
			t.Fatalf("应报用法错（退出码 2），实际 code=%d stderr=%q", res.Code, res.Stderr)
		}
	})
	for _, cmd := range [][]string{{"platforms"}, {"workflow", "--list"}} {
		t.Run(cmd[0]+" 静默忽略", func(t *testing.T) {
			plain, extra := runRootCLI(t, cmd...), runRootCLI(t, append(slices.Clone(cmd), "extra")...)
			if plain.Stdout == "" {
				t.Fatalf("%v 应有输出，否则「多余位置参数不改变结果」的比较是空对空", cmd)
			}
			if plain.Code != 0 || plain != extra {
				t.Fatalf("多余位置参数不应改变结果：code %d/%d\nstdout %q\nvs      %q\nstderr %q / %q",
					plain.Code, extra.Code, plain.Stdout, extra.Stdout, plain.Stderr, extra.Stderr)
			}
		})
	}
}

func TestStdlibFlagCommandsUndefinedFlagExitOne(t *testing.T) {
	for _, name := range []string{"upgrade", "platforms", "workflow"} {
		t.Run(name, func(t *testing.T) {
			res := runRootCLI(t, name, "--no-such-flag")
			if res.Code != 1 || !strings.Contains(res.Stderr, "no-such-flag") {
				t.Fatalf("未定义 flag 应打印解析错误并以 1 退出，实际 code=%d stderr=%q", res.Code, res.Stderr)
			}
		})
	}
}
