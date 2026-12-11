package app

import "zcode-native/internal/contracts"

// Create 新增用户/工作区 Hook。
func (c *HooksSettingsController) Create(config contracts.HookConfig) {
	if c == nil {
		return
	}
	c.mu.Lock()
	target := c.snapshot.Target
	c.mu.Unlock()
	if config.StorageLevel == "project" && target.WorkspacePath == "" {
		c.setOperationError("工作区级 Hook 需要打开工作区。")
		return
	}
	c.runMutation("hook:create", func(target contracts.CapabilityTarget, hooks []contracts.HookView) ([]contracts.HookView, error) {
		hook, err := contracts.NewHookFromConfig(config, target.WorkspacePath, "hook-"+NewRequestID())
		if err != nil {
			return nil, err
		}
		return append(hooks, hook), nil
	})
}

// Update 修改可编辑 Hook；Host 来源/gate/trust 字段保持不变。
func (c *HooksSettingsController) Update(id string, config contracts.HookConfig) {
	if c == nil {
		return
	}
	if _, ok := c.mutationTarget(id); !ok {
		return
	}
	c.runMutation("hook:update:"+id, func(_ contracts.CapabilityTarget, hooks []contracts.HookView) ([]contracts.HookView, error) {
		for index := range hooks {
			if hooks[index].ID != id {
				continue
			}
			next, err := hooks[index].WithConfig(config)
			if err != nil {
				return nil, err
			}
			hooks[index] = next
			return hooks, nil
		}
		return nil, capabilityUnavailableError("Hooks")
	})
}

// Delete 删除可编辑 Hook；legacy 与插件条目由 Host 拒绝或被过滤。
func (c *HooksSettingsController) Delete(id string) {
	if c == nil {
		return
	}
	if _, ok := c.mutationTarget(id); !ok {
		return
	}
	c.runMutation("hook:delete:"+id, func(_ contracts.CapabilityTarget, hooks []contracts.HookView) ([]contracts.HookView, error) {
		filtered := hooks[:0]
		for _, hook := range hooks {
			if hook.ID != id {
				filtered = append(filtered, hook)
			}
		}
		return filtered, nil
	})
}

// SetEnabled 启停可编辑 Hook；未完成 workspace 信任时拒绝启用。
func (c *HooksSettingsController) SetEnabled(id string, enabled bool) {
	if c == nil {
		return
	}
	hook, ok := c.mutationTarget(id)
	if !ok {
		return
	}
	if enabled && hook.RequiresTrust() {
		c.setOperationError("该 Hook 需要先完成 workspace 信任。")
		return
	}
	c.runMutation("hook:toggle:"+id, func(_ contracts.CapabilityTarget, hooks []contracts.HookView) ([]contracts.HookView, error) {
		for index := range hooks {
			if hooks[index].ID == id {
				hooks[index].Enabled = enabled
			}
		}
		return hooks, nil
	})
}

// Trust 请求 workspace 单项授权；只有 accepted=true 才重新读取列表。
func (c *HooksSettingsController) Trust(id string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Busy != "" {
		c.mu.Unlock()
		return
	}
	if c.gateway == nil {
		c.mu.Unlock()
		c.setOperationError(capabilityUnavailableError("Hooks").Error())
		return
	}
	var hook *contracts.HookView
	for index := range c.snapshot.Hooks {
		if c.snapshot.Hooks[index].ID == id {
			hook = &c.snapshot.Hooks[index]
			break
		}
	}
	if hook == nil || hook.WorkspaceHook == nil {
		c.mu.Unlock()
		c.setOperationError("该 Hook 没有可授权的 workspace 声明。")
		return
	}
	target := c.snapshot.Target
	if hook.WorkspaceHook.WorkspaceIdentity != target.MentionKey() {
		c.mu.Unlock()
		c.setOperationError("Hook 声明与当前 workspace 不一致，请刷新后重试。")
		return
	}
	request := contracts.HooksTrustRequest{
		BundleDigest:          hook.WorkspaceHook.BundleDigest,
		HookDeclarationDigest: hook.WorkspaceHook.HookDeclarationDigest,
	}
	if err := request.Validate(); err != nil {
		c.mu.Unlock()
		c.setOperationError(err.Error())
		return
	}
	c.snapshot.Busy = "hook:trust:" + id
	c.snapshot.TrustingID = id
	c.snapshot.TrustError = ""
	c.snapshot.OperationError = ""
	c.snapshot.Notice = ""
	// 写操作开始即换代：在途读取的迟到结果不得覆盖写入所依据的列表。
	c.generation++
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		result, err := c.gateway.GrantTrust(c.ctx, target, request)
		c.finishWrite(err == nil && result.Accepted)
		if err != nil {
			c.setOperationError(capabilityErrorText(err))
			return
		}
		if !result.Accepted {
			c.setTrustError(contracts.HookTrustReasonText(result.ReasonCode))
			return
		}
		c.mu.Lock()
		c.snapshot.TrustingID = ""
		c.snapshot.Notice = "已授权该 workspace Hook。"
		c.mu.Unlock()
		if c.targetCurrent(target) {
			c.startLoad(target)
		}
	}()
}

