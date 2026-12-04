package contracts

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// ND30 用户面产物元数据，对应
// packages/shared/src/zcode-protocol-v4/workflow-artifacts.ts。
//
// 内容产物有字节与版本历史；预置看板的每个点都是打标签的 report 条目，
// 因此没有字节，只能通过 workflowRunArtifactData 分页读取。

// WorkflowRunArtifactKind 是产物成员种类闭集。
type WorkflowRunArtifactKind string

const (
	WorkflowArtifactFile     WorkflowRunArtifactKind = "file"
	WorkflowArtifactMarkdown WorkflowRunArtifactKind = "markdown"
	WorkflowArtifactChart    WorkflowRunArtifactKind = "chart"
	WorkflowArtifactTable    WorkflowRunArtifactKind = "table"
	WorkflowArtifactMetrics  WorkflowRunArtifactKind = "metrics"
	WorkflowArtifactBoard    WorkflowRunArtifactKind = "board"
)

// IsValidWorkflowArtifactKind 判断种类是否属于闭集。
func IsValidWorkflowArtifactKind(kind string) bool {
	switch WorkflowRunArtifactKind(kind) {
	case WorkflowArtifactFile, WorkflowArtifactMarkdown, WorkflowArtifactChart,
		WorkflowArtifactTable, WorkflowArtifactMetrics, WorkflowArtifactBoard:
		return true
	default:
		return false
	}
}

// IsWorkflowArtifactPresetKind 判断是否为预置看板（无字节、按条目投影）。
func IsWorkflowArtifactPresetKind(kind string) bool {
	switch WorkflowRunArtifactKind(kind) {
	case WorkflowArtifactChart, WorkflowArtifactTable, WorkflowArtifactMetrics, WorkflowArtifactBoard:
		return true
	default:
		return false
	}
}

