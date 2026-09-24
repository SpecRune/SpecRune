//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package platform

import "os/exec"

// OpenURL 用系统默认浏览器打开一个 URL。
//
// 按 xdg-open → x-www-browser → sensible-browser 的顺序探测：前一个
// 不存在的发行版里总有一个能用，而这里失败不该让控制台启动不了。
func OpenURL(url string) error {
	for _, bin := range []string{"xdg-open", "x-www-browser", "sensible-browser"} {
		if _, err := exec.LookPath(bin); err == nil {
			return exec.Command(bin, url).Start()
		}
	}
	return ErrNoBrowser
}
