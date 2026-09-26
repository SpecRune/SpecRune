package cli

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"specrune/internal/console"
	"specrune/internal/daemon"
	"specrune/internal/ipc"
	"specrune/internal/platform"
)

// daemonSubcommands 是 daemon 子命令清单（usage 提示与一致性测试共用）。
var daemonSubcommands = []string{
	"run", "start", "status", "stop", "restart", "logs",
	"install-autostart", "uninstall-autostart",
}

// cmdDaemon 分发 daemon 子命令。
func (a *App) cmdDaemon(args []string) error {
	if len(args) == 0 {
		return usagef("daemon 需要一个子命令（%s）", strings.Join(daemonSubcommands, " / "))
	}
	sub, rest := args[0], args[1:]
	switch sub {
	// §14：帮助路径与 task 同构——agent 自我纠错的最后一环，不能是死胡同。
	case "help", "-h", "--help":
		a.daemonHelp()
		return nil

	case "run", "foreground", "fg":
		return a.daemonRun(rest)
	case "start":
		return a.daemonStart(rest)
	case "status", "st":
		return a.daemonStatus(rest)
	case "stop":
		return a.daemonStop(rest)
	case "restart":
		return a.daemonRestart(rest)
	case "logs", "log":
		return a.daemonLogs(rest)
	case "install-autostart":
		return a.daemonInstallAutostart(rest)
	case "uninstall-autostart":
		return a.daemonUninstallAutostart(rest)
	}
	// §14：报错附完整清单，一次报错即可完成自我纠正，不必再敲裸命令。
	return usagef("未知的 daemon 子命令: %s（可用：%s）", sub, strings.Join(daemonSubcommands, " / "))
}

// daemonHelp 打印 daemon 子命令的完整用法（§14）。文本与 daemonSubcommands
// 的一致性由 help_test.go 锁死：清单加项漏改这里会先红。
func (a *App) daemonHelp() {
	fmt.Fprint(a.Stdout, `specrune daemon — 常驻守护进程（本地套接字 JSON-RPC 服务）

用法:
  specrune daemon <子命令> [参数]

进程:
  run [--no-console] [--console-addr HOST:PORT]
                          前台运行守护进程（客户端惰性启动拉起的就是它）
  start                   后台启动（守护进程不在时任何客户端都会自动做）
  status [--json]         查看状态（版本、协议版本、已注册仓库、活跃会话）
  stop                    停止守护进程
  restart                 重启守护进程

日志与开机自启:
  logs [--tail N]         查看守护进程日志
  install-autostart       登记开机自启（登录后拉起守护进程）
  uninstall-autostart     移除开机自启

说明:
  守护进程是全局单例，绑定套接字即为加锁；已有实例在跑时重复 start
  会直接退出。版本/协议不一致时客户端会自动重启守护进程，通常不需要
  手动干预。

  help, -h, --help        显示本帮助
`)
}

// daemonRun 在前台运行守护进程（被惰性启动时就是这条命令）。
//
// 这也是唯一的守护进程入口。曾经有一个独立的 `specrune-daemon` 二进制，
// 现在合并掉了。理由写在 cmd/specrune/main.go 里，核心是一条：惰性启动
// 要用 `os.Executable()` 重新拉起自己，两个二进制意味着用户可以升级了
// 其中一个而没升级另一个，症状是随机的协议解析失败——一个很难归因的
// 故障类别，而去消除它只需要少发布一个文件。
func (a *App) daemonRun(args []string) error {
	flags := parseArgs(args, "json", "no-console")
	server, err := daemon.New(a.Version)
	if err != nil {
		return err
	}

	// 单例判断要放在起控制台之前：控制台的端口正被那个实例占着，晚一步
	// 再判断就会先打一条 bind: address already in use，把真正的原因
	// （守护进程一次只许有一个）藏在这条更难读的消息后面。
	if c, cerr := daemon.Connect(); cerr == nil {
		_ = c.Close()
		fmt.Fprintln(a.Stderr, "已有一个 SpecRune 守护进程在运行；本次启动退出。")
		return nil
	}

	// 控制台内嵌在守护进程里，而不是要求用户另开一个终端跑
	// `specrune console`。理由：看板显示的是「守护进程此刻看到了什么」，
	// 它由守护进程自己持有才最不容易出现两个进程对同一份状态各说各话。
	// 单独的 `specrune console` 仍然保留，用于守护进程没起来时直接读盘。
	var cs *console.Server
	if !flags.boolFlag("no-console") {
		// 环境变量兜底是从被合并掉的 specrune-daemon 带过来的：systemd /
		// launchd 这类托管配置写在 unit 文件里，改命令行参数要改 unit，
		// 而环境变量可以写在 unit 的 Environment= 里原地覆盖。
		addr := flags.flag("console-addr")
		if addr == "" {
			addr = os.Getenv("SPECRUNE_CONSOLE_ADDR")
		}
		if addr == "" {
			addr = console.DefaultAddr
		}
		if srv, cerr := console.New(console.Options{
			Addr:    addr,
			Version: a.Version,
			Logger:  a.Stderr,
		}); cerr == nil {
			cs = srv
		} else {
			fmt.Fprintln(a.Stderr, "控制台未启动: "+cerr.Error())
		}
	}
	if cs != nil {
		server.SetConsoleURL("http://" + cs.Addr())
		go func() {
			// 端口被占用不该让守护进程起不来——守护进程是必需品，
			// 看板是加分项。这里只报告，不向上传播。
			if serr := cs.Serve(); serr != nil {
				fmt.Fprintln(a.Stderr, "控制台: "+serr.Error())
			}
		}()
		defer cs.Shutdown()
	}

	// 优雅退出：收到中断信号要先把套接字与锁清掉，否则下一次启动会
	// 看到一个「有锁但没进程」的残留状态。虽然启动路径能回收它，
	// 但干净的退出比「靠自愈兜住」更值得做。
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Fprintln(a.Stderr, "收到中断信号，正在停止守护进程…")
		server.Shutdown()
	}()

	if err := server.Serve(); err != nil {
		if err == daemon.ErrAlreadyRunning {
			// 已有实例在跑不是错误——这正是单例语义想要的结果。
			// 托管场景（systemd 重启策略、被某个客户端 retry）下这条路径
			// 走得很频繁，退出码必须是 0，否则会被当成崩溃反复拉起。
			fmt.Fprintln(a.Stderr, "已有一个 SpecRune 守护进程在运行；本次启动退出。")
			return nil
		}
		return err
	}
	// Serve 返回说明已经在收尾了，但后台 goroutine（连接收尾、监听拆除）
	// 未必都跑完。等到它们真正结束再让进程退出，日志与套接字清理才不会
	// 被 exit 拦腰截断。
	server.Wait()
	return nil
}

