//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// spawnDetached 启动一个脱离本进程的 supervisor。
//
// 脱离（detached）是必须的：supervisor 的寿命要比发起 spawn 的那次 CLI 调用
// 长得多——CLI 退出后 worker 还得继续在 channel 里待命。放进新的进程组，让它
// 不会随我们的终端一起收到 SIGHUP。
//
// stdio 全部丢给 /dev/null：supervisor 自己会把 worker 的输出写进
// `<worker>.log`，我们不需要也不应该持有它的管道——持有会让父进程退出后
// 管道另一端迟迟不关。
func spawnDetached(argv0 string, args, env []string) (*exec.Cmd, error) {
	cmd := exec.Command(argv0, args...)
	cmd.Env = env
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// 不 Wait：父进程不对它的退出负责，内核会在它自己退出后回收。
	go func() { _ = cmd.Wait() }()
	return cmd, nil
}
