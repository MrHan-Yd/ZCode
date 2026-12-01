package transport

import (
	"encoding/base64"
	"errors"
	"fmt"
	"hash/crc32"
	"regexp"
)

// V4 物理 wire 的二进制纯函数：CRC32 与严格 base64。
//
// 合同来源 packages/shared/src/zcode-protocol-v4/wire-binary.ts：
// CRC32 使用 IEEE 多项式，输出 8 位小写十六进制；base64 使用标准字母表并严格校验。

// ErrWireBase64 表示 V4 wire 的 base64 字段不合法。
var ErrWireBase64 = errors.New("v4 wire base64 invalid")

// wireBase64Pattern 与 TS topicWireBase64Schema 的正则一致：长度为 4 的倍数，
// 仅字母数字/+/，且只用合法的 = 尾部填充。
var wireBase64Pattern = regexp.MustCompile(`^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$`)

// CRC32WireHex 返回 IEEE CRC32 的 8 位小写十六进制，与 TS crc32WireBytes 一致。
func CRC32WireHex(data []byte) string {
	return fmt.Sprintf("%08x", crc32.ChecksumIEEE(data))
}

// EncodeWireBase64 使用标准 Base64（含填充），与 TS encodeWireBytesBase64 一致。
func EncodeWireBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// DecodeWireBase64 严格解码 V4 wire base64：空串、长度非 4 倍数、非法字符或错误填充都拒绝。
//
// 与 TS decodeWireBase64 的 schema 校验对齐（min 4 + 正则），随后用标准解码器还原字节。
func DecodeWireBase64(value string) ([]byte, error) {
	if len(value) < 4 || len(value)%4 != 0 || !wireBase64Pattern.MatchString(value) {
		return nil, fmt.Errorf("%w: malformed length/charset", ErrWireBase64)
	}
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrWireBase64, err)
	}
	return decoded, nil
}

// IsWireBase64 判断字符串是否满足 V4 wire base64 的严格 schema。
func IsWireBase64(value string) bool {
	if len(value) < 4 || len(value)%4 != 0 {
		return false
	}
	return wireBase64Pattern.MatchString(value)
}
