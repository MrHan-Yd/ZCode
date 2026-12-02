package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND19 导入分享的本地只读副本，对应 services 的 ImportedConversationShare。
// 会话顶部只读块读取这份落盘副本，不回源分享站。

// ImportedShareArtifact 是导入会话中的一个结果物。
type ImportedShareArtifact struct {
	ArtifactID            string
	DisplayName           string
	MimeType              string
	WorkspaceRelativePath string
}

// ImportedShareConversation 是导入时落盘的公开 rows 副本。
type ImportedShareConversation struct {
	ShareID             string
	ContextID           string
	Title               string
	Rows                []ConversationRow
	UnsupportedRowCount int
	Artifacts           []ImportedShareArtifact
}

// ParseImportedShareConversation 解析 getImportedConversation 结果；null 返回 nil。
func ParseImportedShareConversation(raw json.RawMessage) (*ImportedShareConversation, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var wire struct {
		ShareID             string            `json:"shareId"`
		ContextID           string            `json:"contextId"`
		Title               string            `json:"title"`
		Rows                []json.RawMessage `json:"rows"`
		UnsupportedRowCount int               `json:"unsupportedRowCount"`
		Artifacts           []struct {
			ArtifactID            string `json:"artifactId"`
			DisplayName           string `json:"displayName"`
			MimeType              string `json:"mimeType"`
			WorkspaceRelativePath string `json:"workspaceRelativePath"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析导入分享副本失败: %w", err)
	}
	if strings.TrimSpace(wire.ContextID) == "" {
		return nil, fmt.Errorf("导入分享副本缺少 contextId")
	}
	conversation := &ImportedShareConversation{
		ShareID:             strings.TrimSpace(wire.ShareID),
		ContextID:           strings.TrimSpace(wire.ContextID),
		Title:               strings.TrimSpace(wire.Title),
		UnsupportedRowCount: wire.UnsupportedRowCount,
	}
	for _, rawRow := range wire.Rows {
		row, err := DecodeConversationRow(rawRow)
		if err != nil {
			conversation.UnsupportedRowCount++
			continue
		}
		conversation.Rows = append(conversation.Rows, row)
	}
	for _, artifact := range wire.Artifacts {
		if strings.TrimSpace(artifact.ArtifactID) == "" {
			continue
		}
		conversation.Artifacts = append(conversation.Artifacts, ImportedShareArtifact{
			ArtifactID: artifact.ArtifactID, DisplayName: artifact.DisplayName,
			MimeType: artifact.MimeType, WorkspaceRelativePath: artifact.WorkspaceRelativePath,
		})
	}
	return conversation, nil
}
