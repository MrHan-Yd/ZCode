package transport

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"

	"zcode-native/internal/contracts"
)

// @zcode/rpc 的二进制序列化：每条消息 = encodeValue(header) + encodeValue(body)。
// 类型标签与 VQL 规则见 packages/rpc/src/serialization.ts。

const (
	dataTypeUndefined byte = 0
	dataTypeString    byte = 1
	dataTypeBuffer    byte = 2
	dataTypeVSBuffer  byte = 3
	dataTypeArray     byte = 4
	dataTypeObject    byte = 5
	dataTypeInt       byte = 6

	nestedUint8ArrayMarker = "__zcode_rpc_nested_uint8array_v1"
	nestedUint8ArrayKey    = "base64"
	maxVQLArrayLength      = 1 << 20
)

// UndefinedValue 对应 JS 的 undefined；与 nil（JSON null）区分。
type UndefinedValue struct{}

// Undefined 是 encodeValue 的 undefined 哨兵。
var Undefined = UndefinedValue{}

// JSONValue 保留 Object fallback 的原始 JSON 字节，避免重编码破坏错误细节。
type JSONValue struct {
	Raw json.RawMessage
}

// MarshalJSON 让 JSONValue 能直接参与标准库编码。
func (v JSONValue) MarshalJSON() ([]byte, error) {
	if len(v.Raw) == 0 {
		return []byte("null"), nil
	}
	return v.Raw, nil
}

