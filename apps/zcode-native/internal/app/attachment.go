package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// AttachmentStatus 是 composer 附件状态机。
type AttachmentStatus string

const (
	// AttachmentStatusWaitingSession 表示等待会话可用。
	AttachmentStatusWaitingSession AttachmentStatus = "waitingSession"
	// AttachmentStatusQueued 表示已入队等待上传。
	AttachmentStatusQueued AttachmentStatus = "queued"
	// AttachmentStatusUploading 表示分片上传中。
	AttachmentStatusUploading AttachmentStatus = "uploading"
	// AttachmentStatusCommitting 表示已发完分片、等待 commit。
	AttachmentStatusCommitting AttachmentStatus = "committing"
	// AttachmentStatusReady 表示已有可用 ref。
	AttachmentStatusReady AttachmentStatus = "ready"
	// AttachmentStatusFailed 表示失败；需用户显式重试。
	AttachmentStatusFailed AttachmentStatus = "failed"
)

// AttachmentOwnership 区分 composer 自有与 session 已接管。
type AttachmentOwnership string

const (
	// AttachmentOwnershipComposer 允许上传、取消、重试与清理。
	AttachmentOwnershipComposer AttachmentOwnership = "composer"
	// AttachmentOwnershipSession 来自权威队列，只展示与发送。
	AttachmentOwnershipSession AttachmentOwnership = "session"
)

// AttachmentErrorKind 标记失败是否可自动重试。
type AttachmentErrorKind string

const (
	// AttachmentErrorTransient 是可自动重试一次的瞬时错误。
	AttachmentErrorTransient AttachmentErrorKind = "transient"
	// AttachmentErrorPermanent 是结构性错误。
	AttachmentErrorPermanent AttachmentErrorKind = "permanent"
	// AttachmentErrorRuntimeRestarted 是 runtime 换代导致的中断。
	AttachmentErrorRuntimeRestarted AttachmentErrorKind = "runtimeRestarted"
)

const (
	attachmentUploadConcurrency   = 2
	attachmentRetryDelay          = 500 * time.Millisecond
	attachmentRuntimeRetryLimit   = 5
	attachmentDefaultOperationTag = "prompt-attachment"
)

// ErrAttachmentUploaderUnavailable 表示 Host 上传端口未装配。
var ErrAttachmentUploaderUnavailable = errors.New("附件上传端口不可用")

// AttachmentItem 是一条附件的完整状态；字节内容不在快照里。
type AttachmentItem struct {
	contracts.ComposerAttachment
	ReferenceOwnership       AttachmentOwnership
	Status                   AttachmentStatus
	Progress                 int
	Error                    string
	ErrorKind                AttachmentErrorKind
	Ref                      *contracts.AttachmentRef
	OperationID              string
	AutoRetryCount           int
	RuntimeRebuildRetryCount int
	Staged                   bool
	Adopted                  bool
	LocalZeroCopy            bool
	ShowComplete             bool
}

// Ready 判断附件是否已具备发送条件。
func (i AttachmentItem) Ready() bool {
	return i.Status == AttachmentStatusReady && i.Ref != nil
}

type attachmentQueueEntry struct {
	scopeKey string
	id       string
}

// AttachmentController 是窗口内 composer 附件的唯一所有者。
//
// 按 DraftScope（workspace identity + session）隔离；本地路径附件零拷贝直接 ready，
// 无路径附件按 target.sessionId 入队或等待会话。关闭/移除会取消在途读取与上传事务。
type AttachmentController struct {
	uploader ports.AttachmentUploader
	files    ports.AttachmentFiles
	notify   func()
	ctx      context.Context
	cancel   context.CancelFunc

	now   func() time.Time
	newID func() string

	mu            sync.Mutex
	scopes        map[string][]AttachmentItem
	targets       map[string]contracts.AttachmentTarget
	inline        map[string][]byte
	queue         []attachmentQueueEntry
	inflight      map[string]context.CancelFunc
	retryTimers   map[string]*time.Timer
	activeUploads int
	closed        bool
}

// NewAttachmentController 构造附件控制器；uploader/files 可为 nil（降级运行）。
func NewAttachmentController(uploader ports.AttachmentUploader, files ports.AttachmentFiles, notify func()) *AttachmentController {
	ctx, cancel := context.WithCancel(context.Background())
	return &AttachmentController{
		uploader:    uploader,
		files:       files,
		notify:      notify,
		ctx:         ctx,
		cancel:      cancel,
		now:         time.Now,
		newID:       newAttachmentID,
		scopes:      map[string][]AttachmentItem{},
		targets:     map[string]contracts.AttachmentTarget{},
		inline:      map[string][]byte{},
		inflight:    map[string]context.CancelFunc{},
		retryTimers: map[string]*time.Timer{},
	}
}

// SetNotify 替换重绘回调；允许窗口创建后接入。
func (c *AttachmentController) SetNotify(notify func()) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.notify = notify
	c.mu.Unlock()
}

// Snapshot 返回 scope 的附件副本。
func (c *AttachmentController) Snapshot(scope contracts.DraftScope) []AttachmentItem {
	if c == nil || scope.Validate() != nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	items := c.scopes[scope.Key()]
	return append([]AttachmentItem(nil), items...)
}

// HasUnready 判断 scope 是否仍有未就绪附件。
func (c *AttachmentController) HasUnready(scope contracts.DraftScope) bool {
	for _, item := range c.Snapshot(scope) {
		if !item.Ready() {
			return true
		}
	}
	return false
}

