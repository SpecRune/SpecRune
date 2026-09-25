//go:build !windows && !darwin && !linux

package platform

// 其余平台（freebsd 等不在发布矩阵里的 GOOS）：编译必须通过
//（go vet / 交叉编译会遍历它们），但自启动没有统一机制，
// 显式报不支持，不静默装成一个未知形态的东西。

import "errors"

var errAutostartUnsupported = errors.New("specrune: 该平台暂不支持 daemon install-autostart（支持 Windows / Linux / macOS）")

func autostartStatus() (AutostartStatus, error) {
	return AutostartStatus{}, errAutostartUnsupported
}

func installAutostart(string) (AutostartStatus, error) {
	return AutostartStatus{}, errAutostartUnsupported
}

func removeAutostart() error {
	return errAutostartUnsupported
}
