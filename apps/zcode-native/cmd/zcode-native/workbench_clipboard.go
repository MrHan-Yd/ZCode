package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"

	"zcode-native/internal/ui/workbench"
)

// readClipboardAttachments 读取剪贴板文件列表；无文件时尝试 PNG。
func readClipboardAttachments() workbench.ClipboardPayload {
	if paths, err := mygo.Clipboard.ReadFiles(); err == nil && len(paths) > 0 {
		return workbench.ClipboardPayload{Paths: paths}
	}
	for _, format := range mygo.Clipboard.Formats() {
		if format != transfer.PNG {
			continue
		}
		data, err := mygo.Clipboard.ReadFormat(transfer.PNG)
		if err == nil && len(data) > 0 {
			return workbench.ClipboardPayload{Image: data, ImageMIME: "image/png"}
		}
		break
	}
	return workbench.ClipboardPayload{}
}
