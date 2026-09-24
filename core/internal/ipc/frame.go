package ipc

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// 分帧采用 LSP 风格：`Content-Length: <n>\r\n\r\n<payload>`。
//
// 为什么不用换行分帧：单次上下文注入块可达数十 KB，且内容是 markdown +
// 代码块，换行符在负载里必然出现，换行分帧无法安全解析。

const (
	headerSeparator = "\r\n\r\n"
	// MaxMessageSize 是单条消息的上限，防止畸形输入导致内存爆炸。
	MaxMessageSize = 64 << 20 // 64 MiB
)

// ErrMessageTooLarge 表示对端声明的长度超过上限。
var ErrMessageTooLarge = errors.New("ipc: 消息超过大小上限")

// WriteMessage 写出一条带 Content-Length 头的消息。
func WriteMessage(w io.Writer, payload []byte) error {
	header := fmt.Sprintf("Content-Length: %d%s", len(payload), headerSeparator)
	if _, err := io.WriteString(w, header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// ReadMessage 读出一条完整消息。
//
// 头部按字节读，直到遇到 \r\n\r\n；负载按声明的长度精确读取一次。
func ReadMessage(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) && length < 0 && line == "" {
				return nil, io.EOF
			}
			return nil, err
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			// 空行 = 头部结束
			break
		}
		key, value, found := strings.Cut(trimmed, ":")
		if !found {
			return nil, fmt.Errorf("ipc: 无法解析头部行 %q", trimmed)
		}
		if strings.EqualFold(strings.TrimSpace(key), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 0 {
				return nil, fmt.Errorf("ipc: Content-Length 非法 %q", value)
			}
			length = n
		}
	}
	if length < 0 {
		return nil, errors.New("ipc: 缺少 Content-Length 头")
	}
	if length > MaxMessageSize {
		return nil, ErrMessageTooLarge
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}
