package trellis

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Hook 超时参数（与上游一致）。
const (
	HookTimeoutSeconds    = 60
	HookKillGraceSeconds  = 5
	HookOutputLimitBytes  = 2000
	hookKillGraceDuration = HookKillGraceSeconds * time.Second
)

// RunTaskHooks 执行某一类任务生命周期钩子。
//
// 钩子是 `.specrune/config.yaml` 里的 shell 命令，在仓库根目录下执行。
// 设计上**失败开放**：一个坏钩子只给警告，生命周期命令继续走完。
//
// 警告里会指出事件名、命令、退出状态与两路输出——一个「唯一症状是
// 什么都没发生」的钩子是无法调试的。会挂住的钩子由超时兜住；输出被捕获，
// 所以没有超时的话用户看到的是一条永不返回、也什么都不打印的任务命令。
// 超时时杀掉钩子的**整个进程树**，因为 `shell=True` 的直接子进程是 shell，
// 真正的活在它的子进程里；只杀 shell 会留下孙进程握着继承来的管道，
// 之后收集输出就会一直阻塞下去。
//
// 已知边界：自行调用 setsid 的钩子会脱离进程组并存活。这是接受的取舍——
// 钩子是任意代码，超时是存活性保证，不是隔离边界。
func RunTaskHooks(event, taskJSONPath, repoRoot string, cfg *Config) error {
	if cfg == nil {
		cfg, _ = LoadConfig(repoRoot)
	}
	if cfg == nil {
		return nil
	}
	commands := cfg.Hooks(event)
	if len(commands) == 0 {
		return nil
	}

	env := append(os.Environ(), "TASK_JSON_PATH="+taskJSONPath)

	var warnings []string
	for _, cmdStr := range commands {
		out, errOut, timedOut, runErr := runHookCommand(cmdStr, repoRoot, env)
		switch {
		case timedOut:
			warnings = append(warnings, fmt.Sprintf(
				"[WARN] 钩子超时（%s）超过 %ds: %s\n  cwd: %s%s",
				event, HookTimeoutSeconds, cmdStr, repoRoot, formatHookStreams(out, errOut)))
		case runErr != nil:
			warnings = append(warnings, fmt.Sprintf(
				"[WARN] 钩子失败（%s）: %s — %v\n  cwd: %s%s",
				event, cmdStr, runErr, repoRoot, formatHookStreams(out, errOut)))
		case isNonZeroExit(runErr):
			// 已由 runErr 覆盖，保留分支以表明「非零退出」也是一种失败形态
			warnings = append(warnings, fmt.Sprintf(
				"[WARN] 钩子失败（%s）: %s\n  cwd: %s%s",
				event, cmdStr, repoRoot, formatHookStreams(out, errOut)))
		}
	}
	if len(warnings) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(warnings, "\n"))
}

func formatHookStreams(stdout, stderr string) string {
	var b strings.Builder
	writeStream := func(name, text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		if len(text) > HookOutputLimitBytes {
			text = text[:HookOutputLimitBytes] +
				fmt.Sprintf("\n… （另有 %d 个字符被截断）", len(text)-HookOutputLimitBytes)
		}
		b.WriteString("\n  " + name + ":")
		for line := range strings.SplitSeq(text, "\n") {
			b.WriteString("\n    " + line)
		}
	}
	writeStream("stdout", stdout)
	writeStream("stderr", stderr)
	return b.String()
}

// runHookCommand 执行一条钩子命令，带超时与全进程树终止。
func runHookCommand(command, dir string, env []string) (stdout, stderr string, timedOut bool, err error) {
	cmd := hookCmd(command)
	cmd.Dir = dir
	cmd.Env = env

	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	if err := cmd.Start(); err != nil {
		return "", "", false, err
	}
	detachHookProcess(cmd)

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case werr := <-done:
		return outBuf.String(), errBuf.String(), false, werr
	case <-time.After(HookTimeoutSeconds * time.Second):
		killHookTree(cmd)
		// 有界收集：逃过终止的孤儿仍握着管道，在这里无限等待就正是
		// 超时想要避免的那种挂起。
		select {
		case <-done:
		case <-time.After(hookKillGraceDuration):
		}
		return outBuf.String(), errBuf.String(), true, nil
	}
}

func isNonZeroExit(err error) bool {
	ee, ok := err.(*exec.ExitError)
	return ok && ee.ExitCode() != 0
}

// hookCmd 按平台默认 shell 构造命令。
//
// Windows 上没有 `sh`：`cmd /c` 是唯一可靠的既有解释器。
// POSIX 上用 `sh -c`，而不是把命令按空格切开——钩子是 shell 语法。
func hookCmd(command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/c", command)
	}
	return exec.Command("sh", "-c", command)
}