// AddPaths 按顺序加入本地路径附件；超过槽位的部分被忽略。
func (c *AttachmentController) AddPaths(scope contracts.DraftScope, paths []string, source contracts.AttachmentSourceKind) (int, bool) {
	if c == nil || scope.Validate() != nil {
		return 0, false
	}
	prepared := make([]contracts.ComposerAttachment, 0, len(paths))
	for _, path := range paths {
		trimmed := strings.TrimSpace(path)
		if trimmed == "" {
			continue
		}
		filename := contracts.BasenameFromPath(trimmed)
		prepared = append(prepared, contracts.ComposerAttachment{
			ID:         c.newID(),
			FileName:   filename,
			MIMEType:   contracts.InferAttachmentMIME(filename),
			LocalPath:  trimmed,
			SourceKind: source,
		})
	}
	return c.addPrepared(scope, prepared, nil)
}

// AddClipboardText 把长文本落为临时 .txt 附件。
func (c *AttachmentController) AddClipboardText(scope contracts.DraftScope, text string) error {
	if c == nil || scope.Validate() != nil {
		return fmt.Errorf("附件 scope 非法")
	}
	if c.files == nil {
		return fmt.Errorf("附件临时文件端口不可用")
	}
	filename := contracts.ClipboardTextAttachmentFilename(c.now())
	path, err := c.files.WriteTemp(filename, []byte(text))
	if err != nil {
		return fmt.Errorf("写入剪贴板文本失败: %w", err)
	}
	attachment := contracts.ComposerAttachment{
		ID:         c.newID(),
		FileName:   filename,
		MIMEType:   "text/plain",
		SizeBytes:  int64(len(text)),
		LocalPath:  path,
		SourceKind: contracts.AttachmentSourceClipboardText,
		LineCount:  contracts.CountClipboardTextLines(text),
		CharCount:  len([]rune(text)),
	}
	c.addPrepared(scope, []contracts.ComposerAttachment{attachment}, nil)
	return nil
}

// AddClipboardImage 把剪贴板图片落为临时文件附件。
func (c *AttachmentController) AddClipboardImage(scope contracts.DraftScope, data []byte, mime string) error {
	if c == nil || scope.Validate() != nil {
		return fmt.Errorf("附件 scope 非法")
	}
	if len(data) == 0 {
		return fmt.Errorf("剪贴板图片为空")
	}
	if c.files == nil {
		return fmt.Errorf("附件临时文件端口不可用")
	}
	mime = contracts.NormalizeAttachmentMIME(mime)
	if mime == "" {
		mime = "image/png"
	}
	filename := fmt.Sprintf("pasted-image-%s.png", c.now().Format("20060102-150405"))
	path, err := c.files.WriteTemp(filename, data)
	if err != nil {
		return fmt.Errorf("写入剪贴板图片失败: %w", err)
	}
	attachment := contracts.ComposerAttachment{
		ID:         c.newID(),
		FileName:   filename,
		MIMEType:   mime,
		SizeBytes:  int64(len(data)),
		LocalPath:  path,
		SourceKind: contracts.AttachmentSourceClipboardImage,
	}
	c.addPrepared(scope, []contracts.ComposerAttachment{attachment}, nil)
	return nil
}

// AddInline 加入无本地路径的内联附件；有会话时走上传事务。
func (c *AttachmentController) AddInline(scope contracts.DraftScope, filename, mime string, data []byte) (string, error) {
	if c == nil || scope.Validate() != nil {
		return "", fmt.Errorf("附件 scope 非法")
	}
	attachment := contracts.ComposerAttachment{
		ID:        c.newID(),
		FileName:  filename,
		MIMEType:  contracts.NormalizeAttachmentMIME(mime),
		SizeBytes: int64(len(data)),
	}
	if err := attachment.Validate(); err != nil {
		return "", err
	}
	c.addPrepared(scope, []contracts.ComposerAttachment{attachment}, data)
	return attachment.ID, nil
}

func (c *AttachmentController) addPrepared(scope contracts.DraftScope, prepared []contracts.ComposerAttachment, inline []byte) (int, bool) {
	if len(prepared) == 0 {
		return 0, false
	}
	target := targetFromScope(scope)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return 0, false
	}
	key := scope.Key()
	c.targets[key] = target
	remaining := contracts.MaxChatAttachments - len(c.scopes[key])
	limited := false
	if remaining <= 0 {
		c.mu.Unlock()
		return 0, true
	}
	if len(prepared) > remaining {
		prepared = prepared[:remaining]
		limited = true
	}
	items := make([]AttachmentItem, 0, len(prepared))
	for index, attachment := range prepared {
		if attachment.Validate() != nil {
			continue
		}
		item := AttachmentItem{
			ComposerAttachment: attachment,
			ReferenceOwnership: AttachmentOwnershipComposer,
			OperationID:        newAttachmentOperationID(c.newID),
		}
		if attachment.LocalPath != "" {
			ref := contracts.AttachmentRef{
				Ref:      attachment.LocalPath,
				FileName: attachment.FileName,
				MIMEType: attachment.MIMEType,
				Bytes:    attachment.SizeBytes,
			}
			item.Status = AttachmentStatusReady
			item.Progress = 100
			item.Ref = &ref
			item.LocalZeroCopy = true
		} else if target.SessionReady() {
			item.Status = AttachmentStatusQueued
			if inline != nil && index == 0 {
				c.inline[itemKey(key, attachment.ID)] = append([]byte(nil), inline...)
			}
			c.queue = append(c.queue, attachmentQueueEntry{scopeKey: key, id: attachment.ID})
		} else {
			item.Status = AttachmentStatusWaitingSession
			if inline != nil && index == 0 {
				c.inline[itemKey(key, attachment.ID)] = append([]byte(nil), inline...)
			}
		}
		items = append(items, item)
	}
	c.scopes[key] = append(c.scopes[key], items...)
	c.pumpLocked()
	c.mu.Unlock()
	c.fireNotify()
	return len(items), limited
}
