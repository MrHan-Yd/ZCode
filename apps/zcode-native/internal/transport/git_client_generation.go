package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

var gitGenerateWire = gitWireObject(map[string]gitWireRule{
	"message": gitWireName, "providerId": gitWireName, "model": gitWireName,
})

// GenerateCommitMessage 返回当前公开服务的最终 Promise 结果，不订阅/伪造流式进度。
func (c *GitClient) GenerateCommitMessage(ctx context.Context, target contracts.GitTarget, request contracts.GitGenerateRequest) (contracts.GitGenerateResult, error) {
	if _, err := gitTargetParams(target, true); err != nil {
		return contracts.GitGenerateResult{}, err
	}
	if err := request.Validate(); err != nil {
		return contracts.GitGenerateResult{}, err
	}
	fields := map[string]any{"includeUnstaged": request.IncludeUnstaged}
	if request.Locale != "" {
		fields["locale"] = request.Locale
	}
	for name, paths := range map[string][]string{
		"currentSessionFilePaths": request.CurrentSessionFilePaths, "excludePaths": request.ExcludePaths, "stagedPaths": request.StagedPaths,
	} {
		if paths != nil {
			if err := gitInputPaths(paths, false); err != nil {
				return contracts.GitGenerateResult{}, err
			}
			fields[name] = paths
		}
	}
	if request.ConversationContext != nil {
		if request.ConversationContext.OmittedMessageCount < 0 {
			return contracts.GitGenerateResult{}, fmt.Errorf("Git 会话省略消息数必须非负")
		}
		contextCopy := *request.ConversationContext
		contextCopy.Messages = contracts.NonNilSlice(contextCopy.Messages)
		fields["conversationContext"] = contextCopy
	}
	if request.Selection != nil {
		selection, err := gitEncodeSelection(request.Selection)
		if err != nil {
			return contracts.GitGenerateResult{}, err
		}
		fields["selection"] = selection
	}
	return gitQuery[contracts.GitGenerateResult](c, ctx, target, "generateCommitMessage", true, fields, gitGenerateWire)
}

type gitSelectionOptionsWire struct {
	ReasoningLevel string `json:"reasoningLevel,omitempty"`
}

type gitSelectionWire struct {
	ProviderID string                   `json:"providerId"`
	ModelID    string                   `json:"modelId"`
	Options    *gitSelectionOptionsWire `json:"options,omitempty"`
}

var gitSelectionSchema = gitWireObject(map[string]gitWireRule{
	"providerId": gitWireName, "modelId": gitWireName,
	"options": gitWireOptional(gitWireObject(map[string]gitWireRule{
		"reasoningLevel": gitWireOptional(gitWireName),
	})),
})

func gitEncodeSelection(selection *contracts.DraftModelSelection) (*gitSelectionWire, error) {
	if selection == nil {
		return nil, nil
	}
	if err := selection.Validate(); err != nil {
		return nil, err
	}
	wire := &gitSelectionWire{ProviderID: strings.TrimSpace(selection.ProviderID), ModelID: strings.TrimSpace(selection.ModelID)}
	if selection.ReasoningLevel != "" {
		level := strings.TrimSpace(selection.ReasoningLevel)
		if level == "" {
			return nil, fmt.Errorf("Git 模型 reasoningLevel 不能是空白")
		}
		wire.Options = &gitSelectionOptionsWire{ReasoningLevel: level}
	}
	return wire, nil
}

func gitDecodeSelection(raw json.RawMessage) (*contracts.DraftModelSelection, error) {
	wire, err := gitDecode[gitSelectionWire](raw, gitSelectionSchema)
	if err != nil {
		return nil, err
	}
	selection := &contracts.DraftModelSelection{ProviderID: strings.TrimSpace(wire.ProviderID), ModelID: strings.TrimSpace(wire.ModelID)}
	if wire.Options != nil {
		selection.ReasoningLevel = strings.TrimSpace(wire.Options.ReasoningLevel)
	}
	return selection, nil
}
