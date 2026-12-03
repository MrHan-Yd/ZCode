package main

import (
	"context"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

// presentationPDFSaver 用原生保存对话框选择目标路径；取消不视为错误。
// MyGo 对话框可从前台之外的 goroutine 调用，因此导出在控制器后台完成。
type presentationPDFSaver struct{}

func (presentationPDFSaver) SavePDF(ctx context.Context, suggestedName string, data []byte) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       "导出 PDF",
		DefaultPath: suggestedName,
		Filters:     []mygo.FileFilter{{Name: "PDF", Extensions: []string{"pdf"}}},
	})
	if err != nil {
		return "", false, err
	}
	if strings.TrimSpace(target) == "" {
		return "", true, nil
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if !strings.HasSuffix(strings.ToLower(target), ".pdf") {
		target += ".pdf"
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return "", false, err
	}
	return target, false, nil
}