func (a *App) daemonStart(args []string) error {
	flags := parseArgs(args, "json")
	if err := daemon.EnsureDaemon(); err != nil {
		return err
	}
	socketPath, _ := platform.SocketPath()
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"started": true, "socketPath": socketPath})
	}
	fmt.Fprintf(a.Stdout, "✓ 守护进程已就绪\n  套接字: %s\n", socketPath)
	return nil
}

func (a *App) daemonStatus(args []string) error {
	flags := parseArgs(args, "json")
	client, err := daemon.ClientWithDaemon()
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	var res ipc.StatusResult
	if err := client.Call(ipc.MethodDaemonStatus, map[string]any{}, &res); err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(res)
	}

	fmt.Fprintf(a.Stdout, "SpecRune 守护进程\n")
	fmt.Fprintf(a.Stdout, "  版本:       %s (协议 %d)\n", res.DaemonVersion, res.ProtocolVersion)
	fmt.Fprintf(a.Stdout, "  PID:        %d\n", res.PID)
	fmt.Fprintf(a.Stdout, "  套接字:     %s\n", res.SocketPath)
	fmt.Fprintf(a.Stdout, "  运行时目录: %s\n", res.RuntimeDir)
	fmt.Fprintf(a.Stdout, "  启动于:     %s\n", res.StartedAt)
	fmt.Fprintf(a.Stdout, "  已运行:     %s\n", (time.Duration(res.UptimeSeconds) * time.Second).Truncate(time.Second))
	fmt.Fprintf(a.Stdout, "  文件监听:   %s\n", yesNo(res.WatcherActive))
	// 自启动是本机登记，不属于守护进程状态的一部分，所以不进 StatusResult、
	// 只在文本输出里补一行；--json 消费者拿不到它是有意为之。
	if st := platform.GetAutostartStatus(); st.Installed {
		fmt.Fprintf(a.Stdout, "  开机自启:   ✓ (%s)\n", st.Detail)
	} else {
		fmt.Fprintf(a.Stdout, "  开机自启:   未登记（specrune daemon install-autostart 可开启）\n")
	}
	if res.TokenEnforced {
		fmt.Fprintf(a.Stdout, "  访问令牌:   已启用\n")
	} else {
		fmt.Fprintf(a.Stdout, "  访问令牌:   未启用（令牌文件读写失败，已降级为无鉴权；详见 daemon.log）\n")
	}
	fmt.Fprintf(a.Stdout, "  快照数:     %d\n", res.SnapshotCount)
	if res.ConsoleAddr != "" {
		fmt.Fprintf(a.Stdout, "  控制台:     %s\n", res.ConsoleAddr)
	}

	if len(res.Repos) == 0 {
		fmt.Fprintln(a.Stdout, "\n已注册仓库: (无)")
	} else {
		fmt.Fprintf(a.Stdout, "\n已注册仓库 (%d):\n", len(res.Repos))
		for _, r := range res.Repos {
			state := ""
			if r.Missing {
				state = "  [目录不存在]"
			}
			fmt.Fprintf(a.Stdout, "  %s%s\n", r.Root, state)
			if r.Developer != "" {
				fmt.Fprintf(a.Stdout, "    开发者: %s   任务: %d   规范: %d\n",
					r.Developer, r.TaskCount, r.SpecCount)
			}
			if r.ActiveTask != "" {
				fmt.Fprintf(a.Stdout, "    活跃:   %s (%s) — %s\n",
					r.ActiveTaskName, r.ActiveStatus, r.ActiveTask)
			}
		}
	}

	if len(res.Subagents) > 0 {
		fmt.Fprintf(a.Stdout, "\n子代理 (%d):\n", len(res.Subagents))
		for _, s := range res.Subagents {
			fmt.Fprintf(a.Stdout, "  %-10s %-10s pid=%-7d %s\n", s.Role, s.State, s.PID, s.ID)
		}
	}
	return nil
}

