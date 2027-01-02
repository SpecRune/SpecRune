//go:build !windows

package workflow

import (
	"fmt"
	"os"
	"syscall"
)

func FileID(_ string, info os.FileInfo) string {
	s := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d/%d", s.Dev, s.Ino)
}
