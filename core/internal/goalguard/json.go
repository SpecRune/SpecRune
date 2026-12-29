package goalguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

type doc = map[string]any

// Failures unwind through transition (persist uncertainty) and request
// (return an error receipt). No write is automatically retried.
func check(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool, message string) {
	if !ok {
		panic(errors.New(message))
	}
}
func must[T any](value T, err error) T { check(err); return value }
func str(value any) string             { s, _ := value.(string); return s }
func sha(data []byte) string           { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func equal(a, b any) bool {
	return bytes.Equal(must(json.Marshal(a)), must(json.Marshal(b)))
}
func empty(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case bool:
		return !v
	case []any:
		return len(v) == 0
	case doc:
		return len(v) == 0
	}
	return false
}

// encoding/json silently takes the last duplicate key. Receipts and task
// references must be unambiguous, including keys in nested tracker objects.
func readValue(dec *json.Decoder, depth int) any {
	require(depth <= 128, "JSON nesting too deep")
	token := must(dec.Token())
	switch token {
	case json.Delim('{'):
		obj := doc{}
		for dec.More() {
			name := must(dec.Token()).(string)
			_, present := obj[name]
			require(!present, "duplicate JSON keys")
			obj[name] = readValue(dec, depth+1)
		}
		require(must(dec.Token()) == json.Delim('}'), "unterminated object")
		return obj
	case json.Delim('['):
		values := []any{}
		for dec.More() {
			values = append(values, readValue(dec, depth+1))
		}
		require(must(dec.Token()) == json.Delim(']'), "unterminated array")
		return values
	}
	return token
}
func decode(raw []byte) doc {
	require(utf8.Valid(raw), "invalid JSON encoding")
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	data, ok := readValue(dec, 0).(doc)
	require(ok, "expected JSON object")
	_, err := dec.Token()
	require(err == io.EOF, "trailing JSON data")
	return data
}
