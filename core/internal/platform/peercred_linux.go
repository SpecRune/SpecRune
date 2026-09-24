//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package platform

import (
	"golang.org/x/sys/unix"
)

// peerIdentityFromFD 用 SO_PEERCRED 取对端身份（Linux / BSD）。
func peerIdentityFromFD(fd uintptr) (PeerIdentity, error) {
	cred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return PeerIdentity{}, err
	}
	return PeerIdentity{UID: cred.Uid, Supported: true}, nil
}

// currentUID 返回本进程的有效用户 ID。
func currentUID() uint32 {
	return uint32(unix.Geteuid())
}
