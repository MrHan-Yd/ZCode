package app

import (
	"encoding/json"
	"fmt"

	"zcode-native/internal/contracts"
)

// Agent 页面动作的字段映射；ref/坐标 → 内容引擎 action。

func (c *BrowserController) browserAction(tabID string, command contracts.BrowserCommand) (json.RawMessage, error) {
	action := map[string]any{}
	switch command.Method {
	case "click":
		action["type"] = "click"
		if err := addClickTarget(command, action); err != nil {
			return nil, err
		}
		if button, _ := command.OptionalString("button"); button != "" {
			action["button"] = button
		}
		if double, err := command.Bool("doubleClick", false); err != nil {
			return nil, err
		} else if double {
			action["doubleClick"] = true
		}
	case "fill":
		action["type"] = "fill"
		if err := addRef(command, action, true); err != nil {
			return nil, err
		}
		value, err := command.OptionalString("value")
		if err != nil {
			return nil, err
		}
		action["value"] = value
	case "type":
		action["type"] = "type"
		if command.Has("ref") {
			if err := addRef(command, action, false); err != nil {
				return nil, err
			}
		}
		text, err := command.OptionalString("text")
		if err != nil {
			return nil, err
		}
		action["text"] = text
	case "press":
		action["type"] = "press"
		key, err := command.String("key")
		if err != nil {
			return nil, err
		}
		action["key"] = key
		if command.Has("ref") {
			if err := addRef(command, action, false); err != nil {
				return nil, err
			}
		}
	case "cuaKeypress":
		action["type"] = "keypresses"
		keys, err := command.Strings("keys")
		if err != nil {
			return nil, err
		}
		action["keys"] = keys
	case "scroll":
		action["type"] = "scroll"
		if command.Has("ref") {
			if err := addRef(command, action, false); err != nil {
				return nil, err
			}
		} else {
			if err := addPoint(command, action, "x", "y"); err != nil {
				return nil, err
			}
		}
		action["deltaY"] = 600
	case "cuaScroll":
		action["type"] = "scroll"
		if err := addPoint(command, action, "x", "y"); err != nil {
			return nil, err
		}
		scrollX, err := command.Number("scrollX")
		if err != nil {
			return nil, err
		}
		scrollY, err := command.Number("scrollY")
		if err != nil {
			return nil, err
		}
		action["deltaX"], action["deltaY"] = scrollX, scrollY
	case "domCuaScroll":
		action["type"] = "scroll"
		if command.Has("nodeId") {
			nodeID, _ := command.OptionalString("nodeId")
			action["ref"] = nodeID
		} else {
			c.mu.Lock()
			if tab := c.tabs[tabID]; tab != nil {
				action["x"] = tab.shell.Viewport.Width / 2
				action["y"] = tab.shell.Viewport.Height / 2
			}
			c.mu.Unlock()
		}
		scrollX, err := command.Number("scrollX")
		if err != nil {
			return nil, err
		}
		scrollY, err := command.Number("scrollY")
		if err != nil {
			return nil, err
		}
		action["deltaX"], action["deltaY"] = scrollX, scrollY
	case "hover":
		action["type"] = "hover"
		if err := addClickTarget(command, action); err != nil {
			return nil, err
		}
	case "select":
		action["type"] = "select"
		if err := addRef(command, action, true); err != nil {
			return nil, err
		}
		values, err := command.Strings("values")
		if err != nil {
			return nil, err
		}
		action["values"] = values
	case "check":
		action["type"] = "check"
		if err := addRef(command, action, true); err != nil {
			return nil, err
		}
		checked, err := command.Bool("checked", true)
		if err != nil {
			return nil, err
		}
		action["checked"] = checked
	case "drag":
		action["type"] = "drag"
		if command.Has("fromRef") {
			ref, _ := command.OptionalString("fromRef")
			action["fromRef"] = ref
		} else if command.Has("from") {
			action["from"] = command.Raw("from")
		} else {
			return nil, fmt.Errorf("drag 缺少起点")
		}
		if command.Has("toRef") {
			ref, _ := command.OptionalString("toRef")
			action["toRef"] = ref
		} else if command.Has("to") {
			action["to"] = command.Raw("to")
		} else {
			return nil, fmt.Errorf("drag 缺少终点")
		}
	case "cuaDrag":
		action["type"] = "pointerPath"
		action["path"] = command.Raw("path")
	default:
		return nil, fmt.Errorf("不支持的动作 %s", command.Method)
	}
	if command.Has("modifiers") {
		mods, err := command.OptionalStrings("modifiers")
		if err != nil {
			return nil, err
		}
		action["modifiers"] = mods
	}
	return json.Marshal(action)
}

func addRef(command contracts.BrowserCommand, action map[string]any, required bool) error {
	ref, err := command.OptionalString("ref")
	if err != nil {
		return err
	}
	if ref == "" {
		if required {
			return fmt.Errorf("%s 缺少 ref", command.Method)
		}
		return nil
	}
	action["ref"] = ref
	return nil
}

func addPoint(command contracts.BrowserCommand, action map[string]any, xName, yName string) error {
	x, err := command.Number(xName)
	if err != nil {
		return err
	}
	y, err := command.Number(yName)
	if err != nil {
		return err
	}
	action[xName], action[yName] = x, y
	return nil
}

func addClickTarget(command contracts.BrowserCommand, action map[string]any) error {
	if command.Has("ref") {
		return addRef(command, action, false)
	}
	if command.Has("x") || command.Has("y") {
		return addPoint(command, action, "x", "y")
	}
	return fmt.Errorf("%s 需要 ref 或坐标", command.Method)
}
