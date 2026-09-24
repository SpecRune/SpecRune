package channel

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"specrune/internal/jscompat"
)

// Seq 是事件序号。
//
// 用 float64 而不是 int64：它是 JSON number，上游用 JS 的 number 处理它，
// 包括「有人手工把最后一行的 seq 改成 1.5，于是下一个事件是 2.5」这种看着
// 荒谬但确实成立的边界。换成整数会在这里静默截断，而截断的结果是**下一个
// 事件的 seq 与文件里已有的某个 seq 相同**——那正是这个模块存在的意义所要
// 防的事。
type Seq = float64

const (
	// readTailBytes 是读取文件尾部时先试的窗口大小。一条事件通常几百字节，
	// 4 KB 足够覆盖十几条，不必为了取一个数字去读几 MB 的日志。
	readTailBytes = 4096
	// tailScanChunk 是「文件末尾没有换行」时向前找换行的步长。
	tailScanChunk = 64 * 1024
)

var sidecarDigitsRe = regexp.MustCompile(`^[0-9]+$`)

// parseSidecar 解析侧车内容；缺失或非整数返回 ok=false。
func parseSidecar(text string) (Seq, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, false
	}
	// 拒绝前导 +/-/0x/空白的各种变体，只认纯数字。侧车是纯优化，宽进严出
	// 会让我们把一个被写坏的文件当成有效值，从而少分配 seq。
	if !sidecarDigitsRe.MatchString(trimmed) {
		return 0, false
	}
	n, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// readSidecar 读侧车；任何失败都当成「没有」。
func readSidecar(sidecarPath string) (Seq, bool) {
	data, err := os.ReadFile(sidecarPath)
	if err != nil {
		return 0, false
	}
	return parseSidecar(string(data))
}

// WriteSidecar 原子地写入侧车内容。
//
// 先写临时文件再 rename：侧车被读到「写了一半」是最糟的情形——`parseSidecar`
// 会拒绝它，于是退化成全量扫描，功能正确但每次写入都变慢。rename 在本地
// 文件系统上是原子的，这个窗口不存在。
func WriteSidecar(sidecarPath string, seq Seq) error {
	if err := os.MkdirAll(filepath.Dir(sidecarPath), 0o700); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d.%d", sidecarPath, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmp, []byte(formatSeq(seq)+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, sidecarPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// seqFromDecodedText 从已解码的文本里从后往前找第一个可用的 seq。
//
// 返回 ok=false 表示这一整段里没有任何一行带着合法的 number seq。
func seqFromDecodedText(text string) (Seq, bool) {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := jscompat.Trim(lines[i])
		if line == "" {
			continue
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}
		if n, ok := jscompat.Number(parsed["seq"]); ok {
			return n, true
		}
	}
	return 0, false
}

// readLastJSONLSeq 通过读文件尾部取出最后一个 seq，不把整个文件读进内存。
//
// 文件不存在或为空返回 0。文件有内容但取不出可用的 seq 时报错——猜一个值
// 的风险是分配到重复的 seq。
//
// 尾部窗口取不出 seq 时（最后一条事件跨越了窗口边界，或者每一行都坏了）
// 退回全量扫描。
func readLastJSONLSeq(jsonlPath string) (Seq, error) {
	f, err := os.Open(jsonlPath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return 0, nil
	}
	size := stat.Size()
	if size == 0 {
		return 0, nil
	}

	// 先试尾部。
	tailLen := size
	if tailLen > readTailBytes {
		tailLen = readTailBytes
	}
	buf := make([]byte, tailLen)
	// ReadAt 在读到文件尾时返回 io.EOF；这里以实际读到的字节数为准，理由与
	// Node 的 `bytesRead` 相同：stat 与 read 之间文件可能被写者改短，此时
	// 「读到的这一截」仍然是最新的数据，丢掉它反而会退回全量扫描。
	n, err := f.ReadAt(buf, size-tailLen)
	if err != nil && n == 0 {
		return 0, nil
	}
	buf = buf[:n]

	usable := buf
	if size > tailLen && len(buf) > 0 {
		// 窗口的第一行很可能被切掉了中间——从第一个换行之后开始用，
		// 免得把半条 JSON 当成坏行。
		if idx := indexByte(buf, 0x0a); idx >= 0 {
			usable = buf[idx+1:]
		} else {
			usable = nil
		}
	}
	if len(usable) > 0 {
		if found, ok := seqFromDecodedText(jscompat.DecodeUTF8Lossy(usable)); ok {
			return found, nil
		}
	}

	// 尾部没给出 seq——全量扫描。
	all, err := os.ReadFile(jsonlPath)
	if err != nil {
		return 0, nil
	}
	text := jscompat.DecodeUTF8Lossy(all)
	if n, ok := seqFromDecodedText(text); ok {
		return n, nil
	}
	for _, line := range strings.Split(text, "\n") {
		if jscompat.Trim(line) != "" {
			return 0, fmt.Errorf("Unable to recover channel seq from %s", jsonlPath)
		}
	}
	return 0, nil
}

