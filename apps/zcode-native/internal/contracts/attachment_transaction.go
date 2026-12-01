package contracts

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// 本文件是 ND14 附件上传/读取的纯协议合同：AttachmentRef、begin/chunk/commit/abort、
// read range 与分片/base64/checksum 边界。对应
// packages/shared/src/zcode-protocol-v4/transport.ts 与
// packages/ui/src/v4/attachmentUploadTransaction.ts。不含 IO 与进程。

// 上传与读取边界；与 PROTOCOL_V4_LIMITS 对齐。
const (
	// AttachmentMaxBytes 是单个附件整文件上限。
	AttachmentMaxBytes = 20 * 1024 * 1024
	// AttachmentChunkMaxBytes 是单次 chunk/read 解码后的字节上限。
	AttachmentChunkMaxBytes = 512 * 1024
	// AttachmentUploadMaxChunks 是一次上传允许的最大分片数。
	AttachmentUploadMaxChunks = 64
	// AttachmentUploadChunkBytes 是客户端分片大小；384KiB 可被 3 整除，末片外无 padding。
	AttachmentUploadChunkBytes = 384 * 1024
	// AttachmentPreviewMaxBytes 是已发送附件预览的总字节上限。
	AttachmentPreviewMaxBytes = 30 * 1024 * 1024
)

var (
	attachmentUploadIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]*$`)
	attachmentMIMEPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*$`)
	attachmentChecksumPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// AttachmentRef 仅承载已提交内容引用与展示元信息；内容本体不进入 command/topic frame。
type AttachmentRef struct {
	Ref        string `json:"ref"`
	FileName   string `json:"fileName"`
	MIMEType   string `json:"mime"`
	Bytes      int64  `json:"bytes"`
	PreviewRef string `json:"previewRef,omitempty"`
}

// Validate 校验引用与展示元信息。
func (r AttachmentRef) Validate() error {
	if strings.TrimSpace(r.Ref) == "" {
		return fmt.Errorf("附件引用缺少 ref")
	}
	if strings.TrimSpace(r.FileName) == "" || strings.TrimSpace(r.MIMEType) == "" {
		return fmt.Errorf("附件引用缺少文件名或 MIME")
	}
	if r.Bytes < 0 {
		return fmt.Errorf("附件引用字节数不能为负")
	}
	return nil
}

// ValidAttachmentUploadID 判断 uploadId 是否符合协议字符集与长度。
func ValidAttachmentUploadID(id string) bool {
	return len(id) > 0 && len(id) <= 128 && attachmentUploadIDPattern.MatchString(id)
}

// ValidAttachmentChecksum 判断 checksum 是否为 sha256:<64 hex>。
func ValidAttachmentChecksum(checksum string) bool {
	return attachmentChecksumPattern.MatchString(checksum)
}

// AttachmentChecksum 计算整文件 SHA-256 并返回 sha256:<hex>。
func AttachmentChecksum(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// AttachmentChunkCount 返回按 384KiB 切分的分片数；零字节为 0 片。
func AttachmentChunkCount(totalBytes int64) int {
	if totalBytes <= 0 {
		return 0
	}
	return int((totalBytes + AttachmentUploadChunkBytes - 1) / AttachmentUploadChunkBytes)
}

// AttachmentChunkRange 返回分片的半开字节区间；越界返回错误。
func AttachmentChunkRange(totalBytes int64, index int) (int64, int64, error) {
	if totalBytes < 0 || index < 0 {
		return 0, 0, fmt.Errorf("附件分片索引或总字节非法")
	}
	start := int64(index) * AttachmentUploadChunkBytes
	if start >= totalBytes {
		return 0, 0, fmt.Errorf("附件分片索引 %d 超出总字节", index)
	}
	end := start + AttachmentUploadChunkBytes
	if end > totalBytes {
		end = totalBytes
	}
	return start, end, nil
}

// EncodeAttachmentChunk 编码一个分片；索引越界返回错误。
func EncodeAttachmentChunk(data []byte, index int) (string, error) {
	start, end, err := AttachmentChunkRange(int64(len(data)), index)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data[start:end]), nil
}

// DecodeAttachmentBase64 严格解码标准 base64，并校验解码长度。
func DecodeAttachmentBase64(data string) ([]byte, error) {
	length, err := DecodedBase64ByteLength(data)
	if err != nil {
		return nil, err
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("附件 base64 非法: %w", err)
	}
	if int64(len(decoded)) != length {
		return nil, fmt.Errorf("附件 base64 长度不一致")
	}
	return decoded, nil
}

