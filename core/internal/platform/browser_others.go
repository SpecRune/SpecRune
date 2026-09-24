//go:build windows || darwin

package platform

import "errors"

// ErrNoBrowser 表示找不到可用的浏览器启动器。
var ErrNoBrowser = errors.New("specrune: 找不到可用的浏览器启动器")
