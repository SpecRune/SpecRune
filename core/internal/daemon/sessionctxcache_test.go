package daemon

import (
	"path/filepath"
	"testing"
	"time"

	"specrune/internal/trellis"
)

// 缓存测试用的两个仓库与两个会话键。键必须能区分，否则测不出「按仓库清」。
const (
	rootA = "/tmp/cache-test-root-a"
	rootB = "/tmp/cache-test-root-b"
	keyA  = "opencode_ses_a"
	keyB  = "opencode_ses_b"
)

// 会话上下文缓存的测试重点不是「能存能取」，而是**失效是否可靠**。
// 缓存脏了不会崩、不会报错，只会让模型看到过时的任务状态——属于静默出错，
// 所以每条断言都盯失效路径。

func TestSessionCtxCacheRoundTrip(t *testing.T) {
	c := newSessionCtxCache(time.Minute)
	if _, ok := c.get(rootA, keyA); ok {
		t.Fatal("空缓存不该命中")
	}
	want := &trellis.SessionContext{Status: "in_progress"}
	c.put(rootA, keyA, want)
	got, ok := c.get(rootA, keyA)
	if !ok {
		t.Fatal("写入后应命中")
	}
	if got != want {
		t.Errorf("应返回同一个 *SessionContext（渲染依赖指针一致），实际 %p vs %p", got, want)
	}
}

// TestSessionCtxCacheTTLExpires 钉住 TTL 失效。
//
// 失效模式：只靠事件失效而无 TTL，则「工作区有未提交改动」会一直停在缓存那一刻
// ——watcher 只盯 .trellis/，改源码文件根本不触发它。
func TestSessionCtxCacheTTLExpires(t *testing.T) {
	c := newSessionCtxCache(10 * time.Millisecond)
	c.put(rootA, keyA, &trellis.SessionContext{Status: "in_progress"})

	if _, ok := c.get(rootA, keyA); !ok {
		t.Fatal("TTL 未到应命中")
	}
	time.Sleep(30 * time.Millisecond)
	if _, ok := c.get(rootA, keyA); ok {
		t.Error("TTL 已过仍命中——GIT STATUS 会长期陈旧")
	}
	// 过期条目应被顺手删掉，不能占着名额。
	c.mu.Lock()
	n := len(c.entries)
	c.mu.Unlock()
	if n != 0 {
		t.Errorf("过期条目应被删除，实际残留 %d 条", n)
	}
}

// TestSessionCtxCacheInvalidateRepoIsScoped 钉住失效的仓库范围。
//
// 失效模式：清缓存时顺手清了别的仓库 → 多仓中控里另一个项目的注入凭空变空。
func TestSessionCtxCacheInvalidateRepoIsScoped(t *testing.T) {
	c := newSessionCtxCache(time.Minute)
	c.put(rootA, keyA, &trellis.SessionContext{})
	c.put(rootA, keyB, &trellis.SessionContext{})
	c.put(rootB, keyA, &trellis.SessionContext{})

	c.invalidateRepo(rootA)

	if _, ok := c.get(rootA, keyA); ok {
		t.Error("目标仓库的条目应被清掉")
	}
	if _, ok := c.get(rootA, keyB); ok {
		t.Error("目标仓库的第二个条目也应被清掉")
	}
	if _, ok := c.get(rootB, keyA); !ok {
		t.Error("不该清掉别的仓库的条目")
	}
}

// TestSessionCtxCacheInvalidateRepoPrefixHazard 钉住前缀匹配的边界。
//
// 失效模式：仓库 A 的路径是仓库 B 的路径前缀时，按前缀清会把 B 的条目一起清掉。
// 键用 NUL 作分隔正是为了这个——它不可能出现在路径里。
func TestSessionCtxCacheInvalidateRepoPrefixHazard(t *testing.T) {
	// /repo 与 /repo-two：/repo 是 /repo-two 的字符串前缀。
	repoA := filepath.Join(string(filepath.Separator), "repo")
	repoB := filepath.Join(string(filepath.Separator), "repo-two")

	c := newSessionCtxCache(time.Minute)
	c.put(repoA, keyA, &trellis.SessionContext{})
	c.put(repoB, keyA, &trellis.SessionContext{})

	c.invalidateRepo(repoA)

	if _, ok := c.get(repoA, keyA); ok {
		t.Error("目标仓库应被清空")
	}
	if _, ok := c.get(repoB, keyA); !ok {
		t.Error("前缀相同的另一个仓库被误清——NUL 分隔失效")
	}
}

// TestSessionCtxCacheBounded 钉住条目上限。
//
// 守护进程跨仓库常驻，不封顶就是 §8「长跑后无界增长」的又一个实例。
func TestSessionCtxCacheBounded(t *testing.T) {
	c := newSessionCtxCache(time.Minute)
	for i := range SessionCtxMaxEntries + 50 {
		c.put(rootA, keyA+string(rune('a'+i%26))+string(rune('a'+i/26)), &trellis.SessionContext{})
	}
	c.mu.Lock()
	n := len(c.entries)
	c.mu.Unlock()
	if n > SessionCtxMaxEntries {
		t.Errorf("条目数应被封顶在 %d，实际 %d", SessionCtxMaxEntries, n)
	}
}

// TestSessionCtxCacheNilSafe 钉住零值可用。
//
// Server 构造失败时 sessCtx 可能为 nil；缓存是加速器，不该因此 panic。
func TestSessionCtxCacheNilSafe(t *testing.T) {
	var c *sessionCtxCache
	c.put(rootA, keyA, &trellis.SessionContext{})
	c.invalidateRepo(rootA)
	if _, ok := c.get(rootA, keyA); ok {
		t.Error("nil 缓存不应命中")
	}
}