// DecodedBase64ByteLength 只按字符与 padding 计算解码后字节数，不分配缓冲区。
func DecodedBase64ByteLength(data string) (int64, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if len(data)%4 != 0 {
		return 0, fmt.Errorf("附件 base64 长度不是 4 的倍数")
	}
	padding := int64(0)
	if strings.HasSuffix(data, "==") {
		padding = 2
	} else if strings.HasSuffix(data, "=") {
		padding = 1
	}
	contentLength := len(data) - int(padding)
	for index := 0; index < contentLength; index++ {
		code := data[index]
		valid := (code >= 65 && code <= 90) || (code >= 97 && code <= 122) ||
			(code >= 48 && code <= 57) || code == 43 || code == 47
		if !valid {
			return 0, fmt.Errorf("附件 base64 含非法字符")
		}
	}
	for index := contentLength; index < len(data); index++ {
		if data[index] != 61 {
			return 0, fmt.Errorf("附件 base64 padding 非法")
		}
	}
	return int64(len(data)/4*3) - padding, nil
}

// AttachmentTarget 是附件操作的目标；sessionId 为空表示尚未创建会话。
type AttachmentTarget struct {
	WorkspacePath     string `json:"workspacePath"`
	WorkspaceIdentity string `json:"workspaceIdentity,omitempty"`
	RemoteSessionID   string `json:"remoteSessionId,omitempty"`
	SessionID         string `json:"sessionId,omitempty"`
}

// IdentityKey 返回 workspace 身份 key。
func (t AttachmentTarget) IdentityKey() string {
	return IdentityKey(t.WorkspaceIdentity, t.WorkspacePath)
}

// Remote 判断目标是否按远端语义处理。
//
// 只有 remoteSessionId 是远端标记；workspaceIdentity 在本地也用于身份隔离，
// 不能单凭它把本地 workspace 判成远端（否则本地附件会永远等待会话）。
func (t AttachmentTarget) Remote() bool {
	return strings.TrimSpace(t.RemoteSessionID) != ""
}

// SessionReady 判断目标是否具备上传条件：必须先有 sessionId。
func (t AttachmentTarget) SessionReady() bool {
	return strings.TrimSpace(t.SessionID) != ""
}

// AttachmentBeginParams 是 begin 事务入参。
type AttachmentBeginParams struct {
	Target      AttachmentTarget `json:"-"`
	UploadID    string           `json:"uploadId"`
	FileName    string           `json:"fileName"`
	MIMEType    string           `json:"mime"`
	TotalBytes  int64            `json:"totalBytes"`
	TotalChunks int              `json:"totalChunks"`
	Checksum    string           `json:"checksum"`
}

// Validate 校验上传元数据、分片数一致性与 zero-byte 规则。
func (p AttachmentBeginParams) Validate() error {
	if strings.TrimSpace(p.Target.SessionID) == "" {
		return fmt.Errorf("附件上传缺少 sessionId")
	}
	if !ValidAttachmentUploadID(p.UploadID) {
		return fmt.Errorf("附件上传 uploadId 非法")
	}
	if p.FileName == "" || len(p.FileName) > 255 || strings.ContainsAny(p.FileName, "\x00\r\n") {
		return fmt.Errorf("附件上传文件名 illegal")
	}
	if !attachmentMIMEPattern.MatchString(p.MIMEType) {
		return fmt.Errorf("附件上传 MIME 非法")
	}
	if p.TotalBytes < 0 || p.TotalBytes > AttachmentMaxBytes {
		return fmt.Errorf("附件上传总字节超限")
	}
	if p.TotalChunks < 0 || p.TotalChunks > AttachmentUploadMaxChunks {
		return fmt.Errorf("附件上传分片数超限")
	}
	if !ValidAttachmentChecksum(p.Checksum) {
		return fmt.Errorf("附件上传 checksum 非法")
	}
	if (p.TotalBytes == 0) != (p.TotalChunks == 0) {
		return fmt.Errorf("零字节上传必须声明零分片")
	}
	if p.TotalChunks != AttachmentChunkCount(p.TotalBytes) {
		return fmt.Errorf("附件上传分片数与总字节不一致")
	}
	return nil
}

// AttachmentBeginResult 是 begin 返回值；staging 续传或 committed 幂等命中。
type AttachmentBeginResult struct {
	UploadID       string `json:"uploadId"`
	State          string `json:"state"`
	NextChunkIndex int    `json:"nextChunkIndex"`
	Ref            string `json:"ref,omitempty"`
}

// Validate 严格校验 begin 结果。
func (r AttachmentBeginResult) Validate() error {
	if !ValidAttachmentUploadID(r.UploadID) {
		return fmt.Errorf("begin 返回非法 uploadId")
	}
	if r.NextChunkIndex < 0 {
		return fmt.Errorf("begin 返回非法 nextChunkIndex")
	}
	switch r.State {
	case "staging":
		if r.Ref != "" {
			return fmt.Errorf("staging 结果不应带 ref")
		}
	case "committed":
		if strings.TrimSpace(r.Ref) == "" {
			return fmt.Errorf("committed 结果缺少 ref")
		}
	default:
		return fmt.Errorf("未知 begin 状态 %q", r.State)
	}
	return nil
}

// AttachmentChunkParams 是分片入参；Target 只用于路由，不进入方法参数。
type AttachmentChunkParams struct {
	Target     AttachmentTarget `json:"-"`
	UploadID   string           `json:"uploadId"`
	SessionID  string           `json:"sessionId"`
	ChunkIndex int              `json:"chunkIndex"`
	DataBase64 string           `json:"dataBase64"`
}