func (c *HooksSettingsController) mutationTarget(id string) (contracts.HookView, bool) {
	c.mu.Lock()
	message := "找不到要修改的 Hook。"
	var found *contracts.HookView
	for index := range c.snapshot.Hooks {
		if c.snapshot.Hooks[index].ID != id {
			continue
		}
		hook := c.snapshot.Hooks[index]
		if !hook.IsEditable() {
			message = "该 Hook 只读，不能修改；工作区上游声明请修改源文件。"
			break
		}
		found = &hook
		message = ""
		break
	}
	c.mu.Unlock()
	if found == nil {
		c.setOperationError(message)
		return contracts.HookView{}, false
	}
	return *found, true
}

func (c *HooksSettingsController) runMutation(busy string, update func(contracts.CapabilityTarget, []contracts.HookView) ([]contracts.HookView, error)) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Busy != "" {
		c.mu.Unlock()
		return
	}
	if c.gateway == nil {
		c.mu.Unlock()
		c.setOperationError(capabilityUnavailableError("Hooks").Error())
		return
	}
	target := c.snapshot.Target
	base := contracts.CloneHooks(c.snapshot.Hooks)
	c.snapshot.Busy = busy
	c.snapshot.OperationError = ""
	c.snapshot.TrustError = ""
	c.snapshot.Notice = ""
	// 写操作开始即换代：在途读取的迟到结果不得覆盖写入所依据的列表。
	c.generation++
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		updated, err := update(target, base)
		if err == nil {
			err = c.gateway.Save(c.ctx, target, updated)
		}
		c.finishWrite(err == nil)
		if err != nil {
			c.setOperationError(capabilityErrorText(err))
			return
		}
		if c.targetCurrent(target) {
			c.startLoad(target)
		}
	}()
}

func (c *HooksSettingsController) targetCurrent(target contracts.CapabilityTarget) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed && c.snapshot.Target.Key() == target.Key()
}

func (c *HooksSettingsController) finishWrite(success bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshot.Busy = ""
	c.snapshot.TrustingID = ""
	if c.closed {
		return
	}
	if success {
		c.snapshot.Notice = "已保存。"
	}
}

func (c *HooksSettingsController) setTrustError(message string) {
	c.mu.Lock()
	c.snapshot.TrustError = message
	c.snapshot.Busy = ""
	c.snapshot.TrustingID = ""
	c.snapshot.Notice = ""
	c.mu.Unlock()
	c.fire()
}

func (c *HooksSettingsController) setOperationError(message string) {
	c.mu.Lock()
	c.snapshot.OperationError = message
	c.snapshot.Busy = ""
	c.snapshot.TrustingID = ""
	c.snapshot.Notice = ""
	c.mu.Unlock()
	c.fire()
}

func (c *HooksSettingsController) setError(message string) {
	c.mu.Lock()
	c.snapshot.Error = message
	c.snapshot.Loading = false
	c.mu.Unlock()
	c.fire()
}
