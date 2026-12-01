package app

import "zcode-native/internal/contracts"

// 本文件负责 Command Center 搜索历史的加载、写入与串行化。
// 历史存储失败不阻塞搜索；写入按 serial + 单写者避免旧快照覆盖新历史。

// EnsureHistory 按当前 workspace 加载一次历史；并发调用只触发一次。
func (c *CommandCenterController) EnsureHistory() {
	if c == nil {
		return
	}
	key := c.workspaceKey()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if c.historyLoaded && c.historyKey == key {
		c.mu.Unlock()
		return
	}
	if c.historyLoading && c.historyKey == key {
		c.mu.Unlock()
		return
	}
	if c.store == nil {
		c.historyLoaded = true
		c.historyKey = key
		c.mu.Unlock()
		return
	}
	c.historyLoading = true
	c.historyKey = key
	loadSerial := c.historySerial
	c.mu.Unlock()

	go func() {
		entries, err := c.store.Load(key)
		c.mu.Lock()
		applied := !c.closed && c.historyKey == key
		if applied {
			c.historyLoading = false
			if err == nil {
				c.historyLoaded = true
				if c.historySerial == loadSerial {
					c.history = contracts.NormalizeSearchHistory(entries)
				} else {
					// 加载期间已有新搜索：保留新条目，把磁盘条目追加在后。
					merged := append([]contracts.SearchHistoryEntry(nil), c.history...)
					for index := len(entries) - 1; index >= 0; index-- {
						merged = contracts.PushSearchHistory(merged, entries[index])
					}
					c.history = merged
				}
			}
		}
		c.mu.Unlock()
		if applied && c.notify != nil {
			c.notify()
		}
	}()
}

// RememberSearch 记录一次搜索；裸前缀与空查询忽略。
func (c *CommandCenterController) RememberSearch(rawQuery string) {
	if c == nil {
		return
	}
	resolved := contracts.ResolveQueryScope(rawQuery)
	if resolved.Query == "" {
		return
	}
	scope := contracts.ActiveSearchScope(c.Scope(), resolved)
	entry := contracts.SearchHistoryEntry{Query: resolved.Query, Scope: scope, UpdatedAt: c.now()}

	c.mu.Lock()
	c.history = contracts.PushSearchHistory(c.history, entry)
	c.historySerial++
	serial := c.historySerial
	c.historyKey = c.workspaceKeyLocked()
	key := c.historyKey
	c.mu.Unlock()

	if c.notify != nil {
		c.notify()
	}
	c.persistHistory(key, serial)
}

// ClearHistory 清空当前 workspace 的历史并写盘。
func (c *CommandCenterController) ClearHistory() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.history = nil
	c.historySerial++
	serial := c.historySerial
	c.historyKey = c.workspaceKeyLocked()
	key := c.historyKey
	c.mu.Unlock()

	if c.notify != nil {
		c.notify()
	}
	c.persistHistory(key, serial)
}

func (c *CommandCenterController) persistHistory(key string, serial uint64) {
	if c.store == nil {
		return
	}
	go func() {
		c.historyWriteMu.Lock()
		defer c.historyWriteMu.Unlock()

		c.mu.Lock()
		if c.closed || c.historySerial != serial || c.historyKey != key {
			c.mu.Unlock()
			return
		}
		entries := append([]contracts.SearchHistoryEntry(nil), c.history...)
		c.mu.Unlock()
		_ = c.store.Save(key, entries)
	}()
}

func (c *CommandCenterController) workspaceKey() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.workspaceKeyLocked()
}

func (c *CommandCenterController) workspaceKeyLocked() string {
	if c.workspaces != nil {
		if scope, ok := c.workspaces.ActiveScope(); ok {
			if key := scope.Key(); key != "" {
				return key
			}
		}
	}
	return "default"
}
