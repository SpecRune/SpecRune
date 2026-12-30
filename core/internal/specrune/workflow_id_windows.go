package specrune

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// 同一创建时间可能对应多个文件或目录，用卷和文件编号区分它们。
func workflowFileID(path string, _ os.FileInfo) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) != nil {
		return ""
	}
	return fmt.Sprintf("%d/%d/%d", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)
}