// Validate 校验分片索引与解码后字节上限。
func (p AttachmentChunkParams) Validate() error {
	if !ValidAttachmentUploadID(p.UploadID) || strings.TrimSpace(p.SessionID) == "" {
		return fmt.Errorf("附件分片缺少 uploadId/sessionId")
	}
	if p.ChunkIndex < 0 {
		return fmt.Errorf("附件分片索引非法")
	}
	length, err := DecodedBase64ByteLength(p.DataBase64)
	if err != nil {
		return err
	}
	if length > AttachmentChunkMaxBytes {
		return fmt.Errorf("附件分片超过解码上限")
	}
	return nil
}

// AttachmentChunkResult 是分片返回值。
type AttachmentChunkResult struct {
	UploadID       string `json:"uploadId"`
	NextChunkIndex int    `json:"nextChunkIndex"`
}

// AttachmentTerminalParams 是 commit/abort 入参；Target 只用于路由。
type AttachmentTerminalParams struct {
	Target    AttachmentTarget `json:"-"`
	UploadID  string           `json:"uploadId"`
	SessionID string           `json:"sessionId"`
}

// Validate 校验终止操作参数。
func (p AttachmentTerminalParams) Validate() error {
	if !ValidAttachmentUploadID(p.UploadID) || strings.TrimSpace(p.SessionID) == "" {
		return fmt.Errorf("附件终止操作缺少 uploadId/sessionId")
	}
	return nil
}

// AttachmentCommitResult 是 commit 返回值。
type AttachmentCommitResult struct {
	Ref string `json:"ref"`
}

// Validate 校验 commit ref。
func (r AttachmentCommitResult) Validate() error {
	if strings.TrimSpace(r.Ref) == "" {
		return fmt.Errorf("附件 commit 结果缺少 ref")
	}
	return nil
}

// AttachmentReadParams 是已发送附件预览的 range 查询；Target 只用于路由。
type AttachmentReadParams struct {
	Target          AttachmentTarget `json:"-"`
	SessionID       string           `json:"sessionId"`
	Ref             string           `json:"ref"`
	TargetRow       json.RawMessage  `json:"target,omitempty"`
	AttachmentIndex *int             `json:"attachmentIndex,omitempty"`
	Offset          int64            `json:"offset"`
	Limit           int              `json:"limit"`
}

// Validate 校验 offset/limit 与 target/attachmentIndex 成对约束。
func (p AttachmentReadParams) Validate() error {
	if strings.TrimSpace(p.SessionID) == "" || strings.TrimSpace(p.Ref) == "" {
		return fmt.Errorf("附件读取缺少 sessionId/ref")
	}
	if p.Offset < 0 || p.Offset > AttachmentPreviewMaxBytes {
		return fmt.Errorf("附件读取 offset 越界")
	}
	if p.Limit <= 0 || p.Limit > AttachmentChunkMaxBytes {
		return fmt.Errorf("附件读取 limit 越界")
	}
	hasTarget := len(p.TargetRow) > 0
	if hasTarget != (p.AttachmentIndex != nil) {
		return fmt.Errorf("附件读取 target 与 attachmentIndex 必须成对出现")
	}
	if p.AttachmentIndex != nil && *p.AttachmentIndex < 0 {
		return fmt.Errorf("附件读取 attachmentIndex 非法")
	}
	return nil
}

// AttachmentReadResult 是已发送附件预览的 range 返回。
type AttachmentReadResult struct {
	DataBase64 string `json:"dataBase64"`
	MediaType  string `json:"mediaType"`
	TotalBytes int64  `json:"totalBytes"`
	NextOffset *int64 `json:"nextOffset"`
}

// Validate 校验媒体类型、总字节、分片与 nextOffset 边界。
func (r AttachmentReadResult) Validate() error {
	lower := strings.ToLower(NormalizeAttachmentMIME(r.MediaType))
	if !strings.HasPrefix(lower, "image/") && !strings.HasPrefix(lower, "video/") && lower != PDFMIMEType {
		return fmt.Errorf("附件预览只支持图片/视频/PDF")
	}
	if r.TotalBytes < 0 || r.TotalBytes > AttachmentPreviewMaxBytes {
		return fmt.Errorf("附件预览总字节越界")
	}
	if strings.HasPrefix(lower, "image/") && r.TotalBytes > AttachmentMaxBytes {
		return fmt.Errorf("图片预览超过整文件上限")
	}
	length, err := DecodedBase64ByteLength(r.DataBase64)
	if err != nil {
		return err
	}
	if length > AttachmentChunkMaxBytes {
		return fmt.Errorf("附件预览分片超过解码上限")
	}
	if r.NextOffset != nil {
		if *r.NextOffset <= 0 || *r.NextOffset > r.TotalBytes {
			return fmt.Errorf("附件预览 nextOffset 越界")
		}
	}
	return nil
}
