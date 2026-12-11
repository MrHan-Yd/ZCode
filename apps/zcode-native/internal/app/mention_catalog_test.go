package app

import (
	"context"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

func TestWorkbenchMentionCatalogPromptsGroup(t *testing.T) {
	fake := &promptLibraryFake{listResult: promptLibraryFixtureResult()}
	prompts := NewPromptLibraryController(fake, nil)
	defer prompts.Close()
	catalog := NewWorkbenchMentionCatalog(nil, nil, nil)
	catalog.SetPromptLibrary(prompts)
	ctx := context.Background()
	scope := mentionTestScope("/tmp/demo", "")

	var (
		candidates []contracts.MentionCandidate
		loading    bool
		err        error
	)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		candidates, loading, err = catalog.ListMentionCandidates(
			ctx, scope, contracts.MentionCategoryPrompts, "代码", 10)
		if !loading && len(candidates) > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if err != nil {
		t.Fatalf("prompts 分组查询失败: %v", err)
	}
	if len(candidates) != 1 || candidates[0].ID != "prompt:pl_1" ||
		candidates[0].Category != contracts.MentionCategoryPrompts ||
		candidates[0].Source != "prompt-library" || candidates[0].Markdown != "" {
		t.Fatalf("prompts 分组候选错误: %+v", candidates)
	}

	limited, _, _ := catalog.ListMentionCandidates(ctx, scope, contracts.MentionCategoryPrompts, "", 1)
	if len(limited) != 1 {
		t.Fatalf("limit 应生效: %+v", limited)
	}

	empty := NewWorkbenchMentionCatalog(nil, nil, nil)
	items, loading, err := empty.ListMentionCandidates(ctx, scope, contracts.MentionCategoryPrompts, "", 10)
	if items != nil || loading || err != nil {
		t.Fatalf("未注入提示词库应返回空: %+v %v %v", items, loading, err)
	}
}
