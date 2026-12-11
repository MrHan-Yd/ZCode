package main

import (
	"log"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

// capabilityControllers 汇总 ND35/ND36 设置分区控制器及其视图注入值。
type capabilityControllers struct {
	skills    *app.SkillsSettingsController
	subagents *app.SubagentsSettingsController
	commands  *app.CommandsSettingsController
	mcp       *app.MCPSettingsController
	hooks     *app.HooksSettingsController

	viewSkills    *app.SkillsSettingsController
	viewSubagents *app.SubagentsSettingsController
	viewCommands  *app.CommandsSettingsController
	viewMCP       *app.MCPSettingsController
	viewHooks     *app.HooksSettingsController
}

// newCapabilityControllers 装配 ND35 capability 与 ND36 Hooks 设置控制器。
//
// 无 Host 时控制器仍构造以便统一 Close，但不注入视图：对应分区显示不可用。
func newCapabilityControllers(hostManager *app.HostManager, notify func(), mentions *app.MentionController) capabilityControllers {
	var skillsGateway ports.SkillsGateway
	var subagentsGateway ports.SubagentsGateway
	var commandsGateway ports.CommandsGateway
	var mcpGateway ports.MCPSettingsGateway
	var hooksGateway ports.HooksGateway
	if hostManager != nil {
		if client, err := transport.NewSkillsClientFrom(hostManager); err != nil {
			log.Printf("Skills 服务不可用（降级运行）: %v", err)
		} else {
			skillsGateway = client
		}
		if client, err := transport.NewSubagentsClientFrom(hostManager); err != nil {
			log.Printf("Subagents 服务不可用（降级运行）: %v", err)
		} else {
			subagentsGateway = client
		}
		if client, err := transport.NewCommandsSettingsClientFrom(hostManager); err != nil {
			log.Printf("Commands 服务不可用（降级运行）: %v", err)
		} else {
			commandsGateway = client
		}
		if client, err := transport.NewMCPSettingsClientFrom(hostManager); err != nil {
			log.Printf("MCP 服务不可用（降级运行）: %v", err)
		} else {
			mcpGateway = client
		}
		if client, err := transport.NewHooksClientFrom(hostManager); err != nil {
			log.Printf("Hooks 服务不可用（降级运行）: %v", err)
		} else {
			hooksGateway = client
		}
	}
	controllers := capabilityControllers{
		skills:    app.NewSkillsSettingsController(skillsGateway, notify),
		subagents: app.NewSubagentsSettingsController(subagentsGateway, notify),
		commands:  app.NewCommandsSettingsController(commandsGateway, notify),
		mcp:       app.NewMCPSettingsController(mcpGateway, notify),
		hooks:     app.NewHooksSettingsController(hooksGateway, notify),
	}
	hook := func(target contracts.CapabilityTarget) {
		// 技能/命令/子代理/MCP 变化会影响 $、/、@ 候选，让 ND13 目录重新发现。
		// Invalidate 接收 workspace key（identity 优先），不能用带 scope 前缀的 UI 身份。
		mentions.Invalidate(target.MentionKey())
	}
	controllers.skills.SetChangeHook(hook)
	controllers.subagents.SetChangeHook(hook)
	controllers.commands.SetChangeHook(hook)
	controllers.mcp.SetChangeHook(hook)
	if hostManager != nil {
		controllers.viewSkills = controllers.skills
		controllers.viewSubagents = controllers.subagents
		controllers.viewCommands = controllers.commands
		controllers.viewMCP = controllers.mcp
		controllers.viewHooks = controllers.hooks
	}
	return controllers
}
