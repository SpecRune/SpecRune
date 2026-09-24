//go:build darwin

package platform

import "os/exec"

// OpenURL 用系统默认浏览器打开一个 URL。
func OpenURL(url string) error {
	return exec.Command("open", url).Start()
}
