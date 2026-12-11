package app

import (
	"context"
	"strings"
	"time"

	"zcode-native/internal/contracts"
)

// ---- 账号态 ----

// RefreshAccount 显式重新读取账号态；与 EnsureLoaded 共用账号代际。
func (c *SyncConfigController) RefreshAccount() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.github == nil {
		c.mu.Unlock()
		return false
	}
	c.accountGeneration++
	generation := c.accountGeneration
	c.snapshot.Github.Loading = true
	c.snapshot.Github.Error = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		c.loadAccount(generation)
	}()
	return true
}

func (c *SyncConfigController) loadAccount(generation uint64) {
	state, err := c.github.GetAccount(c.ctx)
	c.finishAccountLoad(generation, state, err)
}

func (c *SyncConfigController) finishAccountLoad(generation uint64, state contracts.GithubAuthAccountState, err error) {
	c.mu.Lock()
	if c.closed || c.accountGeneration != generation {
		c.mu.Unlock()
		return
	}
	c.snapshot.Github.Loading = false
	if err != nil {
		// RPC 异常只记录 accountError，不把已连接改成未登录，也不混进授权状态机。
		c.snapshot.Github.Error = trimErrorText(err)
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	c.snapshot.Github.Loaded = true
	c.snapshot.Github.Error = ""
	c.applyAccountStateLocked(state)
	c.mu.Unlock()
	c.fireNotify()
}

// applyAccountStateLocked 只投影 Host 的账号事实；connected 不代表 token 在线有效。
func (c *SyncConfigController) applyAccountStateLocked(state contracts.GithubAuthAccountState) {
	github := &c.snapshot.Github
	github.Connected = state.Connected
	if state.Connected && state.Login != nil && strings.TrimSpace(*state.Login) != "" {
		github.Account = &contracts.GithubAuthAccount{
			Login:     *state.Login,
			Name:      cloneStringPtr(state.Name),
			AvatarURL: cloneStringPtr(state.AvatarURL),
		}
	} else {
		github.Account = nil
	}
	// 授权循环进行中时，账号读取不能改写 authorizing，否则轮询结果会被误丢弃。
	if github.Authorizing {
		return
	}
	switch {
	case state.Connected:
		github.Phase = githubAuthPhaseConnected
	case state.Reason == contracts.GithubAuthReasonReauthRequired:
		github.Phase = githubAuthPhaseReauthRequired
	default:
		github.Phase = githubAuthPhaseIdle
	}
}

// ---- 设备码授权 ----

// BeginDeviceAuth 发起设备码授权。
//
// 单飞：authorizing 或 begin 在途时直接拒绝，避免重复点击触发第二个 begin/poll 循环。
func (c *SyncConfigController) BeginDeviceAuth() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	if c.closed || c.github == nil || c.snapshot.Github.Authorizing || c.beginInFlight {
		c.mu.Unlock()
		return false
	}
	c.beginInFlight = true
	c.authGeneration++
	generation := c.authGeneration
	// 清理上一轮残留（理论上 authorizing=false 时没有活动循环）。
	if c.authCancel != nil {
		c.authCancel()
		c.authCancel = nil
	}
	c.deviceCode = ""
	github := &c.snapshot.Github
	github.Authorizing = false
	github.Error = ""
	c.clearAuthDeviceLocked()
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		result, err := c.github.BeginDeviceAuth(c.ctx)
		c.finishBeginDeviceAuth(generation, result, err)
	}()
	return true
}

