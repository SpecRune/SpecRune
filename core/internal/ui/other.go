//go:build !windows

package ui

import "io"

// enableLegacyANSI 仅 Windows 需要（见 windows.go 同名函数）。
func enableLegacyANSI(io.Writer) {}
