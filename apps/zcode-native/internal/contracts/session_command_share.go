package contracts

import (
	"fmt"
	"strings"
)

// CreateSelectionSideSessionPayload 从父会话派生侧聊 child。
//
// 父会话由 envelope.sessionId 指定；服务端从父 record 派生完整运行配置。
// firstInput 缺省时 child 保持空副屏，选区引用写入 child 草稿而不是这里。
type CreateSelectionSideSessionPayload struct {
	FirstInput *SelectionSideSessionFirstInput `json:"firstInput,omitempty"`
}

// SelectionSideSessionFirstInput 是侧聊 child 的可选首发。
type SelectionSideSessionFirstInput struct {
	Text           string                 `json:"text"`
	ModelSelection *CommandModelSelection `json:"modelSelection,omitempty"`
}

// Validate 校验首发正文与可选模型选择。
func (p CreateSelectionSideSessionPayload) Validate() error {
	if p.FirstInput == nil {
		return nil
	}
	if strings.TrimSpace(p.FirstInput.Text) == "" {
		return fmt.Errorf("侧聊首发缺少正文")
	}
	if p.FirstInput.ModelSelection != nil {
		return p.FirstInput.ModelSelection.Validate()
	}
	return nil
}

// DiscardSharedContextPayload 显式丢弃导入的分享上下文。
type DiscardSharedContextPayload struct {
	ContextID string `json:"contextId"`
}

// Validate 校验 contextId。
func (p DiscardSharedContextPayload) Validate() error {
	if strings.TrimSpace(p.ContextID) == "" {
		return fmt.Errorf("discardSharedContext 缺少 contextId")
	}
	return nil
}

// SendTextPayload 是 sendText 的 payload。
type SendTextPayload struct {
	Text                     string                 `json:"text"`
	Attachments              []AttachmentRef        `json:"attachments,omitempty"`
	RequestedDelivery        Delivery               `json:"requestedDelivery,omitempty"`
	HeldQueueDisposition     HeldQueueDisposition   `json:"heldQueueDisposition,omitempty"`
	ExpectedHeldQueueItemIDs []string               `json:"expectedHeldQueueItemIds,omitempty"`
	ModelSelection           *CommandModelSelection `json:"modelSelection,omitempty"`
	Mode                     string                 `json:"mode,omitempty"`
	PlanEnabled              *bool                  `json:"planEnabled,omitempty"`
	// OrchestrationInput 是活动编排 run 期间的输入语义；无活动 run 时省略。
	OrchestrationInput OrchestrationInputMode `json:"orchestrationInput,omitempty"`
	// ContextRefs 只允许当前会话的已导入分享上下文，最多 1 条。
	ContextRefs []SharedContextRef `json:"context_refs,omitempty"`
}

// SendGoalPayload 是 sendGoalCommand 的 payload；held 面与 sendText 相同。
type SendGoalPayload struct {
	Text                     string                 `json:"text"`
	DisplayText              string                 `json:"displayText,omitempty"`
	ModelSelection           *CommandModelSelection `json:"modelSelection,omitempty"`
	Mode                     string                 `json:"mode,omitempty"`
	PlanEnabled              *bool                  `json:"planEnabled,omitempty"`
	HeldQueueDisposition     HeldQueueDisposition   `json:"heldQueueDisposition,omitempty"`
	ExpectedHeldQueueItemIDs []string               `json:"expectedHeldQueueItemIds,omitempty"`
}
