package specrune

import (
	"os"

	"golang.org/x/sys/windows"
)

const errCrossDevice = windows.ERROR_NOT_SAME_DEVICE

// Windows 的 os.Stat 可能延迟到 SameFile 时才按路径取文件编号。
// 用句柄立即取得旧目录身份，不能在等锁之后才去读已被复用的路径。
func taskDirectoryInfo(path string) (os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.Stat()
}
