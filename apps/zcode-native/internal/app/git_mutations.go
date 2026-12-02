package app

import (
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

type gitOperationResult struct {
	message string
	branch  *contracts.GitBranchMutationResult
}

func (c *GitController) startGitOperation(key, operation string, prepare func(*gitState) error, action func(contracts.GitTarget) (gitOperationResult, error)) error {
	c.mu.Lock()
	s := c.states[key]
	if c.closed || s == nil || !s.loaded || !s.summary.Available() {
		c.mu.Unlock()
		return fmt.Errorf("Git 仓库不可用")
	}
	if s.busy != "" {
		c.mu.Unlock()
		return fmt.Errorf("Git 正在执行%s", s.busy)
	}
	if prepare != nil {
		if err := prepare(s); err != nil {
			c.mu.Unlock()
			return err
		}
	}
	s.busy, s.operationError, s.operationMessage = operation, "", ""
	s.refreshSerial++
	s.loading = false
	s.refreshPending = true
	s.diffs = map[string]*gitDiffState{}
	s.discard = nil
	target := s.target
	c.mu.Unlock()
	c.fireGitNotify()
	go func() {
		result, err := action(target)
		c.mu.Lock()
		if c.closed || c.states[key] != s || s.target != target {
			c.mu.Unlock()
			return
		}
		s.busy = ""
		if err != nil {
			s.operationError = err.Error()
		} else {
			s.operationMessage = result.message
		}
		if result.branch != nil {
			s.branchIssues = append([]contracts.GitBranchIssue(nil), result.branch.Issues...)
			if result.branch.OK {
				s.assistBranch = ""
				s.assistPaths = nil
			}
		}
		s.refreshPending = false
		c.mu.Unlock()
		c.Refresh(key)
		c.LoadBranches(key, true)
		c.fireGitNotify()
	}()
	return nil
}

func gitActionFile(s *gitState, source contracts.GitSourceID, path string) (contracts.GitFileChange, error) {
	if !source.Writable() {
		return contracts.GitFileChange{}, fmt.Errorf("当前 Git 数据源只读")
	}
	for _, file := range s.datasets[source].Changes {
		if contracts.NormalizePathKey(file.Path) == contracts.NormalizePathKey(path) {
			return file, nil
		}
	}
	return contracts.GitFileChange{}, fmt.Errorf("文件已不在当前 Git 数据源，请刷新")
}

func (c *GitController) Stage(key string, source contracts.GitSourceID, path string) error {
	return c.startGitOperation(key, "暂存", func(s *gitState) error {
		if source != contracts.GitSourceUnstaged {
			return fmt.Errorf("只有未暂存数据源可暂存")
		}
		_, err := gitActionFile(s, source, path)
		return err
	}, func(target contracts.GitTarget) (gitOperationResult, error) {
		return gitOperationResult{message: "已暂存"}, c.source.StagePaths(c.ctx, target, []string{path})
	})
}

func (c *GitController) Unstage(key string, source contracts.GitSourceID, path string) error {
	return c.startGitOperation(key, "取消暂存", func(s *gitState) error {
		if source != contracts.GitSourceStaged {
			return fmt.Errorf("只有已暂存数据源可取消暂存")
		}
		_, err := gitActionFile(s, source, path)
		return err
	}, func(target contracts.GitTarget) (gitOperationResult, error) {
		return gitOperationResult{message: "已取消暂存"}, c.source.UnstagePaths(c.ctx, target, []string{path})
	})
}

func (c *GitController) RequestDiscard(key string, source contracts.GitSourceID, path string) error {
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || s.busy != "" || !s.loaded || !s.summary.Available() {
		c.mu.Unlock()
		return fmt.Errorf("Git 暂不可丢弃")
	}
	file, err := gitActionFile(s, source, path)
	if err == nil && (source != contracts.GitSourceUnstaged || file.IsUntracked || file.Kind == "added") {
		err = fmt.Errorf("此文件不支持丢弃未暂存更改")
	}
	if err != nil {
		c.mu.Unlock()
		return err
	}
	s.discard = &GitDiscardIntent{Source: source, Path: file.Path, Revision: s.datasets[source].Revision, Generation: s.generation}
	c.mu.Unlock()
	c.fireGitNotify()
	return nil
}

func (c *GitController) CancelDiscard(key string) {
	c.mu.Lock()
	if s := c.states[key]; s != nil {
		s.discard = nil
	}
	c.mu.Unlock()
	c.fireGitNotify()
}

func (c *GitController) ConfirmDiscard(key string) error {
	var intent GitDiscardIntent
	return c.startGitOperation(key, "丢弃更改", func(s *gitState) error {
		if s.discard == nil {
			return fmt.Errorf("丢弃确认已取消或失效")
		}
		intent = *s.discard
		if intent.Generation != s.generation || intent.Revision != s.datasets[intent.Source].Revision || s.loading {
			s.discard = nil
			return fmt.Errorf("Git 更改已更新，请重新确认丢弃")
		}
		_, err := gitActionFile(s, intent.Source, intent.Path)
		return err
	}, func(target contracts.GitTarget) (gitOperationResult, error) {
		return gitOperationResult{message: "已丢弃文件的未暂存更改"}, c.source.DiscardPaths(c.ctx, target, []string{intent.Path}, false)
	})
}

func (c *GitController) SwitchBranch(key, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("分支名不能为空")
	}
	return c.startGitOperation(key, "切换分支", func(s *gitState) error { s.assistBranch = name; return nil }, func(target contracts.GitTarget) (gitOperationResult, error) {
		result, err := c.source.SwitchBranch(c.ctx, target, name)
		if err != nil {
			return gitOperationResult{}, err
		}
		message := "已切换到 " + name
		if !result.OK {
			message = "分支切换受阻"
		}
		return gitOperationResult{message: message, branch: &result}, nil
	})
}

func (c *GitController) CreateBranch(key, name, startPoint string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("分支名不能为空")
	}
	return c.startGitOperation(key, "创建分支", nil, func(target contracts.GitTarget) (gitOperationResult, error) {
		result, err := c.source.CreateBranchAndSwitch(c.ctx, target, name, startPoint)
		if err != nil {
			return gitOperationResult{}, err
		}
		message := "已创建并切换到 " + name
		if !result.OK {
			message = "创建分支受阻"
		}
		return gitOperationResult{message: message, branch: &result}, nil
	})
}

func (c *GitController) Push(key string) error {
	return c.startGitOperation(key, "推送", func(s *gitState) error {
		if !s.summary.CanPush() {
			return fmt.Errorf("当前分支不可推送")
		}
		return nil
	}, func(target contracts.GitTarget) (gitOperationResult, error) {
		result, err := c.source.Push(c.ctx, target)
		return gitOperationResult{message: "推送完成 " + contracts.GitString(result.RemoteName)}, err
	})
}

func (c *GitController) Pull(key string) error {
	return c.startGitOperation(key, "拉取", func(s *gitState) error {
		if !s.summary.CanPull() {
			return fmt.Errorf("当前分支没有可拉取的上游")
		}
		return nil
	}, func(target contracts.GitTarget) (gitOperationResult, error) {
		result, err := c.source.Pull(c.ctx, target)
		message := "已是最新"
		if result.Updated {
			message = "拉取完成"
		}
		return gitOperationResult{message: message}, err
	})
}
