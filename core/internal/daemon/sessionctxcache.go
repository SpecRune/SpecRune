package daemon

import (
	"path/filepath"
	"sync"
	"time"

	"specrune/internal/trellis"
)

// 会话上下文缓存的三个常量。它们的取值不是随手写的，每个都对应一个实测事实。
const (
	// SessionCtxTTL 是缓存条目的存活上限。
	//
	// 为什么需要 TTL：watcher 只盯 `.trellis/`，而 volatile 段里含 GIT STATUS
	// ——改源码文件不会触发它。没有 TTL 的话，「工作区有未提交改动」这条信息
	// 会一直停在缓存那一刻，直到 `.trellis/` 下恰好有变动才被刷新。
	// 1s 的取舍：一次模型调用内部可能触发多次 context 请求（工具循环），
	// 1s 足以把它们收敛成一次 git；而跨轮次（秒级）大多自然过期，
	// 保证「刚刚改了什么」不会晚于一轮才进上下文。
	SessionCtxTTL = time.Second

	// SessionCtxMaxEntries 是条目数上限。守护进程跨仓库常驻，条目按
	// (repoRoot, contextKey) 增长，不封顶就是 §8 那条「长跑后无界增长」
	// 的又一个实例。超出时按插入顺序淘汰最旧的。
	SessionCtxMaxEntries = 256
)

// sessionCtxEntry 是一条缓存。
type sessionCtxEntry struct {
	ctx       *trellis.SessionContext
	expiresAt time.Time
	seq       uint64 // 插入序号，用于超限时淘汰最旧
}

// sessionCtxCache 缓存 BuildSessionContext 的结果。
//
// 失效有两条路，缺一不可：
//   - **事件失效（快路径）**：所有状态变更都经 broadcastStateChanged 收口
//     （watcher 事件与任务写操作都在那里汇流），按 RepoRoot 精确清掉该仓库的
//     全部条目。任务指针、任务文件、journal 的变化走这条路。
//   - **TTL 失效（兜底）**：GIT STATUS 的变化 watcher 看不见（它只盯
//     `.trellis/`），由 TTL 兜住。
//
// 为什么不做「永久缓存 + 只靠事件失效」：那会让 volatile 段里的 git 状态
// 在改源码后长期陈旧——而那正是模型最需要准确的一段。
type sessionCtxCache struct {
	mu      sync.Mutex
	entries map[string]*sessionCtxEntry
	seq     uint64
	ttl     time.Duration
}

func newSessionCtxCache(ttl time.Duration) *sessionCtxCache {
	return &sessionCtxCache{entries: map[string]*sessionCtxEntry{}, ttl: ttl}
}

// cacheKey 用 NUL 分隔，避免 (root, key) 的拼接歧义：路径里理论上可以出现
// 任意字符，但 contextKey 不会含 NUL，反过来也不会。
func sessionCtxCacheKey(repoRoot, contextKey string) string {
	return filepath.Clean(repoRoot) + "\x00" + contextKey
}

func (c *sessionCtxCache) get(repoRoot, contextKey string) (*trellis.SessionContext, bool) {
	if c == nil {
		return nil, false
	}
	key := sessionCtxCacheKey(repoRoot, contextKey)
	now := time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if now.After(e.expiresAt) {
		delete(c.entries, key)
		return nil, false
	}
	return e.ctx, true
}

func (c *sessionCtxCache) put(repoRoot, contextKey string, ctx *trellis.SessionContext) {
	if c == nil || ctx == nil {
		return
	}
	key := sessionCtxCacheKey(repoRoot, contextKey)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	c.entries[key] = &sessionCtxEntry{
		ctx:       ctx,
		expiresAt: time.Now().Add(c.ttl),
		seq:       c.seq,
	}
	if len(c.entries) <= SessionCtxMaxEntries {
		return
	}
	// 超限：淘汰最旧的一条。守护进程长跑且条目数持续增长时，这条路径会被走到，
	// 所以它必须是 O(n) 里最朴素的那种——256 条扫一遍是微秒级，不值得优化。
	var oldestKey string
	var oldestSeq uint64
	first := true
	for k, e := range c.entries {
		if first || e.seq < oldestSeq {
			oldestKey, oldestSeq, first = k, e.seq, false
		}
	}
	if !first {
		delete(c.entries, oldestKey)
	}
}

// invalidateRepo 清掉某仓库的全部条目。
//
// 键是 "cleanPath\x00contextKey"，所以前缀匹配到 NUL 为止即命中该仓库。
// 遍历而不是维护 repo→keys 索引：条目上限 256，遍历成本可忽略，而索引会引入
// 两处状态不一致的可能。
func (c *sessionCtxCache) invalidateRepo(repoRoot string) {
	if c == nil {
		return
	}
	prefix := filepath.Clean(repoRoot) + "\x00"

	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(c.entries, k)
		}
	}
}
