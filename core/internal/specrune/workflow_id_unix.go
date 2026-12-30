//go:build !windows

package specrune

import (
	"fmt"
	"os"
	"syscall"
)

func workflowFileID(_ string, info os.FileInfo) string {
	s := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d/%d", s.Dev, s.Ino)
}
