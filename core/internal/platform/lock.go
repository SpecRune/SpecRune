package platform

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Lock 是用 O_CREATE|O_EXCL 实现的跨平台互斥文件锁。
//
// 为什么不用 flock：Windows 与 Unix 的 flock 语义不一致，而 Go 标准库
// 没有跨平台封装。O_EXCL 的创建语义在三个平台上都是原子的，足够覆盖
// 本项目唯一的用途——「清理残留套接字」这段极短的临界区。
type Lock struct {
	path string
	held bool
}

type lockPayload struct {
	PID       int    `json:"pid"`
	CreatedAt string `json:"createdAt"`
}

// AcquireLock 尝试获取锁文件，失败时返回 nil（表示别人持有）。
func AcquireLock(path string) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("创建锁文件失败 %s: %w", path, err)
	}
	payload, _ := json.Marshal(lockPayload{
		PID:       os.Getpid(),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	_, _ = f.Write(payload)
	_ = f.Close()
	return &Lock{path: path, held: true}, nil
}

// AcquireLockWithStaleRecovery 在锁被一个已经不存在的进程持有时回收它。
//
// 崩溃会留下锁文件，若不回收就会永久阻塞启动。
func AcquireLockWithStaleRecovery(path string, staleAfter time.Duration) (*Lock, error) {
	lk, err := AcquireLock(path)
	if err != nil || lk != nil {
		return lk, err
	}

	if !isStaleLock(path, staleAfter) {
		return nil, nil
	}
	// 回收：先删再抢，中间可能被别人抢到，那就正常返回 nil
	if err := os.Remove(path); err != nil {
		return nil, nil
	}
	return AcquireLock(path)
}

func isStaleLock(path string, staleAfter time.Duration) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		// 读不到就按过期处理：一个不可读的锁文件没有任何用处
		return true
	}
	var p lockPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return true
	}
	if p.PID > 0 && !processAlive(p.PID) {
		return true
	}
	if t, err := time.Parse(time.RFC3339, p.CreatedAt); err == nil {
		if staleAfter > 0 && time.Since(t) > staleAfter {
			return true
		}
	}
	return false
}

// Release 释放锁。重复调用安全。
func (l *Lock) Release() {
	if l == nil || !l.held {
		return
	}
	_ = os.Remove(l.path)
	l.held = false
}

// WritePid 把当前进程 pid 写入文件。
func WritePid(path string) error {
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o600)
}

// ReadPid 读取 pid 文件中的进程号。
func ReadPid(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return 0, fmt.Errorf("pid 文件内容非法 %s: %w", path, err)
	}
	return pid, nil
}

// EnsureToken 读取或生成访问令牌。
//
// 令牌是本地套接字的主要防线：它是密码学强度的秘密，严格强于
// 同机 UID 比对（后者只在本机多用户场景下才有意义）。
func EnsureToken(path string) (string, error) {
	if raw, err := os.ReadFile(path); err == nil {
		if tok := strings.TrimSpace(string(raw)); tok != "" {
			return tok, nil
		}
	}
	tok, err := randomToken()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(tok), 0o600); err != nil {
		return "", fmt.Errorf("写入令牌失败 %s: %w", path, err)
	}
	return tok, nil
}

// ReadToken 只读取已有令牌，不存在则返回空串。
func ReadToken(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
