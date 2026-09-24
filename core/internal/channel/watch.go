package channel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"specrune/internal/jscompat"
)

// WatchPollInterval 是安全轮询间隔。
//
// 文件系统事件通知在几个真实场景下会丢：Windows 的 ReadDirectoryChangesW
// 缓冲区溢出、网络盘、macOS 上对刚被 rename 进来的目录。这些丢失不会报错，
// 只会让「等一条消息」永远等下去。所以通知只当延迟优化，正确性由这个轮询
// 保证——它同时也是上游的做法。
const WatchPollInterval = 200 * time.Millisecond

// WatchOptions 是监听参数。
type WatchOptions struct {
	// FromStart 为真时从文件头开始，先把已有事件交给 emit 再续尾。
	// 首次接管 supervisor 收件箱时用。
	FromStart bool
	// SinceSeq 与 FromStart 类似，但跳过 seq <= SinceSeq 的事件。supervisor
	// 收件箱 watcher 重启时用，免得重放已经处理过的消息。
	SinceSeq *Seq
	// Signal 被关闭即停止监听。nil 表示不设外部停止条件。
	Signal <-chan struct{}
}

type watchProgress struct {
	byteOffset int64
	// carry 是被切到一半的**最后一行**（不含换行）。
	carry string
	// pending 是被扣下的、构成不完整 UTF-8 序列的尾部字节。
	//
	// 这个字段对应 Node 的 StringDecoder：一次读到的块可能正好把「中」字的
	// 三个字节切成 2+1，此时不能立刻把前两个字节解成 U+FFFD——下一个块会
	// 补上第三个字节。少了这一层，一段中文每跨一次读边界就会多一个替换
	// 字符，而替换字符会跟着事件一起写进日志。
	pending []byte
}

func (p *watchProgress) reset() {
	p.byteOffset = 0
	p.carry = ""
	p.pending = nil
}

// readNewEvents 读出 [byteOffset, EOF) 之间新出现的完整事件行。
func readNewEvents(filePath string, state *watchProgress) []Event {
	info, err := os.Stat(filePath)
	if err != nil {
		// 文件被删了（例如 `--force` 重建）——把游标归零，这样文件重新
		// 出现时我们会从 0 开始重扫，而不是从那个已经不存在的偏移量继续。
		state.reset()
		return nil
	}
	if info.Size() < state.byteOffset {
		// 被截断 / 轮转 / 替换——从 0 重扫，否则截断之后的事件会永久丢失。
		state.reset()
	}
	if info.Size() <= state.byteOffset {
		return nil
	}

	f, err := os.Open(filePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	length := info.Size() - state.byteOffset
	buf := make([]byte, length)
	n, err := f.ReadAt(buf, state.byteOffset)
	if err != nil && n == 0 {
		return nil
	}
	buf = buf[:n]
	state.byteOffset += int64(n)

	combined := buf
	if len(state.pending) > 0 {
		combined = append(append([]byte(nil), state.pending...), buf...)
		state.pending = nil
	}
	if hold := incompleteUTF8SuffixLen(combined); hold > 0 {
		state.pending = append([]byte(nil), combined[len(combined)-hold:]...)
		combined = combined[:len(combined)-hold]
	}

	text := state.carry + jscompat.DecodeUTF8Lossy(combined)
	lines := strings.Split(text, "\n")
	if len(lines) > 0 {
		state.carry = lines[len(lines)-1]
		lines = lines[:len(lines)-1]
	}

	var events []Event
	for _, line := range lines {
		t := jscompat.Trim(line)
		if t == "" {
			continue
		}
		ev, ok := parseEventLine(t)
		if !ok {
			// 坏行跳过——正在被别的进程写入时读到半行是正常的。
			continue
		}
		events = append(events, ev)
	}
	return events
}

// incompleteUTF8SuffixLen 返回 b 尾部「可能是不完整 UTF-8 序列」的字节数。
//
// 只有当尾部确实是一条合法序列的**开头**（首字节合法、已到的续字节也都合法、
// 只是数量不够）时才返回非零。真正的非法字节不扣留——它们应当立刻变成
// U+FFFD，而不是等到下一次读也凑不齐才一起吐出来。
func incompleteUTF8SuffixLen(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	// 一个序列最长 4 字节，所以最多往前找 3 个字节。
	limit := 3
	if len(b) < limit {
		limit = len(b)
	}
	for back := 1; back <= limit; back++ {
		i := len(b) - back
		c := b[i]
		if c < 0x80 {
			return 0 // ASCII 收尾，不可能是不完整序列
		}
		if c < 0xC0 {
			continue // 续字节，继续往前找首字节
		}
		// 找到首字节了。
		var need int
		var lo, hi byte
		switch {
		case c >= 0xC2 && c <= 0xDF:
			need, lo, hi = 1, 0x80, 0xBF
		case c == 0xE0:
			need, lo, hi = 2, 0xA0, 0xBF
		case c >= 0xE1 && c <= 0xEC:
			need, lo, hi = 2, 0x80, 0xBF
		case c == 0xED:
			need, lo, hi = 2, 0x80, 0x9F
		case c >= 0xEE && c <= 0xEF:
			need, lo, hi = 2, 0x80, 0xBF
		case c == 0xF0:
			need, lo, hi = 3, 0x90, 0xBF
		case c >= 0xF1 && c <= 0xF3:
			need, lo, hi = 3, 0x80, 0xBF
		case c == 0xF4:
			need, lo, hi = 3, 0x80, 0x8F
		default:
			return 0 // 非法首字节，不扣留
		}
		if back-1 >= need {
			return 0 // 已经凑够了
		}
		// 检查已经到手的续字节是否都合法。
		for k := 1; k < back; k++ {
			d := b[i+k]
			ok := false
			if k == 1 {
				ok = d >= lo && d <= hi
			} else {
				ok = d >= 0x80 && d <= 0xBF
			}
			if !ok {
				return 0
			}
		}
		return back
	}
	return 0
}

func parseEventLine(line string) (Event, bool) {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		return nil, false
	}
	return Event(parsed), true
}

