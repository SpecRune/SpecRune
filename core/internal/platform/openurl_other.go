//go:build !windows && !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris

package platform

// OpenURL 在当前平台无实现。
func OpenURL(string) error { return ErrNoBrowser }