func indexByte(b []byte, c byte) int {
	for i := range b {
		if b[i] == c {
			return i
		}
	}
	return -1
}

func lastIndexByte(b []byte, c byte) int {
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// TruncateIncompleteTail 在 events.jsonl 末尾停在半条记录上时（没有收尾换行
// ——ENOSPC 或追加途中被 SIGKILL）截到最后一个完整行。
//
// 一条完整记录是 stringify(event) 加一个换行，所以「缺收尾换行」就是撕裂信号。
// 完整但解析不了的行**不**动——那是文件中部损坏，不是尾部撕裂，把它截掉会
// 丢掉后面所有完好的事件。
//
// 调用方必须持有 channel 写锁。
func TruncateIncompleteTail(jsonlPath string) error {
	f, err := os.OpenFile(jsonlPath, os.O_RDWR, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return err
	}
	size := stat.Size()
	if size == 0 {
		return nil
	}

	last := make([]byte, 1)
	if _, err := f.ReadAt(last, size-1); err != nil {
		return err
	}
	if last[0] == 0x0a {
		return nil
	}

	offset := size
	for offset > 0 {
		start := offset - tailScanChunk
		if start < 0 {
			start = 0
		}
		length := offset - start
		buf := make([]byte, length)
		n, err := f.ReadAt(buf, start)
		if err != nil && n == 0 {
			return err
		}
		buf = buf[:n]
		if nl := lastIndexByte(buf, 0x0a); nl >= 0 {
			return f.Truncate(start + int64(nl) + 1)
		}
		offset = start
	}
	return f.Truncate(0)
}

// ReconcileSeq 通过对照 .seq 侧车与 JSONL 尾部，算出下一个可分配的 seq。
//
// 侧车缺失、损坏、落后于 JSONL 尾部、或**超前于** JSONL 尾部（手工损坏或
// 一次过期预留下的）都会在这里被修好。
//
// 调用方在调用它以及随后的 JSONL 追加 + 侧车写入期间必须持有 channel 写锁。
func ReconcileSeq(jsonlPath, sidecarPath string) (Seq, error) {
	sidecar, hasSidecar := readSidecar(sidecarPath)
	jsonlTail, err := readLastJSONLSeq(jsonlPath)
	if err != nil {
		return 0, err
	}

	// 决策矩阵：
	//   侧车 = N, JSONL = N      → 正常；下一个是 N+1
	//   侧车 = N, JSONL = N+k    → 侧车落后；向前修到 N+k
	//   侧车 = N, JSONL = N-k    → 侧车超前；回退到 JSONL 尾部，绝不留出
	//                              由过期预留下来的 seq 空洞
	//   侧车缺失,  JSONL = M     → 惰性重建；用 JSONL 尾部
	//
	// 判据只认「JSONL 尾部」这一件事——JSONL 才是真相，侧车是它的缓存。
	if !hasSidecar || sidecar != jsonlTail {
		if err := WriteSidecar(sidecarPath, jsonlTail); err != nil {
			return 0, err
		}
	}
	return jsonlTail, nil
}

// formatSeq 把 seq 渲染成 JSON 里的数字字面量形式。
//
// 走 strconv 的 'g' 格式而不是 fmt 的 %v，是为了让 7 写成 "7" 而不是 "7"（相同）
// 而 1e21 写成 "1e+21"（与 JSON.stringify 一致）。整数值的浮点数必须不带
// 小数点，否则写出去的 seq 会变成 `7.0`，读到它的另一方会认，但字符串比较
// 类的下游会看出差异。
func formatSeq(seq Seq) string {
	return strconv.FormatFloat(seq, 'g', -1, 64)
}
