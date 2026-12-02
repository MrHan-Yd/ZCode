package contracts

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// 本文件是 ND19 分享 RPC 载荷的严格/宽容解码。
// 出站严格、入站宽容：服务端新增字段不得打死已部署客户端。

// ParseShareCapabilities 解析能力发现，并窄化未知访问模式/结果物类型。
func ParseShareCapabilities(raw json.RawMessage) (ShareCapabilities, []string, []string, error) {
	var wire struct {
		SchemaVersion    int             `json:"schema_version"`
		TTLMs            int64           `json:"ttl_ms"`
		MaxRows          int64           `json:"max_rows"`
		MaxPayloadBytes  int64           `json:"max_payload_bytes"`
		MaxArtifactCount int             `json:"max_artifact_count"`
		MaxArtifactBytes int64           `json:"max_artifact_bytes"`
		MaxTotalArtifact int64           `json:"max_total_artifact_bytes"`
		AccessModes      []string        `json:"access_modes"`
		AllowedArtifacts []shareArtifact `json:"allowed_artifacts"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return ShareCapabilities{}, nil, nil, fmt.Errorf("解析分享能力失败: %w", err)
	}
	if wire.SchemaVersion <= 0 || wire.TTLMs <= 0 || wire.MaxRows <= 0 ||
		wire.MaxPayloadBytes <= 0 || wire.MaxArtifactBytes <= 0 || wire.MaxTotalArtifact <= 0 {
		return ShareCapabilities{}, nil, nil, fmt.Errorf("分享能力字段非法")
	}
	capabilities := ShareCapabilities{
		SchemaVersion:    wire.SchemaVersion,
		TTLMs:            wire.TTLMs,
		MaxRows:          wire.MaxRows,
		MaxPayloadBytes:  wire.MaxPayloadBytes,
		MaxArtifactCount: wire.MaxArtifactCount,
		MaxArtifactBytes: wire.MaxArtifactBytes,
		MaxTotalBytes:    wire.MaxTotalArtifact,
	}
	var unsupportedModes []string
	for _, value := range wire.AccessModes {
		mode := ShareAccessMode(strings.TrimSpace(value))
		if IsValidShareAccessMode(mode) {
			capabilities.AccessModes = append(capabilities.AccessModes, mode)
			continue
		}
		unsupportedModes = appendUnique(unsupportedModes, value)
	}
	var unsupportedTypes []string
	for _, artifact := range wire.AllowedArtifacts {
		artifactType := strings.TrimSpace(artifact.Type)
		if artifactType == "" || len(artifact.Extensions) == 0 {
			continue
		}
		capabilities.AllowedArtifacts = append(capabilities.AllowedArtifacts, ShareArtifactType{
			Type: artifactType, Extensions: artifact.Extensions, MimeTypes: artifact.MimeTypes,
		})
	}
	return capabilities, unsupportedTypes, unsupportedModes, nil
}

type shareArtifact struct {
	Type       string   `json:"type"`
	Extensions []string `json:"extensions"`
	MimeTypes  []string `json:"mime_types"`
}

type shareIssueWire struct {
	Code                string `json:"code"`
	Scope               string `json:"scope"`
	RowID               *int64 `json:"rowId"`
	TurnOrdinal         *int   `json:"turnOrdinal"`
	ProductTurnID       string `json:"productTurnId"`
	ArtifactDisplayName string `json:"artifactDisplayName"`
	ArtifactType        string `json:"artifactType"`
	Extension           string `json:"extension"`
	MimeType            string `json:"mimeType"`
	Phase               string `json:"phase"`
	Availability        string `json:"availability"`
}

func decodeShareIssues(raw []shareIssueWire) []ShareIssue {
	if len(raw) == 0 {
		return nil
	}
	issues := make([]ShareIssue, 0, len(raw))
	for _, issue := range raw {
		code := strings.TrimSpace(issue.Code)
		if code == "" {
			continue
		}
		issues = append(issues, ShareIssue{
			Code: code, Scope: strings.TrimSpace(issue.Scope), RowID: issue.RowID,
			TurnOrdinal: issue.TurnOrdinal, ProductTurnID: issue.ProductTurnID,
			ArtifactDisplayName: issue.ArtifactDisplayName, ArtifactType: issue.ArtifactType,
			Extension: issue.Extension, MimeType: issue.MimeType,
			Phase: issue.Phase, Availability: issue.Availability,
		})
	}
	return issues
}

type shareArtifactCamel struct {
	Type       string   `json:"type"`
	Extensions []string `json:"extensions"`
	MimeTypes  []string `json:"mimeTypes"`
}

// ParseSharePreflight 解析发布预检。
func ParseSharePreflight(raw json.RawMessage) (SharePreflight, error) {
	var wire struct {
		Revision                int64                `json:"revision"`
		LogEpoch                string               `json:"logEpoch"`
		CapabilitiesFingerprint string               `json:"capabilitiesFingerprint"`
		BlockingIssues          []shareIssueWire     `json:"blockingIssues"`
		SkippableWarnings       []shareIssueWire     `json:"skippableWarnings"`
		DeferredIssues          []shareIssueWire     `json:"deferredIssues"`
		SupportedArtifactTypes  []shareArtifactCamel `json:"supportedArtifactTypes"`
		TurnResults             []struct {
			ProductTurnID     string           `json:"productTurnId"`
			BlockingIssues    []shareIssueWire `json:"blockingIssues"`
			SkippableWarnings []shareIssueWire `json:"skippableWarnings"`
			DeferredIssues    []shareIssueWire `json:"deferredIssues"`
		} `json:"turnResults"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return SharePreflight{}, fmt.Errorf("解析分享预检失败: %w", err)
	}
	preflight := SharePreflight{
		Revision:                wire.Revision,
		LogEpoch:                strings.TrimSpace(wire.LogEpoch),
		CapabilitiesFingerprint: strings.TrimSpace(wire.CapabilitiesFingerprint),
		Blocking:                decodeShareIssues(wire.BlockingIssues),
		Warnings:                decodeShareIssues(wire.SkippableWarnings),
		Deferred:                decodeShareIssues(wire.DeferredIssues),
		SupportedArtifacts:      decodeShareArtifactTypesCamel(wire.SupportedArtifactTypes),
	}
	for _, turn := range wire.TurnResults {
		preflight.Turns = append(preflight.Turns, ShareTurnPreflight{
			ProductTurnID: strings.TrimSpace(turn.ProductTurnID),
			Blocking:      decodeShareIssues(turn.BlockingIssues),
			Warnings:      decodeShareIssues(turn.SkippableWarnings),
			Deferred:      decodeShareIssues(turn.DeferredIssues),
		})
	}
	return preflight, nil
}

