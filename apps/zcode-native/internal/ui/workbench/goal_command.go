package workbench

import "strings"

// ND20 /goal 解析：只接受整条文本，命中 goal/target 才消费。
// 当前不支持的 pause/clear/show 与空目标在本地提示，不发送命令。

type goalCommandKind int

const (
	goalCommandNone goalCommandKind = iota
	goalCommandSend
	goalCommandResume
	goalCommandEmpty
	goalCommandUnsupported
)

type goalCommand struct {
	Kind        goalCommandKind
	Objective   string
	DisplayText string
	Action      string
}

func parseGoalCommand(text string) goalCommand {
	displayText := strings.TrimSpace(text)
	if !strings.HasPrefix(displayText, "/") {
		return goalCommand{}
	}
	rest := strings.TrimPrefix(displayText, "/")
	name := rest
	args := ""
	if index := strings.IndexAny(rest, " \t\r\n"); index >= 0 {
		name = strings.TrimSpace(rest[:index])
		args = strings.TrimSpace(rest[index:])
	}
	name = strings.ToLower(name)
	if name != "goal" && name != "target" {
		return goalCommand{}
	}
	if args == "" {
		return goalCommand{Kind: goalCommandEmpty, DisplayText: displayText}
	}
	action := strings.ToLower(strings.Fields(args)[0])
	switch action {
	case "resume":
		return goalCommand{Kind: goalCommandResume, DisplayText: displayText, Action: action}
	case "pause", "clear", "show":
		return goalCommand{Kind: goalCommandUnsupported, DisplayText: displayText, Action: action}
	}
	objective := args
	if action == "replace" {
		objective = strings.TrimSpace(args[len("replace"):])
	}
	if objective == "" {
		return goalCommand{Kind: goalCommandEmpty, DisplayText: displayText}
	}
	return goalCommand{Kind: goalCommandSend, Objective: objective, DisplayText: displayText}
}
