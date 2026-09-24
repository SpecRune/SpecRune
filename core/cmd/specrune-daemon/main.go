// Command specrune-daemon 是守护进程的独立入口。
//
// 正常情况下不需要它：`specrune` 会在需要时把自己以 `daemon run`
// 惰性拉起来。这个二进制存在的理由是**显式托管**——systemd / launchd /
// Windows 服务需要一个「不会自己退出、由我负责它的生命周期」的进程
// 来注册。把托管入口与 `specrune daemon run` 共用同一条代码路径，
// 避免日后出现「服务模式与控制台模式行为不同」的漂移。
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"specrune/internal/console"
	"specrune/internal/daemon"
)

var version = "0.1.0-dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "specrune-daemon: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	server, err := daemon.New(version)
	if err != nil {
		return err
	}

	// 控制台与守护进程同生共死：看板的价值在于「守护进程此刻看到了
	// 什么」；一个活过守护进程的控制台只会展示一份越来越旧的快照。
	consoleAddr := os.Getenv("SPECRUNE_CONSOLE_ADDR")
	if consoleAddr == "" {
		consoleAddr = console.DefaultAddr
	}
	cs, err := console.New(console.Options{
		Addr:    consoleAddr,
		Version: version,
		Logger:  os.Stdout,
	})
	if err == nil {
		server.SetConsoleURL("http://" + consoleAddr)
		go func() {
			if serr := cs.Serve(); serr != nil {
				fmt.Fprintln(os.Stderr, "控制台: "+serr.Error())
			}
		}()
		defer cs.Shutdown()
	} else {
		fmt.Fprintln(os.Stderr, "控制台未启动: "+err.Error())
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		server.Shutdown()
	}()

	if err := server.Serve(); err != nil {
		if err == daemon.ErrAlreadyRunning {
			return nil
		}
		return err
	}
	server.Wait()
	return nil
}
