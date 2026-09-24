//go:build darwin

package platform

import (
	"golang.org/x/sys/unix"
)

// peerIdentityFromFD 用 LOCAL_PEERCRED 取对端身份（macOS）。
//
// 注意 macOS 用的不是 SO_PEERCRED，而是 SOL_LOCAL + LOCAL_PEERCRED，
// 返回结构是 Xucred 而非 Ucred。
func peerIdentityFromFD(fd uintptr) (PeerIdentity, error) {
	cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return PeerIdentity{}, err
	}
	return PeerIdentity{UID: cred.Uid, Supported: true}, nil
}

// currentUID 返回本进程的有效用户 ID。
func currentUID() uint32 {
	return uint32(unix.Geteuid())
}
