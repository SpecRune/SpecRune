// Command specrune 是 SpecRune 的主入口。
//
// 单二进制：CLI、守护进程（`specrune daemon run`）、控制台都在这一个
// 可执行文件里。这不是为了省一个文件，而是为了消除一类真实故障：
// 惰性启动守护进程时要用 `os.Executable()` 重新拉起自己，如果守护进程
// 住在另一个二进制里，用户升级其中一个而没升级另一个、或者 PATH 里
// 指向了旧版本，就会出现「CLI 与守护进程协议不一致」——而且表现为
// 随机的解析失败，很难归因。同一个二进制让这种不一致不可能发生。
package main

import (
	"os"

	"specrune/internal/cli"
)

// version 由构建时注入（-ldflags "-X main.version=..."）。
var version = "0.1.0-dev"

func main() {
	os.Exit(cli.New(version).Run(os.Args[1:]))
}
