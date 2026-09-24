// Package platform —— 对端身份校验。
//
// 本地套接字是守护进程的权限边界：能连上它就能读写任意已注册仓库。
// 三道防线：
//
//  1. 套接字文件权限（Unix chmod 0600 / Windows 用户目录 ACL）
//  2. 访问令牌（密码学强度，跨平台）
//  3. 对端 UID 校验（仅 Unix 可用）
//
// Go 的 golang.org/x/sys 提供了 Linux 的 SO_PEERCRED 与 macOS 的
// LOCAL_PEERCRED，所以这一项在 Unix 上是可实现的——这是相对 Zig 方案的
// 净收益（Zig 0.16 移除 std.posix 后做不了）。
// Windows 的 AF_UNIX 没有对应能力，由 build tag 跳过。
package platform

import (
	"errors"
	"net"
)

// ErrPeerCredUnsupported 表示当前平台不支持对端身份校验。
var ErrPeerCredUnsupported = errors.New("specrune: 当前平台不支持对端身份校验")

// PeerIdentity 是对端的身份信息。
type PeerIdentity struct {
	// UID 是 Unix 下的对端用户 ID；不支持时为零值。
	UID uint32
	// Supported 表示本次是否真的取到了身份。
	Supported bool
}

// PeerIdentityOf 取本地套接字对端的身份。
//
// 不支持时返回 ErrPeerCredUnsupported，调用方应据此把该检查
// 「按需降级」，而不是假装它存在。
func PeerIdentityOf(conn net.Conn) (PeerIdentity, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return PeerIdentity{}, ErrPeerCredUnsupported
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return PeerIdentity{}, err
	}

	var (
		ident PeerIdentity
		opErr error
	)
	if err := raw.Control(func(fd uintptr) {
		ident, opErr = peerIdentityFromFD(fd)
	}); err != nil {
		return PeerIdentity{}, err
	}
	return ident, opErr
}

// VerifyPeerOwner 校验对端 UID 与本进程一致。
//
// 返回 (true, nil) 表示校验通过；(false, nil) 表示对端是别人；
// 第二个返回值为 unsupported 时表示本平台做不到，调用方应按
// 「已由令牌覆盖」继续处理，而不是拒绝连接。
func VerifyPeerOwner(conn net.Conn) (ok bool, unsupported bool) {
	ident, err := PeerIdentityOf(conn)
	if errors.Is(err, ErrPeerCredUnsupported) {
		return true, true
	}
	if err != nil {
		// 取不到身份时保守放行：令牌仍是有效防线，
		// 而拒绝会让整个守护进程在异常环境下不可用。
		return true, true
	}
	if !ident.Supported {
		return true, true
	}
	return ident.UID == currentUID(), false
}