func (c *SyncConfigController) finishBeginDeviceAuth(generation uint64, result contracts.GithubAuthBeginResult, err error) {
	c.mu.Lock()
	if c.closed || c.authGeneration != generation {
		if !c.closed {
			c.beginInFlight = false
		}
		c.mu.Unlock()
		return
	}
	c.beginInFlight = false
	github := &c.snapshot.Github
	if err != nil {
		// 网络/超时异常：进入 error，允许用户重新发起。
		github.Authorizing = false
		github.Phase = githubAuthPhaseError
		github.Error = trimErrorText(err)
		c.clearAuthDeviceLocked()
		c.mu.Unlock()
		c.fireNotify()
		return
	}
	switch result.Status {
	case contracts.GithubAuthBeginStatusOK:
		c.deviceCode = result.DeviceCode
		github.UserCode = result.UserCode
		github.VerificationURI = result.VerificationURI
		github.Interval = result.Interval
		github.ExpiresAt = result.ExpiresAt
		github.Authorizing = true
		github.Phase = githubAuthPhaseAuthorizing
		github.Error = ""
		loopCtx, cancel := context.WithCancel(c.ctx)
		c.authCancel = cancel
		c.workers.Add(1)
		c.mu.Unlock()
		c.fireNotify()
		go c.runDeviceAuthLoop(loopCtx, generation)
		return
	case contracts.GithubAuthBeginStatusNotConfigured:
		github.Authorizing = false
		github.Phase = githubAuthPhaseNotConfigured
		github.Error = ""
	case contracts.GithubAuthBeginStatusDeviceFlowDisabled:
		github.Authorizing = false
		github.Phase = githubAuthPhaseDeviceFlowDisabled
		github.Error = ""
	case contracts.GithubAuthBeginStatusError:
		github.Authorizing = false
		github.Phase = githubAuthPhaseError
		github.Error = beginResultMessage(result)
	default:
		github.Authorizing = false
		github.Phase = githubAuthPhaseError
		github.Error = "GitHub 授权状态无效"
	}
	c.clearAuthDeviceLocked()
	c.mu.Unlock()
	c.fireNotify()
}

func beginResultMessage(result contracts.GithubAuthBeginResult) string {
	if result.Message == nil {
		return ""
	}
	return strings.TrimSpace(*result.Message)
}