func yesNo(v bool) string {
	if v {
		return "✓"
	}
	return "-"
}

func (a *App) daemonStop(args []string) error {
	flags := parseArgs(args, "json")
	client, err := daemon.Connect()
	if err != nil {
		// 连不上就等于已经停了。这里返回错误会让「停止一个没在跑的
		// 守护进程」变成一次失败，而那是脚本里最常见的情况。
		fmt.Fprintln(a.Stdout, "守护进程未在运行。")
		return nil
	}
	_ = client.Call(ipc.MethodDaemonShutdown, map[string]any{}, nil)
	_ = client.Close()

	// 等套接字消失，给调用方一个确定的「已停止」而不是竞态。
	socketPath, _ := platform.SocketPath()
	for i := 0; i < 50; i++ {
		if _, serr := os.Stat(socketPath); os.IsNotExist(serr) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"stopped": true})
	}
	fmt.Fprintln(a.Stdout, "✓ 守护进程已停止")
	return nil
}

func (a *App) daemonRestart(args []string) error {
	if err := a.daemonStop(args); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	return a.daemonStart(args)
}

func (a *App) daemonInstallAutostart(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位自身可执行文件失败: %w", err)
	}
	if abs, aerr := filepath.Abs(exe); aerr == nil {
		exe = abs
	}
	st, err := platform.InstallAutostart(exe)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Stdout, "✓ 开机自启已登记（%s）\n", st.Detail)
	fmt.Fprintf(a.Stdout, "  登录后将以: %s daemon run 拉起守护进程\n", exe)
	return nil
}

func (a *App) daemonUninstallAutostart(args []string) error {
	if err := platform.RemoveAutostart(); err != nil {
		if errors.Is(err, platform.ErrAutostartNotInstalled) {
			fmt.Fprintln(a.Stdout, "开机自启本来就未登记。")
			return nil
		}
		return err
	}
	fmt.Fprintln(a.Stdout, "✓ 开机自启已移除（正在运行的守护进程不受影响）")
	return nil
}

func (a *App) daemonLogs(args []string) error {
	flags := parseArgs(args)
	logPath, err := platform.LogPath()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return fmt.Errorf("读取日志失败 %s: %w\n  守护进程可能还没有启动过。", logPath, err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if n := flags.flag("tail"); n != "" {
		count := 0
		if _, serr := fmt.Sscanf(n, "%d", &count); serr == nil && count > 0 && count < len(lines) {
			lines = lines[len(lines)-count:]
		}
	}
	for _, l := range lines {
		fmt.Fprintln(a.Stdout, l)
	}
	return nil
}

// cmdConsole 启动只读控制台。
//
// 这里有一层「先用守护进程的」逻辑：守护进程本身已经内嵌了一个控制台，
// 如果命令再起一个监听同端口的实例，用户看到的会是 `address already in
// use`——一个既难解释、又完全没必要的错误。所以默认行为是「复用」，
// 只有用户显式给了 `--addr` 才另起一个独立的。
func (a *App) cmdConsole(args []string) error {
	flags := parseArgs(args, "open", "json", "no-daemon")
	addr := flags.flag("addr")
	open := flags.boolFlag("open")

	// 显式指定地址 = 用户想要一个独立的控制台。
	if addr == "" && !flags.boolFlag("no-daemon") {
		if existing := daemonConsoleURL(); existing != "" {
			fmt.Fprintf(a.Stdout, "SpecRune 控制台（只读，由守护进程提供）\n  %s\n", existing)
			if open {
				return platform.OpenURL(existing)
			}
			return nil
		}
	}
	if addr == "" {
		addr = console.DefaultAddr
	}

	// 顺手把守护进程拉起来：控制台在它没跑时也能工作（磁盘直读），
	// 但「实时变化可见」和「要手动刷新」是两种体验。失败不拦着启动。
	if !flags.boolFlag("no-daemon") {
		ensureDaemonForConsole()
	}

	srv, err := console.New(console.Options{
		Addr:     addr,
		Version:  a.Version,
		Logger:   a.Stderr,
		NoDaemon: flags.boolFlag("no-daemon"),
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

// daemonConsoleURL 询问守护进程它自己的控制台地址；不可用时返回空串。
//
// 用一次性的短连接而不是长连接：这个查询只发生一次，为它维持一条
// 常驻连接没有收益，反而要让调用方承担关闭责任。
func daemonConsoleURL() string {
	client, err := daemon.Connect()
	if err != nil {
		return ""
	}
	defer func() { _ = client.Close() }()

	var st ipc.StatusResult
	if err := client.Call(ipc.MethodDaemonStatus, map[string]any{}, &st); err != nil {
		return ""
	}
	return st.ConsoleAddr
}
