package app

import (
	"runtime"
	"sync"

	"zcode-native/internal/contracts"
)

// ShortcutController 是生效快捷键表的唯一所有者。
//
// 默认表来自 contracts.ShortcutCommands；设置页（ND31）通过 SetOverrides 写入
// 用户覆盖。视图只在按键时读取，不缓存第二份绑定表。
type ShortcutController struct {
	mu        sync.RWMutex
	apple     bool
	overrides map[string][]string
	bindings  contracts.EffectiveShortcutBindings
}

// NewShortcutController 构造默认表；当前平台决定主修饰键归一。
func NewShortcutController(overrides map[string][]string) *ShortcutController {
	return newShortcutController(overrides, runtime.GOOS == "darwin")
}

// NewShortcutControllerForPlatform 供测试固定平台语义。
func NewShortcutControllerForPlatform(overrides map[string][]string, apple bool) *ShortcutController {
	return newShortcutController(overrides, apple)
}

func newShortcutController(overrides map[string][]string, apple bool) *ShortcutController {
	controller := &ShortcutController{apple: apple}
	controller.overrides = cloneShortcutOverrides(overrides)
	controller.bindings = contracts.ResolveEffectiveShortcutBindings(controller.overrides)
	return controller
}

func cloneShortcutOverrides(overrides map[string][]string) map[string][]string {
	if len(overrides) == 0 {
		return nil
	}
	cloned := make(map[string][]string, len(overrides))
	for id, bindings := range overrides {
		cloned[id] = append([]string(nil), bindings...)
	}
	return cloned
}

// Apple 报告是否按 macOS 语义归一主修饰键。
func (c *ShortcutController) Apple() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.apple
}

// Bindings 返回当前生效表的副本。
func (c *ShortcutController) Bindings() contracts.EffectiveShortcutBindings {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneShortcutBindings(c.bindings)
}

// BindingsFor 返回单条命令的生效绑定副本。
func (c *ShortcutController) BindingsFor(id contracts.ShortcutCommandID) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]string(nil), c.bindings[id]...)
}

// SetOverrides 整组替换用户覆盖并重算生效表。
func (c *ShortcutController) SetOverrides(overrides map[string][]string) {
	cloned := cloneShortcutOverrides(overrides)
	bindings := contracts.ResolveEffectiveShortcutBindings(cloned)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.overrides = cloned
	c.bindings = bindings
}

// ComposerAction 解析 composer 键位动作；换行优先，未命中返回 false。
func (c *ShortcutController) ComposerAction(event contracts.ShortcutEvent) (contracts.ComposerAction, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return contracts.ResolveComposerKeyAction(event, c.bindings, c.apple)
}

// BareEnterFallsThrough 报告裸 Enter 是否按生效表回落为换行。
func (c *ShortcutController) BareEnterFallsThrough() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return contracts.BareEnterFallsThroughToNewline(c.bindings)
}

func cloneShortcutBindings(bindings contracts.EffectiveShortcutBindings) contracts.EffectiveShortcutBindings {
	cloned := make(contracts.EffectiveShortcutBindings, len(bindings))
	for id, list := range bindings {
		cloned[id] = append([]string(nil), list...)
	}
	return cloned
}