// runDeviceAuthLoop 是唯一的设备码轮询循环：串行等待 → 单次 poll → 按结果结束或继续。
func (c *SyncConfigController) runDeviceAuthLoop(ctx context.Context, generation uint64) {
	defer c.workers.Done()
	for {
		c.mu.Lock()
		if c.closed || c.authGeneration != generation || !c.snapshot.Github.Authorizing {
			c.mu.Unlock()
			return
		}
		deviceCode := c.deviceCode
		interval := c.snapshot.Github.Interval
		expiresAt := c.snapshot.Github.ExpiresAt
		if deviceCode == "" {
			c.stopAuthLoopLocked()
			c.mu.Unlock()
			return
		}
		if expiresAt > 0 && c.now().UnixMilli() >= expiresAt {
			// 本地时间只用于止停；Host 的 expired 结果仍优先。
			c.finishAuthFailureLocked(githubAuthPhaseExpired, "")
			c.stopAuthLoopLocked()
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		c.mu.Unlock()
		if interval <= 0 {
			interval = defaultGithubAuthIntervalSeconds
		}
		if !c.sleep(ctx, time.Duration(interval)*time.Second) {
			return
		}
		c.mu.Lock()
		if c.closed || c.authGeneration != generation || !c.snapshot.Github.Authorizing || c.deviceCode != deviceCode {
			c.mu.Unlock()
			return
		}
		if expiresAt > 0 && c.now().UnixMilli() >= expiresAt {
			c.finishAuthFailureLocked(githubAuthPhaseExpired, "")
			c.stopAuthLoopLocked()
			c.mu.Unlock()
			c.fireNotify()
			return
		}
		c.mu.Unlock()
		// 严格一次一个在途 RPC；不使用额外 goroutine 叠加轮询。
		result, err := c.github.PollDeviceAuth(ctx, deviceCode, interval)
		if !c.applyDeviceAuthPoll(generation, deviceCode, result, err) {
			return
		}
	}
}

// applyDeviceAuthPoll 应用一次轮询结果；返回 false 表示循环结束。
func (c *SyncConfigController) applyDeviceAuthPoll(generation uint64, deviceCode string, result contracts.GithubAuthPollResult, err error) bool {
	c.mu.Lock()
	if c.closed || c.authGeneration != generation || !c.snapshot.Github.Authorizing || c.deviceCode != deviceCode {
		c.mu.Unlock()
		return false
	}
	github := &c.snapshot.Github
	if err != nil {
		c.finishAuthFailureLocked(githubAuthPhaseError, trimErrorText(err))
		c.stopAuthLoopLocked()
		c.mu.Unlock()
		c.fireNotify()
		return false
	}
	switch result.Status {
	case contracts.GithubAuthPollStatusPending:
		// pending 只更新 interval，不新增状态，也不重复发 begin。
		if result.Interval > 0 {
			github.Interval = result.Interval
		}
		c.mu.Unlock()
		c.fireNotify()
		return true
	case contracts.GithubAuthPollStatusSuccess:
		github.Connected = true
		github.Authorizing = false
		github.Phase = githubAuthPhaseConnected
		github.Error = ""
		github.Account = cloneGithubAuthAccount(result.Account)
		c.deviceCode = ""
		c.clearAuthDeviceLocked()
		c.stopAuthLoopLocked()
		c.mu.Unlock()
		c.fireNotify()
		return false
	case contracts.GithubAuthPollStatusDenied:
		c.finishAuthFailureLocked(githubAuthPhaseDenied, "")
		c.stopAuthLoopLocked()
		c.mu.Unlock()
		c.fireNotify()
		return false
	case contracts.GithubAuthPollStatusExpired:
		c.finishAuthFailureLocked(githubAuthPhaseExpired, "")
		c.stopAuthLoopLocked()
		c.mu.Unlock()
		c.fireNotify()
		return false
	case contracts.GithubAuthPollStatusDeviceFlowDisabled:
		c.finishAuthFailureLocked(githubAuthPhaseDeviceFlowDisabled, "")
		c.stopAuthLoopLocked()
		c.mu.Unlock()
		c.fireNotify()
		return false
	case contracts.GithubAuthPollStatusError:
		message := ""
		if result.Message != nil {
			message = strings.TrimSpace(*result.Message)
		}
		c.finishAuthFailureLocked(githubAuthPhaseError, message)
		c.stopAuthLoopLocked()
		c.mu.Unlock()
		c.fireNotify()
		return false
	default:
		c.finishAuthFailureLocked(githubAuthPhaseError, "GitHub 轮询状态无效")
		c.stopAuthLoopLocked()
		c.mu.Unlock()
		c.fireNotify()
		return false
	}
}

// finishAuthFailureLocked 结束授权并清理设备码展示；调用方持锁。
func (c *SyncConfigController) finishAuthFailureLocked(phase, message string) {
	github := &c.snapshot.Github
	github.Authorizing = false
	github.Phase = phase
	github.Error = message
	c.deviceCode = ""
	c.clearAuthDeviceLocked()
}

func (c *SyncConfigController) clearAuthDeviceLocked() {
	github := &c.snapshot.Github
	github.UserCode = ""
	github.VerificationURI = ""
	github.Interval = 0
	github.ExpiresAt = 0
}

func (c *SyncConfigController) stopAuthLoopLocked() {
	if c.authCancel != nil {
		c.authCancel()
		c.authCancel = nil
	}
}

// CancelAuthorization 只停止本地等待并丢弃设备码；不调用 Host 撤销、不发额外 RPC。
func (c *SyncConfigController) CancelAuthorization() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	// 递增代际同时使在途 begin 与轮询回包失效。
	c.authGeneration++
	c.beginInFlight = false
	c.stopAuthLoopLocked()
	c.deviceCode = ""
	github := &c.snapshot.Github
	github.Authorizing = false
	github.Error = ""
	c.clearAuthDeviceLocked()
	if github.Connected {
		github.Phase = githubAuthPhaseConnected
	} else {
		github.Phase = githubAuthPhaseIdle
	}
	c.mu.Unlock()
	c.fireNotify()
}
