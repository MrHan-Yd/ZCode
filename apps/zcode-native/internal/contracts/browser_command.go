package contracts

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Agent browser-use 命令的本地信封：method + 原始字段。
// 页面动作的载荷仍以 JSON 交给内容引擎；Go 只解释路由、ownership 与结果外壳需要的字段。

// BrowserCommand 是一条已验证方法名的命令。
type BrowserCommand struct {
	Method string
	Fields map[string]json.RawMessage
}

var browserCommandMethods = map[string]struct{}{
	"navigate": {}, "back": {}, "forward": {}, "reload": {}, "getState": {},
	"snapshot": {}, "screenshot": {}, "elementInfo": {}, "evaluate": {}, "waitFor": {},
	"getDialog": {}, "handleDialog": {}, "capabilities": {},
	"click": {}, "fill": {}, "type": {}, "press": {}, "cuaKeypress": {},
	"scroll": {}, "cuaScroll": {}, "domCuaScroll": {}, "hover": {}, "select": {}, "check": {},
	"drag": {}, "cuaDrag": {},
	"playwright": {}, "playwrightWaitForTimeout": {},
	"browserVisibilityGet": {}, "browserVisibilitySet": {},
	"browserViewportSet": {}, "browserViewportReset": {},
	"recordingStart": {}, "recordingStatus": {}, "recordingCancel": {},
	"activateTab": {}, "newTab": {}, "listUserTabs": {}, "claimTab": {},
	"finalizeTabs": {}, "markDeliverable": {}, "markHandoff": {}, "nameSession": {},
	"finalize": {}, "turnEnded": {}, "closeSession": {}, "cancelRequest": {}, "close": {}, "list": {},
}

// browserCommandsNeedingTab 是需要解析目标标签的页面命令。
var browserCommandsNeedingTab = map[string]struct{}{
	"navigate": {}, "back": {}, "forward": {}, "reload": {}, "getState": {},
	"snapshot": {}, "screenshot": {}, "elementInfo": {}, "evaluate": {}, "waitFor": {},
	"getDialog": {}, "handleDialog": {},
	"click": {}, "fill": {}, "type": {}, "press": {}, "cuaKeypress": {},
	"scroll": {}, "cuaScroll": {}, "domCuaScroll": {}, "hover": {}, "select": {}, "check": {},
	"drag": {}, "cuaDrag": {}, "playwright": {}, "playwrightWaitForTimeout": {},
}

// DecodeBrowserCommand 校验方法名并保留字段；空对象与 null 都按无效处理。
func DecodeBrowserCommand(raw json.RawMessage) (BrowserCommand, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return BrowserCommand{}, fmt.Errorf("浏览器命令为空")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return BrowserCommand{}, fmt.Errorf("浏览器命令不是对象")
	}
	var method string
	if value, ok := fields["method"]; !ok || json.Unmarshal(value, &method) != nil || strings.TrimSpace(method) == "" {
		return BrowserCommand{}, fmt.Errorf("浏览器命令缺少 method")
	}
	if _, ok := browserCommandMethods[method]; !ok {
		return BrowserCommand{}, fmt.Errorf("未知浏览器命令 %q", method)
	}
	return BrowserCommand{Method: method, Fields: fields}, nil
}

// NeedsTab 判断命令是否必须解析目标标签。
func (c BrowserCommand) NeedsTab() bool {
	_, ok := browserCommandsNeedingTab[c.Method]
	return ok
}

// TabID 返回命令里显式指定的 tabId。
func (c BrowserCommand) TabID() string {
	value, _ := c.OptionalString("tabId")
	return value
}

// Has 判断字段存在且不是 null。
func (c BrowserCommand) Has(name string) bool {
	raw, ok := c.Fields[name]
	return ok && len(raw) > 0 && string(raw) != "null"
}

// Raw 返回字段原始 JSON。
func (c BrowserCommand) Raw(name string) json.RawMessage {
	if !c.Has(name) {
		return nil
	}
	return c.Fields[name]
}

// OptionalString 读取可选字符串字段。
func (c BrowserCommand) OptionalString(name string) (string, error) {
	raw := c.Raw(name)
	if raw == nil {
		return "", nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("浏览器命令字段 %s 不是字符串", name)
	}
	return value, nil
}

// String 读取必填字符串字段。
func (c BrowserCommand) String(name string) (string, error) {
	value, err := c.OptionalString(name)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("浏览器命令缺少 %s", name)
	}
	return value, nil
}

// Number 读取有限数字字段。
func (c BrowserCommand) Number(name string) (float64, error) {
	raw := c.Raw(name)
	if raw == nil {
		return 0, fmt.Errorf("浏览器命令缺少 %s", name)
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, fmt.Errorf("浏览器命令字段 %s 不是数字", name)
	}
	return value, nil
}

// OptionalNumber 读取可选数字字段。
func (c BrowserCommand) OptionalNumber(name string, fallback float64) (float64, error) {
	if !c.Has(name) {
		return fallback, nil
	}
	return c.Number(name)
}

// Int 读取整数字段。
func (c BrowserCommand) Int(name string, fallback int) (int, error) {
	raw := c.Raw(name)
	if raw == nil {
		return fallback, nil
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, fmt.Errorf("浏览器命令字段 %s 不是数字", name)
	}
	if value != float64(int(value)) {
		return 0, fmt.Errorf("浏览器命令字段 %s 不是整数", name)
	}
	return int(value), nil
}

// Bool 读取布尔字段。
func (c BrowserCommand) Bool(name string, fallback bool) (bool, error) {
	raw := c.Raw(name)
	if raw == nil {
		return fallback, nil
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, fmt.Errorf("浏览器命令字段 %s 不是布尔值", name)
	}
	return value, nil
}

// Strings 读取字符串数组字段。
func (c BrowserCommand) Strings(name string) ([]string, error) {
	raw := c.Raw(name)
	if raw == nil {
		return nil, fmt.Errorf("浏览器命令缺少 %s", name)
	}
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("浏览器命令字段 %s 不是字符串数组", name)
	}
	if len(values) > 64 {
		return nil, fmt.Errorf("浏览器命令字段 %s 超过上限", name)
	}
	return values, nil
}

// OptionalStrings 读取可选字符串数组字段；缺省返回 nil。
func (c BrowserCommand) OptionalStrings(name string) ([]string, error) {
	if !c.Has(name) {
		return nil, nil
	}
	return c.Strings(name)
}

// FormatIndex 用于把数字稳定地写入错误信息；避免业务代码手写 %v。
func FormatIndex(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