// WorkflowRunArtifactVersion 是一个发布版本的元数据。
type WorkflowRunArtifactVersion struct {
	Version     int64           `json:"version"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	ContentType string          `json:"contentType,omitempty"`
	Bytes       *int64          `json:"bytes,omitempty"`
	URI         string          `json:"uri,omitempty"`
	SourcePath  string          `json:"sourcePath,omitempty"`
	Spec        json.RawMessage `json:"spec,omitempty"`
	PublishedAt int64           `json:"publishedAt"`
	Primary     bool            `json:"primary,omitempty"`
}

// WorkflowRunArtifact 是一个产物的全部版本与最新版元数据。
type WorkflowRunArtifact struct {
	ID          string                       `json:"id"`
	Kind        string                       `json:"kind"`
	Title       string                       `json:"title,omitempty"`
	Description string                       `json:"description,omitempty"`
	ContentType string                       `json:"contentType,omitempty"`
	SourcePath  string                       `json:"sourcePath,omitempty"`
	Spec        json.RawMessage              `json:"spec,omitempty"`
	Version     int64                        `json:"version"`
	Versions    []WorkflowRunArtifactVersion `json:"versions"`
	ItemCount   int64                        `json:"itemCount"`
	Primary     bool                         `json:"primary,omitempty"`
}

// WorkflowRunArtifactsResult 是产物清单查询结果。
type WorkflowRunArtifactsResult struct {
	Artifacts []WorkflowRunArtifact `json:"artifacts"`
}

// WorkflowRunArtifactDataItem 是看板的一条带标签 report 条目。
type WorkflowRunArtifactDataItem struct {
	Sequence int64           `json:"sequence"`
	SiteID   string          `json:"siteId"`
	Ordinal  int64           `json:"ordinal"`
	Item     json.RawMessage `json:"item"`
}

// WorkflowRunArtifactDataResult 是一页看板条目。
type WorkflowRunArtifactDataResult struct {
	Items   []WorkflowRunArtifactDataItem `json:"items"`
	HasMore bool                          `json:"hasMore"`
}

// WorkflowRunArtifactReadResult 是一块内容产物字节。
type WorkflowRunArtifactReadResult struct {
	Data       []byte
	MediaType  string
	TotalBytes int64
	NextOffset *int64
}

// Validate 校验产物元数据与版本表。
func (a WorkflowRunArtifact) Validate() error {
	if strings.TrimSpace(a.ID) == "" || len(a.ID) > WorkflowRunsMaxArtifactIDLength {
		return fmt.Errorf("产物缺少合法 id")
	}
	if !IsValidWorkflowArtifactKind(a.Kind) {
		return fmt.Errorf("产物 %s 种类非法 %q", a.ID, a.Kind)
	}
	if a.Version < 1 || a.Version > WorkflowRunsMaxVersions {
		return fmt.Errorf("产物 %s 版本号非法", a.ID)
	}
	if a.ItemCount < 0 {
		return fmt.Errorf("产物 %s itemCount 不能为负", a.ID)
	}
	if len(a.Title) > WorkflowRunsMaxArtifactTitle || len(a.Description) > 500 ||
		len(a.ContentType) > WorkflowRunsMaxArtifactType || len(a.SourcePath) > WorkflowArtifactMaxSourcePath {
		return fmt.Errorf("产物 %s 展示字段超过上限", a.ID)
	}
	if len(a.Versions) == 0 || len(a.Versions) > WorkflowRunsMaxVersions {
		return fmt.Errorf("产物 %s 版本表非法", a.ID)
	}
	var previous int64
	for index, version := range a.Versions {
		if err := version.validate(); err != nil {
			return err
		}
		if index > 0 && version.Version <= previous {
			return fmt.Errorf("产物 %s 版本表未按升序排列", a.ID)
		}
		previous = version.Version
	}
	if a.Versions[len(a.Versions)-1].Version != a.Version {
		return fmt.Errorf("产物 %s 最新版号与版本表不一致", a.ID)
	}
	return nil
}

func (v WorkflowRunArtifactVersion) validate() error {
	if v.Version < 1 || v.Version > WorkflowRunsMaxVersions {
		return fmt.Errorf("产物版本号非法 %d", v.Version)
	}
	if v.PublishedAt < 0 {
		return fmt.Errorf("产物版本 %d publishedAt 不能为负", v.Version)
	}
	if len(v.Title) > WorkflowRunsMaxArtifactTitle || len(v.Description) > 500 ||
		len(v.ContentType) > WorkflowRunsMaxArtifactType ||
		len(v.URI) > WorkflowArtifactMaxURILength ||
		len(v.SourcePath) > WorkflowArtifactMaxSourcePath {
		return fmt.Errorf("产物版本 %d 展示字段超过上限", v.Version)
	}
	if v.Bytes != nil && *v.Bytes < 0 {
		return fmt.Errorf("产物版本 %d bytes 不能为负", v.Version)
	}
	return nil
}

// ParseWorkflowRunArtifactsResult 严格解析产物清单。
func ParseWorkflowRunArtifactsResult(raw []byte) (WorkflowRunArtifactsResult, error) {
	var wire struct {
		Artifacts []WorkflowRunArtifact `json:"artifacts"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkflowRunArtifactsResult{}, fmt.Errorf("解析产物清单失败: %w", err)
	}
	if len(wire.Artifacts) > WorkflowRunsMaxArtifacts {
		return WorkflowRunArtifactsResult{}, fmt.Errorf("产物清单超过 %d 条", WorkflowRunsMaxArtifacts)
	}
	seen := make(map[string]struct{}, len(wire.Artifacts))
	for index := range wire.Artifacts {
		artifact := &wire.Artifacts[index]
		normalizeArtifactSpec(artifact)
		if err := artifact.Validate(); err != nil {
			return WorkflowRunArtifactsResult{}, err
		}
		if _, ok := seen[artifact.ID]; ok {
			return WorkflowRunArtifactsResult{}, fmt.Errorf("产物清单重复 id %s", artifact.ID)
		}
		seen[artifact.ID] = struct{}{}
	}
	return WorkflowRunArtifactsResult{Artifacts: wire.Artifacts}, nil
}

func normalizeArtifactSpec(artifact *WorkflowRunArtifact) {
	artifact.Spec = normalizeRawJSON(artifact.Spec)
	for index := range artifact.Versions {
		artifact.Versions[index].Spec = normalizeRawJSON(artifact.Versions[index].Spec)
	}
}

func normalizeRawJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return raw
}

