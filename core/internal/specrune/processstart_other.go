//go:build !linux && !windows

package specrune

// processStartToken 在不支持读取进程启动指纹的平台返回空串。
//
// 空串 = 令牌不可得：holderAlive 按「不确定 → 挡住」保持旧语义（锁被
// pid 存活误判时宁可挡住，也不放并发，见 ablationstore.go）。新增平台时
// 若能取到启动时刻指纹，按 linux / windows 两份实现照做即可。
func processStartToken(pid int) string {
	return ""
}
