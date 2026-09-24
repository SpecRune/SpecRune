//go:build !windows && !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris

package platform

import "errors"

// ErrNoBrowser 表示找不到可用的浏览器启动器。
var ErrNoBrowser = errors.New("specrune: 找不到可用的浏览器启动器")

// OpenURL 在当前平台无实现。
func OpenURL(string) error { return ErrNoBrowser }