// ParseWorkflowRunArtifactDataResult 严格解析一页看板条目。
func ParseWorkflowRunArtifactDataResult(raw []byte) (WorkflowRunArtifactDataResult, error) {
	var wire struct {
		Items []struct {
			Sequence int64           `json:"sequence"`
			SiteID   string          `json:"siteId"`
			Ordinal  int64           `json:"ordinal"`
			Item     json.RawMessage `json:"item"`
		} `json:"items"`
		HasMore bool `json:"hasMore"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkflowRunArtifactDataResult{}, fmt.Errorf("解析产物数据失败: %w", err)
	}
	if len(wire.Items) > WorkflowArtifactMaxItemsPerPage {
		return WorkflowRunArtifactDataResult{}, fmt.Errorf("产物数据超过 %d 条", WorkflowArtifactMaxItemsPerPage)
	}
	result := WorkflowRunArtifactDataResult{Items: make([]WorkflowRunArtifactDataItem, 0, len(wire.Items)), HasMore: wire.HasMore}
	seen := make(map[int64]struct{}, len(wire.Items))
	for _, item := range wire.Items {
		if item.Sequence < 0 || strings.TrimSpace(item.SiteID) == "" ||
			len(item.SiteID) > WorkflowRunsMaxSiteIDLength || item.Ordinal < 0 {
			return WorkflowRunArtifactDataResult{}, fmt.Errorf("产物数据条目身份非法")
		}
		if len(item.Item) == 0 {
			return WorkflowRunArtifactDataResult{}, fmt.Errorf("产物数据条目缺少 item")
		}
		if _, ok := seen[item.Sequence]; ok {
			return WorkflowRunArtifactDataResult{}, fmt.Errorf("产物数据 sequence 重复 %d", item.Sequence)
		}
		seen[item.Sequence] = struct{}{}
		result.Items = append(result.Items, WorkflowRunArtifactDataItem{
			Sequence: item.Sequence, SiteID: item.SiteID, Ordinal: item.Ordinal, Item: item.Item,
		})
	}
	return result, nil
}

// ParseWorkflowRunArtifactReadResult 严格解析一块产物字节。
func ParseWorkflowRunArtifactReadResult(raw []byte) (WorkflowRunArtifactReadResult, error) {
	var wire struct {
		DataBase64 string `json:"dataBase64"`
		MediaType  string `json:"mediaType"`
		TotalBytes int64  `json:"totalBytes"`
		NextOffset *int64 `json:"nextOffset"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return WorkflowRunArtifactReadResult{}, fmt.Errorf("解析产物字节失败: %w", err)
	}
	if strings.TrimSpace(wire.MediaType) == "" || len(wire.MediaType) > WorkflowRunsMaxArtifactType {
		return WorkflowRunArtifactReadResult{}, fmt.Errorf("产物字节缺少合法 mediaType")
	}
	if wire.TotalBytes < 0 {
		return WorkflowRunArtifactReadResult{}, fmt.Errorf("产物字节 totalBytes 不能为负")
	}
	data, err := base64.StdEncoding.DecodeString(wire.DataBase64)
	if err != nil {
		return WorkflowRunArtifactReadResult{}, fmt.Errorf("产物字节 base64 非法: %w", err)
	}
	if len(data) > WorkflowArtifactMaxReadChunk {
		return WorkflowRunArtifactReadResult{}, fmt.Errorf("产物字节块超过 %d 字节", WorkflowArtifactMaxReadChunk)
	}
	if wire.NextOffset != nil && (*wire.NextOffset <= 0 || *wire.NextOffset > wire.TotalBytes) {
		return WorkflowRunArtifactReadResult{}, fmt.Errorf("产物字节 nextOffset 非法")
	}
	result := WorkflowRunArtifactReadResult{Data: data, MediaType: wire.MediaType, TotalBytes: wire.TotalBytes}
	if wire.NextOffset != nil {
		value := *wire.NextOffset
		result.NextOffset = &value
	}
	return result, nil
}

// CloneWorkflowRunArtifactsResult 复制产物清单。
func CloneWorkflowRunArtifactsResult(result WorkflowRunArtifactsResult) WorkflowRunArtifactsResult {
	clone := WorkflowRunArtifactsResult{Artifacts: make([]WorkflowRunArtifact, len(result.Artifacts))}
	for index, artifact := range result.Artifacts {
		clone.Artifacts[index] = artifact
		clone.Artifacts[index].Versions = make([]WorkflowRunArtifactVersion, len(artifact.Versions))
		for versionIndex, version := range artifact.Versions {
			copied := version
			copied.Spec = append(json.RawMessage(nil), version.Spec...)
			if version.Bytes != nil {
				value := *version.Bytes
				copied.Bytes = &value
			}
			clone.Artifacts[index].Versions[versionIndex] = copied
		}
		clone.Artifacts[index].Spec = append(json.RawMessage(nil), artifact.Spec...)
	}
	return clone
}

// CloneWorkflowRunArtifactDataResult 复制看板条目页。
func CloneWorkflowRunArtifactDataResult(result WorkflowRunArtifactDataResult) WorkflowRunArtifactDataResult {
	clone := WorkflowRunArtifactDataResult{Items: make([]WorkflowRunArtifactDataItem, len(result.Items)), HasMore: result.HasMore}
	for index, item := range result.Items {
		clone.Items[index] = item
		clone.Items[index].Item = append(json.RawMessage(nil), item.Item...)
	}
	return clone
}
