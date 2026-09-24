//go:build windows || js || wasip1 || plan9

package platform

// peerIdentityFromFD 在 Windows 上不可用。
//
// Windows 的 AF_UNIX 没有 SO_PEERCRED 的对应能力：GetNamedPipeClientProcessId
// 只对真正的命名管道句柄有效，而 Go 的 net.UnixConn 走的是 AFD，不是命名管道。
// 该检查因此按需降级，由「用户目录 ACL + 访问令牌」覆盖。
func peerIdentityFromFD(fd uintptr) (PeerIdentity, error) {
	return PeerIdentity{}, ErrPeerCredUnsupported
}

// currentUID 在 Windows 上没有 UID 概念。
func currentUID() uint32 { return 0 }
