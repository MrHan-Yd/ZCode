package workbench

import (
	"testing"

	"zcode-native/internal/contracts"
)

func TestPromptLibrarySyncDialogs(t *testing.T) {
	api := promptFakeFixture()
	api.syncSupported = true
	api.status = promptSyncStatusFixture()
	api.uploadSecretFirst = true
	api.plan = contracts.ConfigSyncDownloadPlan{
		Status: contracts.ConfigSyncOutcomeOK, RemoteRevision: 7,
		RemoteUpdatedAt: "2026-12-11T00:00:00Z", GistIDShort: "abcd",
		GistURL: "https://gist.github.com/u/abcd",
		Entries: []contracts.ConfigSyncPlanEntry{{Name: "a.json", Kind: contracts.ConfigSyncPlanKindAdd}},
	}
	count := 3
	api.backups = contracts.ConfigSyncBackupList{
		BackupRoot: "/backups",
		Backups:    []contracts.ConfigSyncBackupInfo{{BackupDir: "/backups/b1", CreatedAt: 1700000000000, ItemCount: &count}},
	}
	c := newPromptUITest(t, api)
	defer c.close()
	waitWorkbenchCondition(t, c.tester, func() bool {
		return c.prompts.Snapshot().Loaded && c.prompts.Snapshot().Sync.Available
	})
	waitWorkbenchCondition(t, c.tester, func() bool {
		return c.tester.HasText("GitHub 同步") && c.tester.HasText("gist abcd")
	})

	// secret_warning：首次上传停止，取消不发第二次。
	if err := c.tester.Click("上传"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("检测到疑似密钥") })
	if !c.tester.HasText("prompt-library.json") || !c.tester.HasText("api-key") {
		t.Fatalf("secret 警告缺少文件名/规则名: %v", c.tester.Texts())
	}
	if err := c.tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return len(api.uploadCalls()) == 1 })
	c.tester.Frame()
	if len(api.uploadCalls()) != 1 {
		t.Fatal("取消确认后不得再次上传")
	}
	// 再次上传并确认：第二次请求携带 confirmSecretUpload。
	if err := c.tester.Click("上传"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("确认并上传") })
	if err := c.tester.Click("确认并上传"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		calls := api.uploadCalls()
		return len(calls) == 3 && calls[2]
	})
	// 等控制器结束上传后的状态刷新，避免用 busy 的控制器启动下一次同步。
	waitWorkbenchCondition(t, c.tester, func() bool {
		snapshot := c.prompts.Snapshot()
		return snapshot.Busy == "" && snapshot.Loading == false
	})

	// 下载 preview → merge。
	if err := c.tester.Click("下载预览"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("远端版本：7") })
	if err := c.tester.Click("合并下载"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		applied := api.appliedStrategies()
		return len(applied) == 1 && applied[0] == contracts.ConfigSyncStrategyMerge
	})

	// 还原只提交列表内的 backupDir。
	if err := c.tester.Click("还原备份"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("/backups/b1") })
	if err := c.tester.Click("选择备份 /backups/b1"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if err := c.tester.Click("确认还原"); err != nil {
		t.Fatal(err)
	}
	waitWorkbenchCondition(t, c.tester, func() bool {
		restored := api.restoredDirs()
		return len(restored) == 1 && restored[0] == "/backups/b1"
	})
}

func TestPromptLibrarySyncUnavailableAndLoginJump(t *testing.T) {
	api := promptFakeFixture()
	c := newPromptUITest(t, api)
	waitWorkbenchCondition(t, c.tester, func() bool {
		return c.prompts.Snapshot().Loaded && !c.prompts.Snapshot().Sync.Available
	})
	if c.tester.HasText("GitHub 同步") {
		t.Fatal("同步方法缺失时不应显示同步入口")
	}
	c.close()

	api = promptFakeFixture()
	api.syncSupported = true
	api.status = contracts.ConfigSyncStatus{Connected: false}
	c = newPromptUITest(t, api)
	defer c.close()
	waitWorkbenchCondition(t, c.tester, func() bool { return c.tester.HasText("前往同步配置") })
	if err := c.tester.Click("前往同步配置"); err != nil {
		t.Fatal(err)
	}
	c.tester.Frame()
	if got := c.view.state.settings.section; got != "modelSmartConfig" {
		t.Fatalf("未登录时应跳转同步配置，实际 %s", got)
	}
}
