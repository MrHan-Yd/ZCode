package workbench

import (
	"testing"

	"zcode-native/internal/contracts"
)

func TestPromptLibraryListSearchSortPinAndDelete(t *testing.T) {
	api := promptFakeFixture()
	c := newPromptUITest(t, api)
	defer c.close()
	waitWorkbenchCondition(t, c.tester, func() bool { return c.prompts.Snapshot().Loaded })
	for _, text := range []string{"提示词库", "Alpha", ";review", "Beta", "Gamma", "alpha body", "置顶", "全部"} {
		if !c.tester.HasText(text) {
			t.Fatalf("提示词列表缺少 %q: %v", text, c.tester.Texts())
		}
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return !c.settings.Snapshot().Saving })
	if err := c.tester.Click("排序：名称"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return c.store.get().PromptLibrarySortMode == "name" })
	// 搜索只在本地过滤，不改服务端排序。
	c.view.state.settings.promptLibrary.query = "bet"
	c.tester.Frame()
	if c.tester.HasText("Alpha") || !c.tester.HasText("Beta") {
		t.Fatalf("搜索过滤错误: %v", c.tester.Texts())
	}
	c.view.state.settings.promptLibrary.query = ""
	c.tester.Frame()
	if err := c.tester.Click("置顶提示词 Beta"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		api.mu.Lock()
		defer api.mu.Unlock()
		return len(api.pinned) == 1 && api.pinned[0] && api.pinnedIDs[0] == "p2"
	})
	if err := c.tester.Click("删除提示词 Alpha"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("确定删除 Alpha？") {
		t.Fatal("删除确认未展示")
	}
	if err := c.tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if removed := api.removedIDs(); len(removed) != 0 {
		t.Fatalf("取消后不得删除: %v", removed)
	}
	if err := c.tester.Click("删除提示词 Alpha"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if err := c.tester.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return len(api.removedIDs()) == 1 })
}

func TestPromptLibraryReadOnlyWarningAndReset(t *testing.T) {
	api := promptFakeFixture()
	api.readOnly = true
	message := "提示词库文件损坏，已隔离到备份目录。"
	api.warning = &contracts.PromptLibraryWarning{Code: contracts.PromptWarningCorruptQuarantined, Message: message}
	c := newPromptUITest(t, api)
	defer c.close()
	waitWorkbenchCondition(t, c.tester, func() bool { return c.prompts.Snapshot().Loaded })
	if !c.tester.HasText(message) {
		t.Fatalf("损坏 warning 未展示: %v", c.tester.Texts())
	}
	for _, name := range []string{"新建", "编辑提示词 Alpha", "删除提示词 Alpha", "置顶提示词 Alpha"} {
		info, ok := c.tester.Access(name)
		if !ok || !info.Disabled {
			t.Fatalf("readOnly 时 %s 应禁用: %+v", name, info)
		}
	}
	if err := c.tester.Click("重建提示词库"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if !c.tester.HasText("确认重建") {
		t.Fatal("重建确认未展示")
	}
	if err := c.tester.Click("确认重建"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		snapshot := c.prompts.Snapshot()
		return api.resetCalls() == 1 && !snapshot.ReadOnly && snapshot.Warning == nil
	})
	waitWorkbenchCondition(t, c.tester, func() bool {
		info, ok := c.tester.Access("新建")
		return ok && !info.Disabled
	})
}

func TestPromptLibraryEditorValidationSaveAndFetchNotFound(t *testing.T) {
	api := promptFakeFixture()
	c := newPromptUITest(t, api)
	defer c.close()
	waitWorkbenchCondition(t, c.tester, func() bool { return c.prompts.Snapshot().Loaded })
	if err := c.tester.Click("新建"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	// 空标题必须被客户端校验拒绝，不发 RPC。
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if created := api.createdInputs(); len(created) != 0 {
		t.Fatalf("非法表单不应提交: %v", created)
	}
	form := &c.view.state.settings.promptLibrary.form
	form.title = "Review"
	form.content.Set("please review")
	c.tester.Frame()
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return len(api.createdInputs()) == 1 })
	waitWorkbenchCondition(t, c.tester, func() bool { return !c.view.state.settings.promptLibrary.form.open })
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("Review") })

	if err := c.tester.Click("编辑提示词 Review"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return form.loaded && form.content.String() == "please review" })
	form.content.Set("updated content")
	c.tester.Frame()
	if err := c.tester.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return len(api.updatedInputs()) == 1 })
	if got := api.updatedInputs()[0]; got.Content != "updated content" || got.Title != "Review" {
		t.Fatalf("更新输入错误: %+v", got)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return !c.view.state.settings.promptLibrary.form.open })
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("Alpha") })

	// Fetch not-found：编辑器关闭并在列表提示已删除。
	api.mu.Lock()
	api.getErr["p1"] = contracts.PromptLibraryMutationResult{Ok: false, Reason: contracts.PromptFailureNotFound}
	api.mu.Unlock()
	if err := c.tester.Click("编辑提示词 Alpha"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		return !c.view.state.settings.promptLibrary.form.open && c.tester.HasText("提示词不存在或已被删除。")
	})
}