// WatchEvents 监听 channel 的 events.jsonl，把匹配的事件逐个交给 emit。
//
// emit 返回 false 表示调用方要求停止。Signal 被关闭、或 emit 要求停止时
// 正常返回。
//
// 三种起始模式：
//   - 默认（从现在开始）：从文件尾开始。`wait` 用它，免得上一轮的 `done`
//     立刻把一次新的等待解开。
//   - FromStart：从偏移量 0 开始，先把已有事件吐完再续尾。
//   - SinceSeq=N：等于 FromStart 但跳过 seq <= N 的事件。
func WatchEvents(ref Ref, filter EventFilter, opts WatchOptions, emit func(Event) bool) error {
	if err := EnsureChannelDir(ref); err != nil {
		return err
	}
	file := ref.EventsPath()

	var initialOffset int64
	if !opts.FromStart && opts.SinceSeq == nil {
		if info, err := os.Stat(file); err == nil {
			initialOffset = info.Size()
		}
	}
	state := &watchProgress{byteOffset: initialOffset}

	// 文件系统通知：只是延迟优化，任何失败都退化成纯轮询。
	wake := make(chan struct{}, 1)
	notify := func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	var watcher *fsnotify.Watcher
	if w, err := fsnotify.NewWatcher(); err == nil {
		if err := w.Add(ref.Dir); err == nil {
			watcher = w
		} else {
			_ = w.Close()
		}
	}
	var watchEvents chan fsnotify.Event
	var watchErrs chan error
	if watcher != nil {
		watchEvents, watchErrs = watcher.Events, watcher.Errors
		defer watcher.Close()
	}

	go func() {
		for {
			select {
			case _, ok := <-watchEvents:
				if !ok {
					return
				}
				notify()
			case _, ok := <-watchErrs:
				if !ok {
					return
				}
				// 通知管道出问题不是致命错误——轮询还在。
				notify()
			}
		}
	}()

	ticker := time.NewTicker(WatchPollInterval)
	defer ticker.Stop()

	for {
		if opts.Signal != nil {
			select {
			case <-opts.Signal:
				return nil
			default:
			}
		}

		for _, ev := range readNewEvents(file, state) {
			if opts.SinceSeq != nil {
				if n, ok := ev.Seq(); ok && n <= *opts.SinceSeq {
					continue
				}
			}
			if !MatchesEventFilter(ev, filter) {
				continue
			}
			if !emit(ev) {
				return nil
			}
		}

		select {
		case <-wake:
		case <-ticker.C:
		case <-opts.Signal:
			return nil
		}
	}
}

// ---- 便利包装 ----------------------------------------------------------------

// ListChannelNamesInProject 列出某个桶里全部合法的 channel 名（已排序）。
//
// 名字非法的历史目录被跳过而不是报错：它们永远不可能是合法 channel，而
// 让路径校验在发现过程中抛错会把整次监听打断。
func ListChannelNamesInProject(project string) []string {
	entries, err := os.ReadDir(ProjectDir(project))
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		// 跳过项目桶标记与保留目录，以及名字非法的历史目录。
		if name == bucketMarker || !IsSafeName(name) {
			continue
		}
		if !entry.IsDir() {
			continue
		}
		if fileExists(filepath.Join(ProjectDir(project), name, "events.jsonl")) {
			out = append(out, name)
		}
	}
	sortStrings(out)
	return out
}
