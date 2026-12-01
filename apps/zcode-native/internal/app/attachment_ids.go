package app

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// 附件 id 与上传 operation id 的生成；独立文件便于测试替换与保持状态机文件精简。

func newAttachmentID() string {
	var buffer [8]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return fmt.Sprintf("att-%d", time.Now().UnixNano())
	}
	return "att-" + hex.EncodeToString(buffer[:])
}

func newAttachmentOperationID(newID func() string) string {
	return attachmentDefaultOperationTag + "-" + strings.TrimPrefix(newID(), "att-")
}
