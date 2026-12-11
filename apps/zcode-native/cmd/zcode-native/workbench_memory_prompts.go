package main

import (
	"log"

	"zcode-native/internal/app"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

// memoryPromptControllers 汇总 ND37 记忆/提示词库控制器与 mention 目录接线。
type memoryPromptControllers struct {
	memory   *app.MemorySettingsController
	prompts  *app.PromptLibraryController
	mentions *app.MentionController

	// view* 是注入工作台的指针；无 Host 时为 nil，分区显示不可用而不是假空列表。
	viewMemory  *app.MemorySettingsController
	viewPrompts *app.PromptLibraryController
}

// newMemoryPromptControllers 装配 ND37 记忆、提示词库与 prompts 候选来源。
//
// Memory/prompt-library/onboarding-record 固定使用窗口 base Host；不携带 workspace
// 目标参数，也不因激活远端 workspace 改连远端 Host。无 Host 时控制器仍构造以便
// 统一 Close，但不注入视图。
func newMemoryPromptControllers(
	hostManager *app.HostManager,
	settings *app.SettingsController,
	source ports.WorkbenchSource,
	tasks *app.TaskListController,
	workspaces *app.WorkspaceController,
	notify func(),
) memoryPromptControllers {
	var memoryGateway ports.MemoryGateway
	var onboardingGateway ports.OnboardingRecordGateway
	var promptGateway ports.PromptLibraryGateway
	if hostManager == nil {
		log.Printf("未连接 Host：记忆与提示词库分区不可用")
	} else {
		if client, err := transport.NewMemoryClientFrom(hostManager); err != nil {
			log.Printf("记忆服务不可用（降级运行）: %v", err)
		} else {
			memoryGateway = client
		}
		if client, err := transport.NewOnboardingRecordClientFrom(hostManager); err != nil {
			log.Printf("onboarding 镜像不可用（降级运行）: %v", err)
		} else {
			onboardingGateway = client
		}
		if client, err := transport.NewPromptLibraryClientFrom(hostManager); err != nil {
			log.Printf("提示词库服务不可用（降级运行）: %v", err)
		} else {
			promptGateway = client
		}
	}

	memory := app.NewMemorySettingsController(memoryGateway, onboardingGateway, settings, notify)
	prompts := app.NewPromptLibraryController(promptGateway, notify)
	if settings != nil {
		// 列表排序来自客户端偏好；控制器 Snapshot 按同一模式排序。
		prompts.SetSortModeProvider(func() string {
			return settings.Snapshot().Preferences.PromptLibrarySortMode
		})
	}
	// 先构造 catalog，再创建 mention 控制器，最后把提示词源接上。
	catalog := app.NewWorkbenchMentionCatalog(tasks, workspaces, app.DefaultCommands())
	mentions := app.NewMentionController(source, catalog, notify)
	catalog.SetPromptLibrary(prompts)
	// 创建/编辑/删除/recordUsage 成功后让 prompts 候选按新顺序重新发现。
	prompts.SetChangeHook(func() { mentions.InvalidateAll() })

	controllers := memoryPromptControllers{
		memory:   memory,
		prompts:  prompts,
		mentions: mentions,
	}
	if hostManager != nil {
		controllers.viewMemory = memory
		controllers.viewPrompts = prompts
	}
	return controllers
}