func decodeShareArtifactTypesCamel(raw []shareArtifactCamel) []ShareArtifactType {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ShareArtifactType, 0, len(raw))
	for _, artifact := range raw {
		artifactType := strings.TrimSpace(artifact.Type)
		if artifactType == "" {
			continue
		}
		out = append(out, ShareArtifactType{
			Type: artifactType, Extensions: artifact.Extensions, MimeTypes: artifact.MimeTypes,
		})
	}
	return out
}

func decodeShareArtifactTypes(raw []shareArtifact) []ShareArtifactType {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ShareArtifactType, 0, len(raw))
	for _, artifact := range raw {
		artifactType := strings.TrimSpace(artifact.Type)
		if artifactType == "" {
			continue
		}
		out = append(out, ShareArtifactType{
			Type: artifactType, Extensions: artifact.Extensions, MimeTypes: artifact.MimeTypes,
		})
	}
	return out
}

// ParseShareRecord 解析发布成功记录。
func ParseShareRecord(raw json.RawMessage) (ShareRecord, error) {
	var wire struct {
		ShareCode  string `json:"share_code"`
		ShareURL   string `json:"share_url"`
		AccessMode string `json:"access_mode"`
		ExpiresAt  int64  `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return ShareRecord{}, fmt.Errorf("解析分享记录失败: %w", err)
	}
	mode := ShareAccessMode(strings.TrimSpace(wire.AccessMode))
	if strings.TrimSpace(wire.ShareCode) == "" || !IsValidShareAccessMode(mode) {
		return ShareRecord{}, fmt.Errorf("分享记录缺少 code 或访问模式非法")
	}
	if err := validateShareURL(wire.ShareURL); err != nil {
		return ShareRecord{}, err
	}
	return ShareRecord{
		ShareCode: strings.TrimSpace(wire.ShareCode), ShareURL: strings.TrimSpace(wire.ShareURL),
		AccessMode: mode, ExpiresAt: wire.ExpiresAt,
	}, nil
}

func validateShareURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("shareUrl 非法: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return fmt.Errorf("shareUrl 协议非法")
	}
	return nil
}

// ParseSharePublishProgress 解析发布进度事件。
func ParseSharePublishProgress(raw json.RawMessage) (SharePublishProgress, error) {
	var wire struct {
		OperationID        string           `json:"operationId"`
		Phase              string           `json:"phase"`
		CompletedArtifacts int              `json:"completedArtifacts"`
		TotalArtifacts     int              `json:"totalArtifacts"`
		Warnings           []shareIssueWire `json:"warnings"`
		OmittedWarnings    int              `json:"omittedWarningCount"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return SharePublishProgress{}, fmt.Errorf("解析发布进度失败: %w", err)
	}
	return SharePublishProgress{
		OperationID: strings.TrimSpace(wire.OperationID), Phase: strings.TrimSpace(wire.Phase),
		CompletedArtifacts: wire.CompletedArtifacts, TotalArtifacts: wire.TotalArtifacts,
		Warnings: decodeShareIssues(wire.Warnings), OmittedWarnings: wire.OmittedWarnings,
	}, nil
}

