package app

import (
	"zcode-native/internal/contracts"
)

// SubmitRequest 是一次 composer 提交的冻结输入。
type SubmitRequest struct {
	Target            contracts.AttachmentTarget
	Text              string
	Attachments       []contracts.AttachmentRef
	Intent            contracts.SubmissionIntent
	RequestedDelivery contracts.Delivery
	HeldQueue         *contracts.HeldQueueDecision
	// ContextRefs 是导入分享 handover；最多 1 条，正文由 runtime provenance 解析。
	ContextRefs []contracts.SharedContextRef
	// OrchestrationInput 是活动编排 run 期间的输入语义；空表示省略。
	OrchestrationInput contracts.OrchestrationInputMode
}

// SubmitOutcome 是提交结论；UI 只读该快照。
type SubmitOutcome struct {
	Status       SubmitStatus
	SessionID    string
	CommandID    string
	Delivery     contracts.Delivery
	ReasonCode   string
	Message      string
	QueueItemIDs []string
	Recovery     bool
	// Disposition 是 editUserQuery 的服务端裁决（rewind/fork/blocked）。
	Disposition string
	// Applied 是 applyFileRewind 是否已执行。
	Applied bool
	// Response 是 applyFileRewind 的人类可读结论。
	Response string
	// Preview 是回滚预检（applyFileRewind ACK 携带）。
	Preview *contracts.FileRewindPreview
	// ND29：工作流 run 联接键与修订 lineage。
	RunID           string
	ToolCallID      string
	SupersededRunID string
}
