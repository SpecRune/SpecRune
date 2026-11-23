package specrune

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// =============================================================================
// 注入快照
// =============================================================================
//
// 快照回答三个上游无法回答的问题：
//
//  1. 这一轮到底注入了什么？（Block 是逐字节的原文）
//  2. 为什么某个规范没被注入？（Dropped 带原因，Limits 带预算）
//  3. 上一轮的注入块变了吗？（Hash + Stable，直接对应前缀缓存是否失效）
//
// 落盘位置在 `.specrune/.state/` 这个自有命名空间里：整目录删除都不会
// 影响规范与任务，所以它是「可丢弃的观测数据」，而不是状态。

const (
	// SnapshotIndexVersion 是索引格式版本。
	SnapshotIndexVersion = 1
	// MaxSnapshotIndex 是索引里保留的条目上限（超出后淘汰最旧）。
	//
	// req:architecture#daemon-lifecycle-retired 与 req:engineering#risk-and-open-items 定的是「单仓库快照保留最近 50 份」，对齐这个数而不
	// 是给一个更宽松的值是有意的：快照是可丢弃的观测数据，它的价值集中在
	// 最近几轮（解释这一轮为什么注入/没注入某条规范），攒到几百份只会让
	// 看板变慢、让真正该看的那几条淹没在列表里。
	MaxSnapshotIndex = 50
	// MaxSnapshotFiles 是磁盘上保留的快照文件上限。
	MaxSnapshotFiles = 50
)

// 快照来源类型（req:injection-runtime#per-round-session-snapshot）：区别「子代理实际收到的上下文」与「逐轮注入的稳定段」。
const (
	// SnapshotKindSubagent 是 context.compile 在编译成功处落的子代理快照（req:injection-chain#injection-snapshot）。
	SnapshotKindSubagent = "subagent"
	// SnapshotKindSession 是逐轮注入稳定段在字节变化时落的会话快照（req:injection-runtime#per-round-session-snapshot）。
	SnapshotKindSession = "session"
)

// SnapshotEntry 是一条被选中并注入的规范/研究文件。
type SnapshotEntry struct {
	// Kind=navigation means only a path/title was delivered; absent means body.
	Kind   string `json:"kind,omitempty"`
	File   string `json:"file"`
	Reason string `json:"reason"`
	// Source 取 manifest | artifact | scope | guide | directory
	Source string `json:"source"`
	Bytes  int    `json:"bytes"`
	// Truncated 表示该文件因单文件上限被截断
	Truncated bool `json:"truncated,omitempty"`
	// Appendix 记录「末段附录被切出、未注入」这一事实；没有附录时不写这个键，
	// 与 Dropped（没读到）和 Truncated（预算裁剪）区分开。
	Appendix *SnapshotAppendix `json:"appendix,omitempty"`
}

// SnapshotAppendix 是被切出的附录段的段级事实。行号是全文 1-based、含 frontmatter 的绝对行号，
// 不是相对段落的 0-based 偏移——子代理要拿它直接 `read <path>:start-end`。
type SnapshotAppendix struct {
	StartLine int `json:"startLine"`
	EndLine   int `json:"endLine"`
	Bytes     int `json:"bytes"`
	// Reason 取 appendix-deferred（切出未注入）。未切分的情形只发告警，不挂事实。
	Reason string `json:"reason"`
}