// AsMap 将原始 JSON 解码为 map，便于读取固定字段。
func (v JSONValue) AsMap() (map[string]any, error) {
	var out map[string]any
	if err := json.Unmarshal(v.Raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// EncodeValue 按 @zcode/rpc 规则把 Go 值写入 buffer。
func EncodeValue(buf *bytes.Buffer, value any) error {
	switch v := value.(type) {
	case UndefinedValue:
		buf.WriteByte(dataTypeUndefined)
		return nil
	case nil:
		return encodeJSON(buf, []byte("null"))
	case string:
		return encodeBytesWithTag(buf, dataTypeString, []byte(v))
	case []byte:
		return encodeBytesWithTag(buf, dataTypeBuffer, v)
	case JSONValue:
		if len(v.Raw) == 0 {
			return encodeJSON(buf, []byte("null"))
		}
		return encodeJSON(buf, v.Raw)
	case json.RawMessage:
		if len(v) == 0 {
			return encodeJSON(buf, []byte("null"))
		}
		return encodeJSON(buf, v)
	case []any:
		if len(v) > maxVQLArrayLength {
			return fmt.Errorf("%w: array length %d exceeds limit", contracts.ErrProtocol, len(v))
		}
		buf.WriteByte(dataTypeArray)
		writeVQL(buf, uint32(len(v)))
		for _, item := range v {
			if err := EncodeValue(buf, item); err != nil {
				return err
			}
		}
		return nil
	case int:
		return encodeInt(buf, int64(v))
	case int8:
		return encodeInt(buf, int64(v))
	case int16:
		return encodeInt(buf, int64(v))
	case int32:
		return encodeInt(buf, int64(v))
	case int64:
		return encodeInt(buf, v)
	case uint:
		return encodeUint(buf, uint64(v))
	case uint8:
		return encodeUint(buf, uint64(v))
	case uint16:
		return encodeUint(buf, uint64(v))
	case uint32:
		return encodeUint(buf, uint64(v))
	case uint64:
		return encodeUint(buf, v)
	case bool, float32, float64, map[string]any, []map[string]any:
		return encodeJSONValue(buf, v)
	default:
		return encodeJSONValue(buf, v)
	}
}

func encodeInt(buf *bytes.Buffer, v int64) error {
	if v >= math.MinInt32 && v <= math.MaxInt32 {
		buf.WriteByte(dataTypeInt)
		writeVQL(buf, uint32(int32(v)))
		return nil
	}
	return encodeJSONValue(buf, v)
}

func encodeUint(buf *bytes.Buffer, v uint64) error {
	if v <= math.MaxInt32 {
		buf.WriteByte(dataTypeInt)
		writeVQL(buf, uint32(v))
		return nil
	}
	return encodeJSONValue(buf, v)
}

func encodeBytesWithTag(buf *bytes.Buffer, tag byte, data []byte) error {
	if len(data) > math.MaxInt32 {
		return fmt.Errorf("%w: value length %d exceeds limit", contracts.ErrProtocol, len(data))
	}
	buf.WriteByte(tag)
	writeVQL(buf, uint32(len(data)))
	buf.Write(data)
	return nil
}

func encodeJSONValue(buf *bytes.Buffer, value any) error {
	raw, err := marshalJSJSON(normalizeNestedBinary(value))
	if err != nil {
		return fmt.Errorf("%w: encode json value: %v", contracts.ErrProtocol, err)
	}
	return encodeJSON(buf, raw)
}

func encodeJSON(buf *bytes.Buffer, raw []byte) error {
	if len(raw) > math.MaxInt32 {
		return fmt.Errorf("%w: json length %d exceeds limit", contracts.ErrProtocol, len(raw))
	}
	buf.WriteByte(dataTypeObject)
	writeVQL(buf, uint32(len(raw)))
	buf.Write(raw)
	return nil
}

// marshalJSJSON 关闭 HTML 转义，使输出更接近 JSON.stringify。
func marshalJSJSON(value any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

// normalizeNestedBinary 把嵌套 []byte 转成 TS 端约定的标记对象。
func normalizeNestedBinary(value any) any {
	switch v := value.(type) {
	case []byte:
		return map[string]any{
			nestedUint8ArrayMarker: true,
			nestedUint8ArrayKey:    base64.StdEncoding.EncodeToString(v),
		}
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = normalizeNestedBinary(v[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = normalizeNestedBinary(item)
		}
		return out
	default:
		return value
	}
}

// writeVQL 按 7 bit 小端写入 uint32；最高位表示续字节。
func writeVQL(buf *bytes.Buffer, value uint32) {
	if value == 0 {
		buf.WriteByte(0)
		return
	}
	for value != 0 {
		b := byte(value & 0x7f)
		value >>= 7
		if value > 0 {
			b |= 0x80
		}
		buf.WriteByte(b)
	}
}

// readVQL 读取 7 bit 小端变长整数。
func readVQL(r *bufio.Reader) (uint32, error) {
	var value uint32
	for shift := uint(0); ; shift += 7 {
		if shift > 28 {
			return 0, fmt.Errorf("%w: VQL value exceeds 32 bits", contracts.ErrProtocol)
		}
		b, err := r.ReadByte()
		if err != nil {
			return 0, fmt.Errorf("%w: read VQL: %v", contracts.ErrTransport, err)
		}
		value |= uint32(b&0x7f) << shift
		if b&0x80 == 0 {
			return value, nil
		}
	}
}

// DecodeValue 从 reader 解码一个值；Object 返回 JSONValue 以保留原始字节。
func DecodeValue(r *bufio.Reader) (any, error) {
	tag, err := r.ReadByte()
	if err != nil {
		return nil, fmt.Errorf("%w: read value tag: %v", contracts.ErrTransport, err)
	}
	switch tag {
	case dataTypeUndefined:
		return Undefined, nil
	case dataTypeString:
		raw, err := readSized(r)
		if err != nil {
			return nil, err
		}
		return string(raw), nil
	case dataTypeBuffer, dataTypeVSBuffer:
		return readSized(r)
	case dataTypeArray:
		count, err := readVQL(r)
		if err != nil {
			return nil, err
		}
		if count > maxVQLArrayLength {
			return nil, fmt.Errorf("%w: array length %d exceeds limit", contracts.ErrProtocol, count)
		}
		out := make([]any, 0, count)
		for i := uint32(0); i < count; i++ {
			item, err := DecodeValue(r)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		return out, nil
	case dataTypeObject:
		raw, err := readSized(r)
		if err != nil {
			return nil, err
		}
		return JSONValue{Raw: append([]byte(nil), raw...)}, nil
	case dataTypeInt:
		value, err := readVQL(r)
		if err != nil {
			return nil, err
		}
		return int32(value), nil
	default:
		return nil, fmt.Errorf("%w: unknown value tag %d", contracts.ErrProtocol, tag)
	}
}

func readSized(r *bufio.Reader) ([]byte, error) {
	length, err := readVQL(r)
	if err != nil {
		return nil, err
	}
	if length > contracts.MaxChannelFrameBytes {
		return nil, fmt.Errorf("%w: value length %d exceeds limit", contracts.ErrProtocol, length)
	}
	buf := make([]byte, length)
	if _, err := ioReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func ioReadFull(r *bufio.Reader, buf []byte) (int, error) {
	read := 0
	for read < len(buf) {
		n, err := r.Read(buf[read:])
		read += n
		if err != nil {
			return read, fmt.Errorf("%w: read value body: %v", contracts.ErrTransport, err)
		}
	}
	return read, nil
}
