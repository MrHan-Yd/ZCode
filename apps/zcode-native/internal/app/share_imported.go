package app

import (
	"context"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// ImportedConversation 读取导入会话的只读 rows 副本；按 workspace + context 缓存，
// 同一 context 的并发读取只发一次请求。service 返回 null 时缓存为空结果，不回源重试。
func (c *ShareController) ImportedConversation(
	ctx context.Context,
	workspacePath string,
	contextID string,
) (*contracts.ImportedShareConversation, error) {
	if c == nil || c.gateway == nil {
		return nil, fmt.Errorf("分享服务未接线")
	}
	path := strings.TrimSpace(workspacePath)
	id := strings.TrimSpace(contextID)
	if path == "" || id == "" {
		return nil, fmt.Errorf("读取导入分享需要 workspacePath 与 contextId")
	}
	key := path + "\x00" + id
	c.mu.Lock()
	if conversation, ok := c.imported[key]; ok {
		c.mu.Unlock()
		return conversation, nil
	}
	if load := c.importedLoads[key]; load != nil {
		c.mu.Unlock()
		select {
		case <-load.done:
			return load.conv, load.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	load := &importedConversationLoad{done: make(chan struct{})}
	c.importedLoads[key] = load
	c.mu.Unlock()

	conversation, err := c.gateway.GetImportedConversation(ctx, path, id)
	c.mu.Lock()
	load.conv = conversation
	load.err = err
	if err == nil {
		c.imported[key] = conversation
	}
	delete(c.importedLoads, key)
	close(load.done)
	c.mu.Unlock()
	return conversation, err
}

// InvalidateImportedConversation 在导入被丢弃或替换后清除本地缓存。
func (c *ShareController) InvalidateImportedConversation(contextID string) {
	if c == nil {
		return
	}
	id := strings.TrimSpace(contextID)
	if id == "" {
		return
	}
	c.mu.Lock()
	for key := range c.imported {
		if strings.HasSuffix(key, "\x00"+id) {
			delete(c.imported, key)
		}
	}
	c.mu.Unlock()
}
