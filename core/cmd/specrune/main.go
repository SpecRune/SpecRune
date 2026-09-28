// Command specrune 是 SpecRune 的主入口。
//
// 单二进制：CLI 与控制台都在这一个可执行文件里。单进程意味着没有
// 「CLI 与另一进程协议不一致」这类故障面——不存在需要重新拉起的常驻
// 进程，也就不存在版本错配。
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
