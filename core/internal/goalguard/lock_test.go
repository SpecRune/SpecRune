//go:build darwin || linux

package goalguard

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestBoundedWaitDoesNotStealLock(t *testing.T) {
	dir := t.TempDir()
	owner := must(os.Open(dir))
	defer func() { _ = owner.Close() }()
	observer := must(os.Open(dir))
	defer func() { _ = observer.Close() }()
	waitLock(owner, 0)
	func() {
		defer func() {
			if !strings.Contains(fmt.Sprint(recover()), "timed out") {
				t.Fatal("lock contention did not stop the request")
			}
		}()
		waitLock(observer, time.Millisecond)
	}()
	if syscall.Flock(int(observer.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != syscall.EWOULDBLOCK {
		t.Fatal("lost lock")
	}
	check(owner.Close())
	waitLock(observer, time.Second)
}

func TestStrictReceipts(t *testing.T) {
	for _, raw := range []string{`{"a":1,"a":2}`, `{"a":{"b":2,"b":3}}`, `{} {}`, `[]`, `{"a":true} garbage`, string([]byte{0xff})} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted %q", raw)
				}
			}()
			decode([]byte(raw))
		}()
	}
	value := decode([]byte(`{"serial":18446744073709551615}`))
	if !equal(value["serial"], ^uint64(0)) {
		t.Fatal("lost precision on directory identifier")
	}
}
