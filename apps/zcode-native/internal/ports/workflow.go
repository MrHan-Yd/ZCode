package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// WorkflowQueryGateway 是 ND30 工作流 journal 只读查询端口。
//
// 查询不推进 conversation revision，也不写入 workflowRuns 投影；
// run/journal/artifact 的权威事实始终在 CLI。旧 runtime 缺方法时由 transport
// 返回 BridgeError，app 层分类为能力缺席。
type WorkflowQueryGateway interface {
	// WorkflowRunEvents 调用 conversationWorkflowRunEventsV4。
	WorkflowRunEvents(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunEventsParams) (contracts.WorkflowRunEventsResult, error)
	// WorkflowRunsQuery 调用 conversationWorkflowRunsV4（journal 枚举，冷恢复用）。
	WorkflowRunsQuery(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunsQueryParams) (contracts.WorkflowRunsQueryResult, error)
	// WorkflowRunArtifacts 调用 conversationWorkflowRunArtifactsV4。
	WorkflowRunArtifacts(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunArtifactsParams) (contracts.WorkflowRunArtifactsResult, error)
	// WorkflowRunArtifactData 调用 conversationWorkflowRunArtifactDataV4。
	WorkflowRunArtifactData(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunArtifactDataParams) (contracts.WorkflowRunArtifactDataResult, error)
	// WorkflowRunArtifactRead 调用 conversationWorkflowRunArtifactReadV4。
	WorkflowRunArtifactRead(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunArtifactReadParams) (contracts.WorkflowRunArtifactReadResult, error)
	// WorkflowRunWorkspace 调用 conversationWorkflowRunWorkspaceV4。
	WorkflowRunWorkspace(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunWorkspaceParams) (contracts.WorkflowRunWorkspaceResult, error)
	// WorkflowRunNodeResult 调用 conversationWorkflowRunNodeResultV4。
	WorkflowRunNodeResult(ctx context.Context, target contracts.AttachmentTarget, params contracts.WorkflowRunNodeResultParams) (contracts.WorkflowRunNodeResult, error)
}
