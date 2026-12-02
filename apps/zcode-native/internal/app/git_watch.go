package app

import (
	"context"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func (c *GitController) syncGitWatches(key string) {
	if c.watcher == nil {
		return
	}
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || !s.watchActive || !s.loaded {
		c.mu.Unlock()
		return
	}
	if !s.summary.Available() {
		// 仓库失效后不能继续监听旧路径；否则事件只会反复触发无效刷新。
		c.stopWatchesLocked(s)
		c.mu.Unlock()
		return
	}
	if !s.platformKnown && !s.platformLoading {
		s.platformLoading = true
		generation := s.generation
		c.mu.Unlock()
		go func() {
			platform := ""
			if provider, ok := c.source.(ports.GitWatchPlatform); ok {
				platform, _ = provider.GetGitHostPlatform(c.ctx)
			}
			c.mu.Lock()
			if c.closed || c.states[key] != s || s.generation != generation {
				c.mu.Unlock()
				return
			}
			s.hostPlatform, s.platformKnown, s.platformLoading = platform, true, false
			c.mu.Unlock()
			c.syncGitWatches(key)
		}()
		return
	}
	if !s.platformKnown {
		c.mu.Unlock()
		return
	}
	desired := map[string]contracts.GitWatchPath{}
	for _, path := range s.summary.AutoRefreshWatchPaths {
		desired[path.Path] = path
	}
	if s.hostPlatform == "win32" || s.hostPlatform == "darwin" {
		desired[s.target.WorkspacePath] = contracts.GitWatchPath{Path: s.target.WorkspacePath, Recursive: true}
	}
	for path, watch := range s.watches {
		if desiredPath, ok := desired[path]; !ok || desiredPath.Recursive != watch.path.Recursive {
			c.stopGitWatchLocked(watch)
			delete(s.watches, path)
		}
	}
	for path, desiredPath := range desired {
		if _, exists := s.watches[path]; exists {
			continue
		}
		ctx, cancel := context.WithCancel(c.ctx)
		watch := &gitWatch{path: desiredPath, cancel: cancel}
		s.watches[path] = watch
		go c.runGitWatch(ctx, key, s, watch, s.generation)
	}
	c.mu.Unlock()
}

func (c *GitController) runGitWatch(ctx context.Context, key string, s *gitState, watch *gitWatch, generation uint64) {
	// 监听建立/订阅失败或自然结束时移除登记，之后的刷新可重新注册，不留下幽灵 watcher。
	defer func() {
		c.mu.Lock()
		if c.states[key] == s && s.watches[watch.path.Path] == watch {
			delete(s.watches, watch.path.Path)
		}
		c.mu.Unlock()
	}()
	id, err := c.watcher.Watch(ctx, watch.path.Path, watch.path.Recursive)
	if err != nil {
		return
	}
	defer func() { _ = c.watcher.Unwatch(context.Background(), id) }()
	c.mu.Lock()
	valid := !c.closed && c.states[key] == s && s.generation == generation && s.watches[watch.path.Path] == watch
	if valid {
		watch.id = id
	}
	c.mu.Unlock()
	if !valid {
		return
	}
	stream, err := c.watcher.WatchEvents(ctx, id)
	if err != nil {
		return
	}
	defer func() { _ = stream.Close() }()
	var timer *time.Timer
	var tick <-chan time.Time
	var first time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-stream.Events():
			if !ok {
				return
			}
			now := time.Now()
			if first.IsZero() {
				first = now
			}
			delay := 350 * time.Millisecond
			if remaining := 2*time.Second - now.Sub(first); remaining < delay {
				delay = remaining
			}
			if delay < 0 {
				delay = 0
			}
			if timer == nil {
				timer = time.NewTimer(delay)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(delay)
			}
			tick = timer.C
		case <-tick:
			tick, first = nil, time.Time{}
			c.invalidateGit(key, s, generation)
		}
	}
}

func (c *GitController) invalidateGit(key string, expected *gitState, generation uint64) {
	c.mu.Lock()
	s := c.states[key]
	if s != expected || c.closed || s.generation != generation {
		c.mu.Unlock()
		return
	}
	if s.loading || s.busy != "" {
		s.refreshPending = true
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	c.Refresh(key)
}

func (c *GitController) stopGitWatchLocked(watch *gitWatch) {
	// watch 线程独占 unwatch，取消与建立返回竞争时也只释放一次。
	watch.cancel()
}

func (c *GitController) stopWatchesLocked(s *gitState) {
	for path, watch := range s.watches {
		c.stopGitWatchLocked(watch)
		delete(s.watches, path)
	}
}
