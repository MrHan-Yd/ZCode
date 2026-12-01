package app

import (
	"fmt"

	"zcode-native/internal/contracts"
)

// 本文件是 ND13 草稿引用的写入入口：所有增删都走 DraftController.Update，
// 保证 scope、revision、归一与持久化只有一条路径。

// AddReference 追加一条结构化引用；作用域元数据缺省时用草稿 scope 补齐。
func (c *DraftController) AddReference(scope contracts.DraftScope, reference contracts.DraftReference) bool {
	if c == nil {
		return false
	}
	if reference.Metadata.WorkspacePath == "" {
		reference.Metadata.WorkspacePath = scope.WorkspacePath
	}
	if reference.Metadata.WorkspaceIdentity == "" {
		reference.Metadata.WorkspaceIdentity = scope.WorkspaceIdentity
	}
	if reference.Metadata.RemoteSessionID == "" {
		reference.Metadata.RemoteSessionID = scope.RemoteSessionID
	}
	if reference.ID == "" {
		if normalized := contracts.NormalizeDraftReferences([]contracts.DraftReference{reference}, ""); len(normalized) == 1 {
			reference.ID = normalized[0].ID
		}
	}
	return c.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		reference.ID = uniqueReferenceID(draft.References, reference.ID)
		draft.References = append(draft.References, reference)
		return draft
	})
}

// uniqueReferenceID 允许同一文件被多次引用；每次插入使用不同 ID，移除只影响单项。
func uniqueReferenceID(existing []contracts.DraftReference, id string) string {
	used := make(map[string]struct{}, len(existing))
	for _, reference := range existing {
		used[reference.ID] = struct{}{}
	}
	if _, duplicate := used[id]; !duplicate {
		return id
	}
	for suffix := 2; ; suffix++ {
		candidate := fmt.Sprintf("%s#%d", id, suffix)
		if _, duplicate := used[candidate]; !duplicate {
			return candidate
		}
	}
}

// RemoveReference 按引用 id 移除单项；返回是否确有删除。
func (c *DraftController) RemoveReference(scope contracts.DraftScope, id string) bool {
	if c == nil || id == "" {
		return false
	}
	removed := false
	c.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		filtered := make([]contracts.DraftReference, 0, len(draft.References))
		for _, reference := range draft.References {
			if reference.ID == id {
				removed = true
				continue
			}
			filtered = append(filtered, reference)
		}
		draft.References = filtered
		return draft
	})
	return removed
}

// ClearReferences 移除全部引用；kind 非空时只移除该类型。
func (c *DraftController) ClearReferences(scope contracts.DraftScope, kind *contracts.ReferenceKind) bool {
	if c == nil {
		return false
	}
	removed := false
	c.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		if len(draft.References) == 0 {
			return draft
		}
		if kind == nil {
			removed = true
			draft.References = nil
			return draft
		}
		filtered := make([]contracts.DraftReference, 0, len(draft.References))
		for _, reference := range draft.References {
			if reference.Kind == *kind {
				removed = true
				continue
			}
			filtered = append(filtered, reference)
		}
		draft.References = filtered
		return draft
	})
	return removed
}

// SetReferenceStale 标记引用是否可能失效；产生引用的内容视图（文件/网页/PPTX/会话）负责校验。
func (c *DraftController) SetReferenceStale(scope contracts.DraftScope, id string, stale bool) bool {
	if c == nil || id == "" {
		return false
	}
	changed := false
	c.Update(scope, func(draft contracts.ComposerDraft) contracts.ComposerDraft {
		for index := range draft.References {
			if draft.References[index].ID != id || draft.References[index].Stale == stale {
				continue
			}
			draft.References[index].Stale = stale
			changed = true
		}
		return draft
	})
	return changed
}

// SendableDraft 用当前正文对账引用并生成发送文本；token 替换为 canonical markdown，
// 上下文引用追加为尾块。ND15 只负责把结果交给 CLI。
func (c *DraftController) SendableDraft(scope contracts.DraftScope, text string) contracts.ComposerDraft {
	draft := c.Snapshot(scope)
	draft.Text = text
	draft.References = contracts.ReconcileReferenceTokens(draft.References, text)
	draft.Text = contracts.BuildSendPrompt(draft)
	return draft
}
