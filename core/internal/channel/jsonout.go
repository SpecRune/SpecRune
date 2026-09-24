package channel

import (
	"bytes"
	"encoding/json"
)

// orderedObject 按插入顺序写 JSON 对象。
//
// 为什么不用 map：Go 的 map 序列化按键名排序，而下面这些结构的字段顺序是
// 上游**手工设计的**（`{type, title, description, context, labels}`）——
// 「最重要的字段排在最前」本身就是输出设计的一部分。排序后的输出虽然对
// 解析器等价，但人眼读起来是另一份东西，而两份输出同时出现在终端里时，
// 差异会被当成 bug。
//
// 顺带解决第二个问题：Go 默认把 `<` `>` `&` 转义成 `\uXXXX`，JS 不转。
type orderedObject struct {
	buf   bytes.Buffer
	count int
}

func newOrderedObject() *orderedObject { return &orderedObject{} }

// Set 追加一个键值对。value 为 nil 时仍然写出 null（调用方需要区分「不写」
// 与「写 null」时，用 SetOptional）。
func (o *orderedObject) Set(key string, value any) *orderedObject {
	raw, err := encodeJSONValue(value)
	if err != nil {
		// 走到这里说明调用方塞了不可序列化的值（chan、func、NaN……）。这类
		// 错误在编译期就该被发现，而输出层没有合理的降级——静默跳过会让
		// 调用方拿到一个「少了一个字段」但看起来正常的输出。
		panic(err)
	}
	if o.count == 0 {
		o.buf.WriteByte('{')
	} else {
		o.buf.WriteByte(',')
	}
	o.count++
	keyJSON, _ := encodeJSONValue(key)
	o.buf.Write(keyJSON)
	o.buf.WriteByte(':')
	o.buf.Write(raw)
	return o
}

// SetOptional 在 write 为真时追加键值对。
func (o *orderedObject) SetOptional(write bool, key string, value any) *orderedObject {
	if write {
		o.Set(key, value)
	}
	return o
}

// Bytes 返回完整的 JSON 对象。
func (o *orderedObject) Bytes() []byte {
	if o.count == 0 {
		return []byte("{}")
	}
	return append(o.buf.Bytes(), '}')
}

// MarshalJSON 让 orderedObject 本身也能被 encoding/json 嵌入使用。
func (o *orderedObject) MarshalJSON() ([]byte, error) { return o.Bytes(), nil }

// encodeJSONValue 序列化一个值，不做 HTML 转义。
func encodeJSONValue(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
