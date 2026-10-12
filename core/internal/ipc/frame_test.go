package ipc

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

// TestWriteReadRoundTrip 验证写出的帧能被原样读回。
func TestWriteReadRoundTrip(t *testing.T) {
	payload := []byte("hello ipc")
	var buf bytes.Buffer
	if err := WriteMessage(&buf, payload); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}
	reader := bufio.NewReader(&buf)
	got, err := ReadMessage(reader)
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload 不匹配: got %q want %q", got, payload)
	}
}

// TestWriteReadLargePayload 验证大负载（接近 64 MiB 上限）也能正确读写。
func TestWriteReadLargePayload(t *testing.T) {
	// 用 1 MiB 负载——足够大，但不耗尽内存。
	payload := make([]byte, 1<<20)
	for i := range payload {
		payload[i] = byte(i & 0xFF)
	}
	var buf bytes.Buffer
	if err := WriteMessage(&buf, payload); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}
	reader := bufio.NewReader(&buf)
	got, err := ReadMessage(reader)
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("长度不匹配: got %d want %d", len(got), len(payload))
	}
	for i := range payload {
		if got[i] != payload[i] {
			t.Fatalf("字节 %d 不匹配", i)
		}
	}
}

// TestWriteReadEmptyPayload 验证空负载也正确工作（Content-Length: 0）。
func TestWriteReadEmptyPayload(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteMessage(&buf, []byte{}); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}
	reader := bufio.NewReader(&buf)
	got, err := ReadMessage(reader)
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("期望空负载，got %q", got)
	}
}

// TestReadMessageMissingContentLength 缺少 Content-Length 头时报错。
func TestReadMessageMissingContentLength(t *testing.T) {
	input := "\r\n\r\npayload"
	reader := bufio.NewReader(strings.NewReader(input))
	_, err := ReadMessage(reader)
	if err == nil {
		t.Fatal("期望报错，实际 nil")
	}
	if !strings.Contains(err.Error(), "缺少 Content-Length") {
		t.Fatalf("期望 '缺少 Content-Length'，got: %v", err)
	}
}

// TestReadMessageInvalidContentLength 非法 Content-Length 报具体错误。
func TestReadMessageInvalidContentLength(t *testing.T) {
	cases := []string{
		"Content-Length: abc\r\n\r\n",
		"Content-Length: -1\r\n\r\n",
		"Content-Length: \r\n\r\n",
	}
	for _, input := range cases {
		reader := bufio.NewReader(strings.NewReader(input))
		_, err := ReadMessage(reader)
		if err == nil {
			t.Fatalf("输入 %q 期望报错，实际 nil", input)
		}
		if !strings.Contains(err.Error(), "Content-Length 非法") {
			t.Fatalf("输入 %q 期望 'Content-Length 非法'，got: %v", input, err)
		}
	}
}

// TestReadMessageUnknownHeader 未知头行按标准忽略，不影响解析。
func TestReadMessageUnknownHeader(t *testing.T) {
	input := "X-Custom: value\r\nContent-Length: 5\r\n\r\nhello"
	reader := bufio.NewReader(strings.NewReader(input))
	got, err := ReadMessage(reader)
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("payload 不匹配: got %q want %q", got, "hello")
	}
}

// TestReadMessageEOFBeforePayload 声明的长度大于实际剩余字节时 EOF。
func TestReadMessageEOFBeforePayload(t *testing.T) {
	// 声明 10 字节但只给 5 字节
	input := "Content-Length: 10\r\n\r\nhello"
	reader := bufio.NewReader(strings.NewReader(input))
	_, err := ReadMessage(reader)
	if err == nil {
		t.Fatal("期望 EOF 错误，实际 nil")
	}
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("期望 ErrUnexpectedEOF，got: %v", err)
	}
}

// TestReadMessageMessageTooLarge 超过 MaxMessageSize 时报 ErrMessageTooLarge。
func TestReadMessageMessageTooLarge(t *testing.T) {
	// 声明比 MaxMessageSize 多 1 字节
	input := "Content-Length: 67108865\r\n\r\n"
	reader := bufio.NewReader(strings.NewReader(input))
	_, err := ReadMessage(reader)
	if err == nil {
		t.Fatal("期望 ErrMessageTooLarge，实际 nil")
	}
	if !errors.Is(err, ErrMessageTooLarge) {
		t.Fatalf("期望 ErrMessageTooLarge，got: %v", err)
	}
}

// TestReadMessageEOFOnEmptyReader 空 reader 返回 io.EOF。
func TestReadMessageEOFOnEmptyReader(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader(""))
	_, err := ReadMessage(reader)
	if err != io.EOF {
		t.Fatalf("期望 io.EOF，got: %v", err)
	}
}

// TestWriteMessageWriterError WriteMessage 在 writer 报错时透传错误。
func TestWriteMessageWriterError(t *testing.T) {
	errExpected := errors.New("write failed")
	w := &errorWriter{err: errExpected}
	err := WriteMessage(w, []byte("test"))
	if err != errExpected {
		t.Fatalf("期望 %v，got: %v", errExpected, err)
	}
}

type errorWriter struct{ err error }

func (w *errorWriter) Write(p []byte) (n int, err error) {
	return 0, w.err
}

// TestReadMessageMultipleHeaders 多条头部行（含 Content-Length）能正确解析。
func TestReadMessageMultipleHeaders(t *testing.T) {
	input := "Content-Type: application/json\r\nContent-Length: 3\r\nX-Extra: foo\r\n\r\nbar"
	reader := bufio.NewReader(strings.NewReader(input))
	got, err := ReadMessage(reader)
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if string(got) != "bar" {
		t.Fatalf("payload 不匹配: got %q want %q", got, "bar")
	}
}
