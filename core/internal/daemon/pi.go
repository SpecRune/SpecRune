package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"specrune/internal/ipc"
	"specrune/internal/trellis/piplatform"
)

// =============================================================================
// Pi Agent 平台适配
// =============================================================================
//
// 本项目只做 Pi Agent 一个平台，这是刻意的收窄：上游把 90% 的维护成本
// 花在 24 个平台的安装/升级/迁移矩阵上（`init.ts` 2079 行 + `update.ts`
// 2924 行只干这件事）。把最后一个平台做到「可靠」比把 24 个平台做到
// 「大概能装」有价值得多。
//
// 一个真实且必须在代码里处理的坑：Windows 上 `pi` 是 npm 生成的 `.cmd`
// shim，不是可执行文件。Go 的 `exec.Command("pi")` 在 Windows 上会尝试
// `CreateProcess("pi")`，而 CreateProcess 只认 `.exe`——它不会解析
// `.cmd`，于是直接返回 `%1 is not a valid Win32 application`。
// 正确做法是读 shim 内容，拿到真正的 node 入口脚本，改用
// `node.exe <entry.js>` 启动。

// piShimPathRe 从 `.cmd` shim 里提取 `%~dp0` 形式的相对路径。
var piShimPathRe = regexp.MustCompile(`%~dp0[\\/]?([^"\s]+\.js)`)

// PiCommand 描述解析出的 Pi 启动方式。
type PiCommand struct {
	// Program 是要 exec 的程序（node 或 pi）
	Program string
	// Entry 是 node 入口脚本（Program 为 node 时非空）
	Entry string
	// Shim 是原始 shim 路径（诊断用）
	Shim string
}

// ResolvePiCommand 定位 Pi Agent 的启动方式。
//
// 返回的 Program 一定是可以被 exec 直接启动的东西：Windows 上是
// `node.exe`，其他平台是 `pi` 本身或 node 入口脚本。
func ResolvePiCommand() (*PiCommand, error) {
	shim, err := findPiShim()
	if err != nil {
		return nil, err
	}

	if runtime.GOOS != "windows" || strings.HasSuffix(strings.ToLower(shim), ".exe") {
		return &PiCommand{Program: shim, Shim: shim}, nil
	}

	// Windows：读 shim 拿 node 入口脚本
	raw, err := os.ReadFile(shim)
	if err != nil {
		return nil, fmt.Errorf("读取 Pi shim 失败 %s: %w", shim, err)
	}
	shimDir := filepath.Dir(shim)
	m := piShimPathRe.FindStringSubmatch(string(raw))
	if m == nil {
		return nil, fmt.Errorf(
			"无法从 %s 解析出 Pi 的 node 入口脚本。\n"+
				"  Windows 上 npm 生成的 .cmd shim 不能直接 exec（CreateProcess 只认 .exe）。\n"+
				"  请确认 Pi 安装完整，或用 --command 显式指定启动命令。", shim)
	}
	entry := filepath.Join(shimDir, filepath.FromSlash(strings.ReplaceAll(m[1], "\\", "/")))
	if _, err := os.Stat(entry); err != nil {
		return nil, fmt.Errorf("Pi 入口脚本不存在: %s", entry)
	}

	node, err := findNode(shimDir)
	if err != nil {
		return nil, err
	}
	return &PiCommand{Program: node, Entry: entry, Shim: shim}, nil
}

func findPiShim() (string, error) {
	if p := strings.TrimSpace(os.Getenv("SPECRUNE_PI_BIN")); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	candidates := []string{"pi"}
	if runtime.GOOS == "windows" {
		candidates = []string{"pi.cmd", "pi.exe", "pi.bat"}
	}
	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf(
		"找不到 Pi Agent 可执行文件（探测过 %s）。\n"+
			"  子代理派发需要 Pi 在 PATH 里，或设置 SPECRUNE_PI_BIN 指向它。",
		strings.Join(candidates, ", "))
}

func findNode(shimDir string) (string, error) {
	local := filepath.Join(shimDir, "node.exe")
	if _, err := os.Stat(local); err == nil {
		return local, nil
	}
	if p, err := exec.LookPath("node.exe"); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath("node"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf(
		"找不到 node 可执行文件。\n" +
			"  Windows 上 Pi 以 node 脚本形式运行，派发子代理需要 node 在 PATH 里。")
}

// buildSubagentCommand 构造子代理进程。
//
// prompt 走 **stdin**，不走命令行参数。这条不是风格偏好：
// 注入块在默认配置下上限 128KB，而 Windows 的 CreateProcess 命令行
// 上限是 32767 个字符——把 prompt 放进 argv 在 Windows 上必然失败，
// 且失败形态是「进程启动失败」而不是「prompt 被截断」，极难归因。
func buildSubagentCommand(ctx context.Context, request ipc.SubagentSpawnParams, prompt string) (*exec.Cmd, error) {
	if strings.TrimSpace(request.Command) != "" {
		cmd := exec.CommandContext(ctx, request.Command, request.Args...)
		cmd.Stdin = strings.NewReader(prompt)
		if request.Dir != "" {
			cmd.Dir = request.Dir
		}
		cmd.Env = childEnv()
		return cmd, nil
	}

	pi, err := ResolvePiCommand()
	if err != nil {
		return nil, err
	}

	args := []string{"--mode", "json"}
	if pi.Entry != "" {
		args = append([]string{pi.Entry}, args...)
	}
	cmd := exec.CommandContext(ctx, pi.Program, args...)
	cmd.Stdin = strings.NewReader(prompt)
	if request.Dir != "" {
		cmd.Dir = request.Dir
	}
	cmd.Env = childEnv()
	return cmd, nil
}

// childEnv 是子代理进程的环境，比父进程多一个「我是子代理」标记。
//
// 这道闸门必须在环境里，因为它是在**子进程内部**被判断的：Pi 子进程
// 会照常加载项目里的扩展，而扩展看到这个标记就直接不激活。少了它，
// 子代理会再注册一次 trellis_subagent 工具、再挂钩子、再注入一次上下文，
// 然后它可以再派发子代理——递归下去直到把机器打满。
//
// 注意它不是安全边界：用户手写的 `--command` 同样会带上这个标记，
// 这是有意的——无论谁来当子代理，都不该再挂一层工作流扩展。
func childEnv() []string {
	env := os.Environ()
	// 先剔除可能存在的旧值，避免同名的重复键让读取方拿到前一个值。
	prefix := piplatform.ChildEnvVar + "="
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, prefix+"1")
}
