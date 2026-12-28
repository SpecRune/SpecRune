//go:build !windows

package specrune

import (
	"os"
	"syscall"
)

const errCrossDevice = syscall.EXDEV

func taskDirectoryInfo(path string) (os.FileInfo, error) {
	return os.Stat(path)
}
