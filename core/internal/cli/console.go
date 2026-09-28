package cli

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"specrune/internal/console"
	"specrune/internal/platform"
)

// cmdConsole 启动只读控制台。
//
// 守护进程删除后这里只有一条路径：起一个进程内实例、直接读盘。
// 端口解析顺序 flag → SPECRUNE_CONSOLE_ADDR → console.DefaultAddr——
// 环境变量兜底来自曾被合并掉的 specrune-daemon：托管配置写在 unit 文件里，
// 改命令行参数要改 unit，而环境变量可以写在 Environment= 里原地覆盖。
func (a *App) cmdConsole(args []string) error {
	flags := parseArgs(args, "open", "json")
	addr := flags.flag("addr")
	if addr == "" {
		addr = os.Getenv("SPECRUNE_CONSOLE_ADDR")
	}
	if addr == "" {
		addr = console.DefaultAddr
	}
	open := flags.boolFlag("open")

	srv, err := console.New(console.Options{
		Addr:    addr,
		Version: a.Version,
		Logger:  a.Stderr,
	})
	if err != nil {
		return err
	}

	url := "http://" + addr
	fmt.Fprintf(a.Stdout, "SpecRune 控制台（只读）\n  %s\n", url)
	fmt.Fprintln(a.Stdout, "  按 Ctrl-C 停止")

	if open {
		go func() {
			time.Sleep(200 * time.Millisecond)
			_ = platform.OpenURL(url)
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		srv.Shutdown()
	}()
	return srv.Serve()
}