// DroppedEntry 是一条被裁掉的候选，附带被裁原因。
//
// 上游在这里是黑盒：规范没被注入时只能靠猜。这份「为什么没被选中」
// 是本项目最核心的差异化——它把注入过程从「结果」变成了「可解释的结果」。
type DroppedEntry struct {
	Kind   string `json:"kind,omitempty"`
	File   string `json:"file"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Bytes  int    `json:"bytes"`
}

// SnapshotMeta 是快照的元信息（不含正文）。
type SnapshotMeta struct {
	ID string `json:"id"`
	// Kind 区分快照来源：subagent（context.compile）或 session（逐轮稳定段，req:injection-runtime#per-round-session-snapshot）。
	// 旧记录无此字段，读取时按 subagent 处理，不重写旧文件。
	Kind         string `json:"kind,omitempty"`
	RepoRoot     string `json:"repoRoot"`
	TaskRef      string `json:"taskRef,omitempty"`
	TaskName     string `json:"taskName,omitempty"`
	Agent        string `json:"agent,omitempty"`
	ContextKey   string `json:"contextKey,omitempty"`
	CreatedAt    string `json:"createdAt"`
	Bytes        int    `json:"bytes"`
	EntryCount   int    `json:"entryCount"`
	DroppedCount int    `json:"droppedCount"`
	// Stable 表示本次注入块与上一轮逐字节相同
	Stable bool `json:"stable"`
	// Hash 是注入块内容的 sha256，用于跨会话比较字节稳定性
	Hash string `json:"hash"`
}

// DiffLine 是快照 diff 的一行。
type DiffLine struct {
	Kind string `json:"kind"` // add | del | same
	Text string `json:"text"`
}

// SnapshotDiff 是两份快照的差异。
type SnapshotDiff struct {
	From        SnapshotMeta `json:"from"`
	To          SnapshotMeta `json:"to"`
	Lines       []DiffLine   `json:"lines"`
	AddedFiles  []string     `json:"addedFiles"`
	RemovedFls  []string     `json:"removedFiles"`
	FirstDiffAt int          `json:"firstDiffAt"`
	Identical   bool         `json:"identical"`
}

// SnapshotRecord 是一份完整快照（元信息 + 正文 + 取舍明细）。
type SnapshotRecord struct {
	Meta    SnapshotMeta    `json:"meta"`
	Block   string          `json:"block"`
	Entries []SnapshotEntry `json:"entries"`
	Dropped []DroppedEntry  `json:"dropped"`
	// Warnings 是本次编译的告警（清单读不到、快照落盘失败等）。
	//
	// 为什么不能只留在返回值：告警只走 stderr，而 stderr 进不了任何会话——子代理
	// 只会以为自己拿到了完整的规范上下文（上游 #573）。落盘是唯一能让「这次编译
	// 出过什么问题」在事后仍可被回答的地方，与 Entries/Dropped 同一职责（答「为什么」）。
	// omitempty：绝大多数编译没有告警，不该给每份快照都添一个空数组。
	Warnings []string `json:"warnings,omitempty"`
	// Limits 记录本次编译生效的三个预算上限，让事后能复算
	Limits map[string]int `json:"limits,omitempty"`
}

// snapshotIndex 是快照的轻量索引。
type snapshotIndex struct {
	Version int               `json:"version"`
	Latest  map[string]string `json:"latest"`
	Items   []SnapshotMeta    `json:"items"`
}

var snapshotMu sync.Mutex

// NewSnapshotID 生成一个按时间可排序的快照 ID。
func NewSnapshotID() string {
	var buf [3]byte
	_, _ = rand.Read(buf[:])
	return time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(buf[:])
}

func snapshotsDir(repoRoot string) string {
	return filepath.Join(SpecruneDir(repoRoot), DirSnapshots)
}

func snapshotPath(repoRoot, id string) string {
	return filepath.Join(snapshotsDir(repoRoot), id+".json")
}

func snapshotIndexPath(repoRoot string) string {
	return filepath.Join(snapshotsDir(repoRoot), "index.json")
}

// snapshotIndexLockPath 返回快照索引的跨进程锁文件路径。
//
// 与索引同目录、名字带 .lock：pruneSnapshotFiles 只认 `.json` 后缀，不会误删它。
func snapshotIndexLockPath(repoRoot string) string {
	return filepath.Join(snapshotsDir(repoRoot), "index.json.lock")
}

// snapshotIndexLockWait / Poll 是跨进程索引锁的重试预算与间隔。
//
// 快照索引写是高频热路径（每轮注入都可能落一份会话快照），被活进程持有时
// 短暂重试而不是像消融那样直接失败——直接失败会平白丢掉观测数据。重试有界，
// 超时后按错误返回，调用方按 fail-soft 处理（不阻断注入）。
//
// 预算取秒级：活进程的索引写是毫秒级，重试只需覆盖「另一个写入者正在写」的
// 窗口与「刚建好尚未写完 pid」的空文件竞态。取太长的唯一后果是——崩溃残留的
// 年轻锁会让每次写盘空等整个预算，而那是 fail-soft 也不该有的代价。
//
// poll 取毫秒级（而不是秒级）：持有者两次写之间会释放锁去做正文落盘，那个空闲
// 窗口只有毫秒级；轮询间隔若比它还长，等待方会一次次错过窗口，被持有方的紧循环
// 饿住——机器有负载时尤其明显（实测：整套测试并行跑时 10ms 轮询会把一个写入者
// 饿过 2s 预算而误报失败）。轮询只在与别人争用时才发生，取小不会成为常态开销。
const (
	snapshotIndexLockWait = 3 * time.Second
	snapshotIndexLockPoll = 2 * time.Millisecond
)

// snapshotIndexLockStaleAge 是快照索引锁的残留阈值。
//
// 与消融锁（ablationLockStaleAge = 1 小时）共用同一套获取/回收纪律，但阈值
// **单列**：年龄只**挡**回收（回收仍要求存活探测先说「持锁者已死」），所以它
// 唯一决定的量是「进程崩溃后残留锁多久才能被回收」。消融取 1 小时是因为它的
// 正常时长是分钟级；快照索引写是毫秒级，沿用 1 小时意味着崩溃后最长一小时里
// 每次写盘都空等 2 秒预算再 fail-soft 失败——代价与收益完全不成比例。
//
// 取 2 分钟：相对毫秒级的正常持锁时长有百倍以上余量，又把崩溃恢复从「一小时」
// 压到「两分钟」。它仍是纯兜底——存活探测正常时永远轮不到它触发回收。
const snapshotIndexLockStaleAge = 2 * time.Minute

// withSnapshotIndexLock 把快照索引的 read-modify-write 纳入**跨进程**互斥。
//
// snapshotMu 只在进程内生效：两个 specrune 进程并发编译同一仓库时，索引的
// read-modify-write 会互相覆盖整份索引，后写者丢掉前写者的 Items/Latest
// 条目——而 Latest 残留键的后果是「稳定性比较悄悄从头开始」的静默误判。
//
// 锁沿用本仓已有的消融项目锁纪律（O_EXCL + pid/令牌 + 年龄闸门，见
// ablationstore.go 的 acquireLockFile），不另造更弱的协议；只有残留阈值按快照
// 的高频特性取更短的值（见 snapshotIndexLockStaleAge）。持锁范围仅限
// 「读 → 改 → 写」，快照正文的写入不进锁（文件名唯一，天然无冲突）。
func withSnapshotIndexLock(repoRoot string, fn func() error) error {
	lockFile := snapshotIndexLockPath(repoRoot)
	if err := os.MkdirAll(filepath.Dir(lockFile), 0o755); err != nil {
		return err
	}
	deadline := time.Now().Add(snapshotIndexLockWait)
	for {
		err := acquireLockFile(lockFile, "快照索引写入", snapshotIndexLockStaleAge)
		if err == nil {
			defer releaseLockFile(lockFile)
			return fn()
		}
		if !errors.Is(err, errLockBusy) && !errors.Is(err, errLockYoung) {
			return err
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(snapshotIndexLockPoll)
	}
}

// latestKey 是同一来源同一身份的「最近一次」索引键。
//
// 会话快照按 contextKey 分命名空间（req:injection-runtime#per-round-session-snapshot），与子代理快照（taskRef|agent）互不覆盖：
// 两类快照的 Stable/Hash 比较基准本就不同，共用一个键会让它们互相串味。
func latestKey(kind, taskRef, agent, contextKey string) string {
	if kind == SnapshotKindSession {
		return "session|" + contextKey
	}
	if taskRef == "" {
		taskRef = "-"
	}
	return taskRef + "|" + agent
}

// SaveSnapshot 落盘一份快照并更新索引。
func SaveSnapshot(repoRoot string, rec *SnapshotRecord) error {
	if rec == nil || rec.Meta.ID == "" {
		return fmt.Errorf("快照缺少 ID")
	}
	snapshotMu.Lock()
	defer snapshotMu.Unlock()

	if err := EnsureSpecruneDirs(repoRoot); err != nil {
		return err
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(snapshotPath(repoRoot, rec.Meta.ID), append(data, '\n'), 0o644); err != nil {
		return err
	}

	// 索引的 read-modify-write 整段纳入跨进程互斥：snapshotMu 只管进程内，
	// 两个 specrune 进程并发编译同一仓库时会互相覆盖整份索引（见
	// withSnapshotIndexLock）。快照正文已落盘、文件名唯一，不进锁。
	if err := withSnapshotIndexLock(repoRoot, func() error {
		idx := readSnapshotIndex(repoRoot)
		idx.Version = SnapshotIndexVersion
		if idx.Latest == nil {
			idx.Latest = map[string]string{}
		}
		idx.Latest[latestKey(rec.Meta.Kind, rec.Meta.TaskRef, rec.Meta.Agent, rec.Meta.ContextKey)] = rec.Meta.ID

		// 最新在前，便于看板按时间倒序展示。
		//
		// 既有 ID **就地更新**而不顶到最前：稳定段连续多轮未变时会被反复标记
		// stable（markSnapshotStable），每次都顶到最前会把「哪一轮变了」的时序
		// 冲成一串标记轮次——那正是变化门当初要保住的信息。
		items := make([]SnapshotMeta, 0, len(idx.Items)+1)
		updated := false
		for _, m := range idx.Items {
			if m.ID == rec.Meta.ID {
				items = append(items, rec.Meta)
				updated = true
				continue
			}
			items = append(items, m)
		}
		if !updated {
			items = append([]SnapshotMeta{rec.Meta}, items...)
		}
		// 淘汰：索引裁到上限，同时删掉磁盘上被裁掉的文件，避免无限增长
		if len(items) > MaxSnapshotIndex {
			for _, m := range items[MaxSnapshotIndex:] {
				_ = os.Remove(snapshotPath(repoRoot, m.ID))
			}
			items = items[:MaxSnapshotIndex]
		}
		idx.Items = items
		// Latest 里指向已淘汰文件的键必须同步清掉。残留键的后果不是报错而是**静默
		// 误判**：loadLatestSnapshotMeta 读不到文件时返回 (nil, nil)，调用方据此
		// 认定「没有上一次」——「基准被淘汰」与「首次编译」在返回值上无法区分，
		// 稳定性比较于是悄悄从头开始（req:injection-runtime#per-round-session-snapshot）。
		pruneLatestKeys(&idx, items)

		enc, err := json.MarshalIndent(idx, "", "  ")
		if err != nil {
			return err
		}
		return WriteFileAtomic(snapshotIndexPath(repoRoot), append(enc, '\n'), 0o644)
	}); err != nil {
		return err
	}
	// 正文文件剪枝不进锁：它只按文件名把最旧的删到上限，既不读也不写索引，放在
	// 锁内只会无谓拉长持锁时间、加重跨进程争用（design.md：宁可缩短持锁范围）。
	// 幂等——两个进程并发剪同一批文件，后到的 os.Remove 拿到 ENOENT 而已。
	pruneSnapshotFiles(repoRoot)
	return nil
}

func readSnapshotIndex(repoRoot string) snapshotIndex {
	var idx snapshotIndex
	raw, err := os.ReadFile(snapshotIndexPath(repoRoot))
	if err != nil {
		return snapshotIndex{Version: SnapshotIndexVersion, Latest: map[string]string{}}
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		return snapshotIndex{Version: SnapshotIndexVersion, Latest: map[string]string{}}
	}
	if idx.Latest == nil {
		idx.Latest = map[string]string{}
	}
	return idx
}

// pruneLatestKeys 清掉 Latest 中指向已不在 items 里的键。
//
// Latest 是「最近一次」的指针，items 才是保留集合：指针比集合活得久，于是
// 淘汰后它会指向一个已被 os.Remove 的文件。必须同批清理，否则「基准被淘汰」
// 会被 loadLatestSnapshotMeta 读成「没有基准」，调用方拿 (nil, nil) 无从区分
// 两者——而它据此把本次编译判成首次（Stable=false），稳定性比较静默重置。
func pruneLatestKeys(idx *snapshotIndex, items []SnapshotMeta) {
	if len(idx.Latest) == 0 {
		return
	}
	alive := make(map[string]struct{}, len(items))
	for _, m := range items {
		alive[m.ID] = struct{}{}
	}
	for k, id := range idx.Latest {
		if _, ok := alive[id]; !ok {
			delete(idx.Latest, k)
		}
	}
}

// LoadSnapshot 读取一份完整快照。
func LoadSnapshot(repoRoot, id string) (*SnapshotRecord, error) {
	raw, err := os.ReadFile(snapshotPath(repoRoot, id))
	if err != nil {
		return nil, err
	}
	var rec SnapshotRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, fmt.Errorf("快照 %s 不是合法 JSON: %w", id, err)
	}
	return &rec, nil
}

// LoadLatestSnapshotMeta 返回同一任务同一角色最近一次子代理快照的元信息（req:injection-chain#injection-snapshot）。
//
// 读不到时返回 (nil, nil)：没有上一次是个正常状态（首次编译），
// 调用方据此认定 Stable=false，而不是报错。
func LoadLatestSnapshotMeta(repoRoot, taskRef, agent string) (*SnapshotMeta, error) {
	return loadLatestSnapshotMeta(repoRoot, latestKey("", taskRef, agent, ""))
}

// LoadLatestSessionSnapshotMeta 返回同一会话最近一份会话快照的元信息（req:injection-runtime#per-round-session-snapshot）。
//
// 与会话快照的 Latest 键同源；读不到时同样返回 (nil, nil)，调用方据此认定
// 「本次稳定段相对上一份发生了变化」并落盘。
func LoadLatestSessionSnapshotMeta(repoRoot, contextKey string) (*SnapshotMeta, error) {
	return loadLatestSnapshotMeta(repoRoot, latestKey(SnapshotKindSession, "", "", contextKey))
}

func loadLatestSnapshotMeta(repoRoot, key string) (*SnapshotMeta, error) {
	idx := readSnapshotIndex(repoRoot)
	id := idx.Latest[key]
	if id == "" {
		return nil, nil
	}
	for i := range idx.Items {
		if idx.Items[i].ID == id {
			return &idx.Items[i], nil
		}
	}
	// 索引里没有但 latest 指向它：退回直接读文件
	rec, err := LoadSnapshot(repoRoot, id)
	if err != nil {
		return nil, nil
	}
	return &rec.Meta, nil
}

// SaveSessionSnapshot 在逐轮注入稳定段字节变化时落一份会话快照（req:injection-runtime#per-round-session-snapshot）。
//
// 变化门是这里的全部意义：稳定段通常整会话不变，若每轮无条件落盘，50 份保留额度
// 会被同一份内容迅速填满，看板反而看不出「哪一轮变了」。与上一份 hash 相同即返回
// (nil, nil)，把逐轮热路径的写盘压到「每会话一次基线 + 偶发变化点」。
//
// 没有 contextKey 就不记：匿名会话会全部挤在同一个 Latest 键上互相覆盖，
// 那样的比较基准没有意义。
func SaveSessionSnapshot(repoRoot, contextKey, stableText, taskRef, taskName string) (*SnapshotMeta, error) {
	if contextKey == "" {
		return nil, nil
	}
	sum := sha256.Sum256([]byte(stableText))
	hash := hex.EncodeToString(sum[:])
	prev, err := LoadLatestSessionSnapshotMeta(repoRoot, contextKey)
	if err != nil {
		return nil, err
	}
	if prev != nil && prev.Hash == hash {
		return markSnapshotStable(repoRoot, prev.ID)
	}
	rec := &SnapshotRecord{
		Meta: SnapshotMeta{
			ID:         NewSnapshotID(),
			Kind:       SnapshotKindSession,
			RepoRoot:   repoRoot,
			TaskRef:    taskRef,
			TaskName:   taskName,
			ContextKey: contextKey,
			CreatedAt:  time.Now().UTC().Format(time.RFC3339),
			Bytes:      len(stableText),
			Hash:       hash,
			// 记录本身即「相对上一份发生了变化」，故 Stable 恒为 false（req:injection-runtime#round-snapshot-contract）。
			Stable: false,
		},
		Block: stableText,
	}
	if err := SaveSnapshot(repoRoot, rec); err != nil {
		return nil, err
	}
	return &rec.Meta, nil
}

// markSnapshotStable 把既有会话快照标成「本次核对未变化」。
//
// 为什么不直接返回 (nil, nil)：子代理路径有 Stable 字段可查，逐轮路径此前只能
// 靠「有没有新快照」反推前缀是否稳定——而那恰恰是唯一真正依赖 prompt 前缀缓存
// 的路径，最需要正面答案的地方反而只能间接推断（req:injection-runtime#per-round-session-snapshot）。
//
// 为什么不新建一份记录：50 份保留额度会被同一份内容迅速填满，看板上真正要回答
// 的「哪一轮变了」就被标记轮次淹了（见 MaxSnapshotIndex 的取舍）。就地改既有
// 记录的 stable 标记，两边都保住：正面可查，且不新增文件、不消耗额度、不打乱
// 「变化点」的时序（就地更新不打乱顺序由 SaveSnapshot 保证）。
func markSnapshotStable(repoRoot, id string) (*SnapshotMeta, error) {
	if id == "" {
		return nil, nil
	}
	rec, err := LoadSnapshot(repoRoot, id)
	if err != nil || rec == nil {
		// 基线读不到（已淘汰 / 文件缺失）：返回 nil 让调用方按「无基准」处理。
		// 这里不伪造一条 stable 记录——没有比较基准就没有「稳定」可言。
		return nil, nil
	}
	if rec.Meta.Stable {
		// 已经是稳定态，不必重写。逐轮命中这条正是 W2 想让前缀缓存健康度
		// 可查的常态路径，省掉一次无谓写盘。
		return &rec.Meta, nil
	}
	rec.Meta.Stable = true
	if err := SaveSnapshot(repoRoot, rec); err != nil {
		return nil, err
	}
	return &rec.Meta, nil
}

// ListSnapshots 返回快照元信息，最新在前。
func ListSnapshots(repoRoot string) []SnapshotMeta {
	idx := readSnapshotIndex(repoRoot)
	out := make([]SnapshotMeta, len(idx.Items))
	copy(out, idx.Items)
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// pruneSnapshotFiles 把磁盘上的快照正文文件裁到 MaxSnapshotFiles 份。
//
// 索引与磁盘是两份独立的真相，只裁索引不删文件会留下「索引里查不到、
// 磁盘上还在」的孤儿——它们会一直累积，而用户从看板上完全看不见这件事
// （看板读的是索引）。文件名自带 UTC 时间戳且字典序等于时间序，
// 直接排序取最旧的删即可，不需要读正文。
func pruneSnapshotFiles(repoRoot string) {
	dir := snapshotsDir(repoRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".json") || n == "index.json" {
			continue
		}
		names = append(names, n)
	}
	if len(names) <= MaxSnapshotFiles {
		return
	}
	sort.Strings(names)
	for _, n := range names[:len(names)-MaxSnapshotFiles] {
		_ = os.Remove(filepath.Join(dir, n))
	}
}

// =============================================================================
// 差异
// =============================================================================

// DiffSnapshots 比较两份快照。
//
// 行级 diff 用 LCS（最长公共子序列）。注入块的规模在数百行量级，
// O(n·m) 的内存与时间完全可接受，而这个场景下正确的 diff 比省内存重要：
// 「上一轮到底改了哪一行」是排查前缀缓存失效时的第一个问题。
func DiffSnapshots(from, to *SnapshotRecord) *SnapshotDiff {
	diff := &SnapshotDiff{}
	if from != nil {
		diff.From = from.Meta
	}
	if to != nil {
		diff.To = to.Meta
	}
	if from == nil || to == nil {
		return diff
	}

	a := strings.Split(from.Block, "\n")
	b := strings.Split(to.Block, "\n")

	fromFiles := map[string]bool{}
	for _, e := range from.Entries {
		fromFiles[e.File] = true
	}
	toFiles := map[string]bool{}
	for _, e := range to.Entries {
		toFiles[e.File] = true
	}
	for f := range toFiles {
		if !fromFiles[f] {
			diff.AddedFiles = append(diff.AddedFiles, f)
		}
	}
	for f := range fromFiles {
		if !toFiles[f] {
			diff.RemovedFls = append(diff.RemovedFls, f)
		}
	}
	sort.Strings(diff.AddedFiles)
	sort.Strings(diff.RemovedFls)

	// 快速路径：内容完全相同
	if from.Meta.Hash != "" && from.Meta.Hash == to.Meta.Hash {
		diff.Identical = true
		diff.FirstDiffAt = -1
		return diff
	}

	ops := lcsDiff(a, b)
	diff.FirstDiffAt = -1
	for _, op := range ops {
		diff.Lines = append(diff.Lines, op)
		if diff.FirstDiffAt < 0 && op.Kind != "same" {
			diff.FirstDiffAt = len(diff.Lines) - 1
		}
	}
	diff.Identical = diff.FirstDiffAt < 0
	return diff
}

func lcsDiff(a, b []string) []DiffLine {
	n, m := len(a), len(b)
	// dp[i][j] = a[i:] 与 b[j:] 的最长公共子序列长度
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var out []DiffLine
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, DiffLine{Kind: "same", Text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			out = append(out, DiffLine{Kind: "del", Text: a[i]})
			i++
		default:
			out = append(out, DiffLine{Kind: "add", Text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, DiffLine{Kind: "del", Text: a[i]})
	}
	for ; j < m; j++ {
		out = append(out, DiffLine{Kind: "add", Text: b[j]})
	}
	return out
}
