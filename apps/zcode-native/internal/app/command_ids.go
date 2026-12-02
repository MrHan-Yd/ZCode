package app

import (
	"crypto/rand"
	"fmt"
	"time"
)

// 命令 id 生成：uuid v7（时间有序），重试由调用方复用同一 id，不在此重新生成。

func newUUIDv7(now time.Time) string {
	var buffer [16]byte
	millis := uint64(now.UnixMilli())
	buffer[0] = byte(millis >> 40)
	buffer[1] = byte(millis >> 32)
	buffer[2] = byte(millis >> 24)
	buffer[3] = byte(millis >> 16)
	buffer[4] = byte(millis >> 8)
	buffer[5] = byte(millis)
	if _, err := rand.Read(buffer[6:]); err != nil {
		nanos := uint64(now.UnixNano())
		for index := 0; index < 10; index++ {
			buffer[6+index] = byte(nanos >> (8 * (9 - index)))
		}
	}
	buffer[6] = (buffer[6] & 0x0f) | 0x70
	buffer[8] = (buffer[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buffer[0:4], buffer[4:6], buffer[6:8], buffer[8:10], buffer[10:16])
}

// NewRequestID 生成分享/导入的 clientRequestId；同一用户动作在重试时由调用方复用。
func NewRequestID() string { return newUUIDv7(time.Now()) }
