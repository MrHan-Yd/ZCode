package app

// ---- 退出登录 ----

// SignOut 单飞退出登录；失败时保持 connected，不谎称已退出。
func (c *SyncConfigController) SignOut() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.github == nil || c.signOutInFlight {
		c.mu.Unlock()
		return false
	}
	c.signOutInFlight = true
	// 登出压过在途账号读取，避免迟到的 connected=true 覆盖退出结果。
	c.accountGeneration++
	c.signOutGeneration++
	generation := c.signOutGeneration
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		err := c.github.SignOut(c.ctx)
		c.finishSignOut(generation, err)
	}()
	return true
}

func (c *SyncConfigController) finishSignOut(generation uint64, err error) {
	c.mu.Lock()
	if c.closed || c.signOutGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.signOutInFlight = false
	github := &c.snapshot.Github
	if err != nil {
		// Host 可能仍持有凭据：保持 connected 与账号，只投影失败。
		github.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	// 登出成功后再递增账号代际，丢弃登出期间启动的账号读取。
	c.accountGeneration++
	github.Loaded = true
	github.Connected = false
	github.Account = nil
	github.Phase = githubAuthPhaseIdle
	github.Error = ""
	github.Authorizing = false
	c.authGeneration++
	c.stopAuthLoopLocked()
	c.deviceCode = ""
	c.clearAuthDeviceLocked()
	c.mu.Unlock()
	c.fireNotify()
}