// ParseShareImportProgress 解析导入进度事件。
func ParseShareImportProgress(raw json.RawMessage) (ShareImportProgress, error) {
	var wire struct {
		OperationID        string `json:"operationId"`
		Phase              string `json:"phase"`
		CompletedArtifacts int    `json:"completedArtifacts"`
		TotalArtifacts     int    `json:"totalArtifacts"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return ShareImportProgress{}, fmt.Errorf("解析导入进度失败: %w", err)
	}
	return ShareImportProgress{
		OperationID: strings.TrimSpace(wire.OperationID), Phase: strings.TrimSpace(wire.Phase),
		CompletedArtifacts: wire.CompletedArtifacts, TotalArtifacts: wire.TotalArtifacts,
	}, nil
}

// ParseShareImportResult 解析导入结论。
func ParseShareImportResult(raw json.RawMessage) (ShareImportResult, error) {
	var wire struct {
		WorkspacePath     string `json:"workspacePath"`
		WorkspaceIdentity string `json:"workspaceIdentity"`
		SessionID         string `json:"sessionId"`
		ContextID         string `json:"contextId"`
		ShareURL          string `json:"shareUrl"`
		Title             string `json:"title"`
		Reused            bool   `json:"reused"`
		FallbackReason    string `json:"fallbackReason"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return ShareImportResult{}, fmt.Errorf("解析导入结果失败: %w", err)
	}
	if strings.TrimSpace(wire.WorkspacePath) == "" || strings.TrimSpace(wire.SessionID) == "" ||
		strings.TrimSpace(wire.ContextID) == "" {
		return ShareImportResult{}, fmt.Errorf("导入结果缺少 workspace/session/context")
	}
	if err := validateShareURL(wire.ShareURL); err != nil {
		return ShareImportResult{}, err
	}
	return ShareImportResult{
		WorkspacePath:     strings.TrimSpace(wire.WorkspacePath),
		WorkspaceIdentity: strings.TrimSpace(wire.WorkspaceIdentity),
		SessionID:         strings.TrimSpace(wire.SessionID), ContextID: strings.TrimSpace(wire.ContextID),
		ShareURL: strings.TrimSpace(wire.ShareURL), Title: strings.TrimSpace(wire.Title),
		Reused: wire.Reused, FallbackReason: strings.TrimSpace(wire.FallbackReason),
	}, nil
}

// ParseSharePreview 解析只读回放；未知行逐行跳过并计数。
func ParseSharePreview(raw json.RawMessage) (SharePreview, error) {
	var wire struct {
		SchemaVersion int                        `json:"schema_version"`
		Share         shareMetadata              `json:"share"`
		Rows          []json.RawMessage          `json:"rows"`
		Artifacts     []sharePreviewArtifactWire `json:"artifacts"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return SharePreview{}, fmt.Errorf("解析分享预览失败: %w", err)
	}
	mode := ShareAccessMode(strings.TrimSpace(wire.Share.AccessMode))
	if wire.SchemaVersion <= 0 || !IsValidShareAccessMode(mode) {
		return SharePreview{}, fmt.Errorf("分享预览版本或访问模式非法")
	}
	preview := SharePreview{
		SchemaVersion: wire.SchemaVersion, Title: wire.Share.Title, AccessMode: mode,
		CreatedAt: wire.Share.CreatedAt, ExpiresAt: wire.Share.ExpiresAt,
	}
	for _, rawRow := range wire.Rows {
		row, err := DecodeConversationRow(rawRow)
		if err != nil {
			preview.UnsupportedRowCount++
			continue
		}
		preview.Rows = append(preview.Rows, row)
	}
	for _, artifact := range wire.Artifacts {
		if strings.TrimSpace(artifact.ArtifactID) == "" {
			continue
		}
		preview.Artifacts = append(preview.Artifacts, SharePreviewArtifact{
			ArtifactID: artifact.ArtifactID, DisplayName: artifact.DisplayName,
			MimeType: artifact.MimeType, ArtifactType: artifact.ArtifactType,
			Extension: artifact.Extension, SizeBytes: artifact.SizeBytes, URL: artifact.URL,
		})
	}
	return preview, nil
}

type shareMetadata struct {
	Title      string `json:"title"`
	AccessMode string `json:"access_mode"`
	CreatedAt  int64  `json:"created_at"`
	ExpiresAt  int64  `json:"expires_at"`
}

type sharePreviewArtifactWire struct {
	ArtifactID   string `json:"artifact_id"`
	DisplayName  string `json:"display_name"`
	MimeType     string `json:"mime_type"`
	ArtifactType string `json:"artifact_type"`
	Extension    string `json:"extension"`
	SizeBytes    int64  `json:"size_bytes"`
	URL          string `json:"url"`
}

// ParseShareFailure 从 RPC 错误中提取 requestId/reasonCode/issue。
