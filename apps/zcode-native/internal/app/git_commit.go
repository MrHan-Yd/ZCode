package app

import (
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

func (c *GitController) OpenCommit(key string, sessionPaths []string, selection *contracts.DraftModelSelection, conversation *contracts.GitConversationContext) bool {
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || s.busy != "" {
		c.mu.Unlock()
		return false
	}
	s.commitSerial++
	s.generationSerial++
	serial, generation := s.commitSerial, s.generation
	s.commit.Loading, s.commit.Generating, s.commit.Error = true, false, ""
	s.commit.BranchAssist = false
	s.commit.Files, s.commit.Excluded = nil, map[string]bool{}
	s.sessionPaths = append([]string(nil), sessionPaths...)
	s.conversation = conversation
	s.commit.Selection = cloneGitSelection(selection)
	c.mu.Unlock()
	c.fireGitNotify()
	c.refreshGit(key, func(result contracts.GitRefreshResult, err error) {
		catalog, catalogErr := c.source.GetModelCatalog(c.ctx)
		c.mu.Lock()
		if c.closed || c.states[key] != s || s.generation != generation || s.commitSerial != serial {
			c.mu.Unlock()
			return
		}
		s.commit.Loading = false
		if err != nil {
			// 刷新失败不能保留旧清单继续提交，否则可能提交已变化的路径。
			s.commit.Files, s.commit.Excluded = nil, map[string]bool{}
			s.commit.Error = err.Error()
		} else {
			s.commit.Files = contracts.BuildGitCommitFiles(result.StagedChanges, result.UnstagedChanges, s.sessionPaths, result.Summary)
			s.commit.Catalog = catalog
			if catalogErr != nil {
				s.commit.Error = catalogErr.Error()
			}
			if catalog.ConfiguredSelection != nil {
				s.commit.Selection = cloneGitSelection(catalog.ConfiguredSelection)
			} else if s.commit.Selection == nil {
				s.commit.Selection = cloneGitSelection(catalog.PreferredSelection)
			}
			c.invalidateGitMessageLocked(s)
		}
		c.mu.Unlock()
		c.fireGitNotify()
	})
	return true
}

func cloneGitSelection(selection *contracts.DraftModelSelection) *contracts.DraftModelSelection {
	if selection == nil {
		return nil
	}
	copy := *selection
	return &copy
}

func (c *GitController) SetCommitMessage(key, message string) {
	c.mu.Lock()
	if s := c.states[key]; s != nil && !c.closed {
		if s.commit.Message != message {
			s.commit.Message = message
			s.commit.MessageRevision++
			s.generatedKey = ""
			s.commit.GeneratedBy = ""
		}
	}
	c.mu.Unlock()
}

func (c *GitController) SetCommitExcluded(key, path string, excluded bool) error {
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || s.busy != "" {
		c.mu.Unlock()
		return fmt.Errorf("提交清单暂不可编辑")
	}
	pathKey := contracts.NormalizePathKey(path)
	found := false
	for _, file := range s.commit.Files {
		if contracts.NormalizePathKey(file.Path) == pathKey {
			found = true
			break
		}
	}
	if !found {
		c.mu.Unlock()
		return fmt.Errorf("路径不在本次提交清单")
	}
	if excluded {
		s.commit.Excluded[pathKey] = true
	} else {
		delete(s.commit.Excluded, pathKey)
	}
	s.generationSerial++
	s.commit.Generating = false
	c.invalidateGitMessageLocked(s)
	c.mu.Unlock()
	c.fireGitNotify()
	return nil
}

func (c *GitController) SelectAllCommitFiles(key string, selected bool) {
	c.mu.Lock()
	if s := c.states[key]; s != nil && !c.closed && s.busy == "" {
		s.commit.Excluded = map[string]bool{}
		if !selected {
			for _, file := range s.commit.Files {
				s.commit.Excluded[contracts.NormalizePathKey(file.Path)] = true
			}
		}
		s.generationSerial++
		s.commit.Generating = false
		c.invalidateGitMessageLocked(s)
	}
	c.mu.Unlock()
	c.fireGitNotify()
}

func (c *GitController) invalidateGitMessageLocked(s *gitState) {
	mode := contracts.ResolveGitCommitMode(s.commit.Files, s.commit.Excluded)
	if s.generatedKey != "" && s.generatedKey != contracts.GitSelectionKey(mode.Paths) {
		s.commit.Message = ""
		s.commit.MessageRevision++
		s.generatedKey, s.commit.GeneratedBy = "", ""
	}
}

func (c *GitController) SetCommitSelection(key string, selection *contracts.DraftModelSelection) error {
	if selection != nil {
		if err := selection.Validate(); err != nil {
			return err
		}
	}
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || s.busy != "" {
		c.mu.Unlock()
		return fmt.Errorf("Git 模型暂不可修改")
	}
	s.commit.Selection = cloneGitSelection(selection)
	s.generationSerial++
	s.commit.Generating = false
	c.mu.Unlock()
	c.fireGitNotify()
	return nil
}

func (c *GitController) GenerateCommitMessage(key string) error {
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || s.commit.Loading || s.commit.Generating || s.busy != "" {
		c.mu.Unlock()
		return fmt.Errorf("Git 提交信息暂不可生成")
	}
	mode := contracts.ResolveGitCommitMode(s.commit.Files, s.commit.Excluded)
	if len(mode.Paths) == 0 {
		c.mu.Unlock()
		return fmt.Errorf("请先选择要提交的文件")
	}
	request := contracts.GitGenerateRequest{Locale: "zh-CN", IncludeUnstaged: true, CurrentSessionFilePaths: append([]string(nil), s.sessionPaths...), StagedPaths: append([]string(nil), mode.StagedPaths...), Selection: cloneGitSelection(s.commit.Selection), ConversationContext: s.conversation}
	for path := range s.commit.Excluded {
		request.ExcludePaths = append(request.ExcludePaths, path)
	}
	s.generationSerial++
	serial, generation, messageRevision := s.generationSerial, s.generation, s.commit.MessageRevision
	selectionKey, target := contracts.GitSelectionKey(mode.Paths), s.target
	s.commit.Generating, s.commit.Error = true, ""
	c.mu.Unlock()
	c.fireGitNotify()
	go func() {
		result, err := c.source.GenerateCommitMessage(c.ctx, target, request)
		c.mu.Lock()
		if c.closed || c.states[key] != s || s.generation != generation || s.generationSerial != serial {
			c.mu.Unlock()
			return
		}
		s.commit.Generating = false
		mode := contracts.ResolveGitCommitMode(s.commit.Files, s.commit.Excluded)
		if s.commit.MessageRevision != messageRevision || contracts.GitSelectionKey(mode.Paths) != selectionKey {
			c.mu.Unlock()
			c.fireGitNotify()
			return
		}
		if err != nil {
			s.commit.Error = err.Error()
		} else {
			s.commit.Message = result.Message
			s.commit.MessageRevision++
			s.generatedKey = selectionKey
			s.commit.GeneratedBy = result.ProviderID + "/" + result.Model
		}
		c.mu.Unlock()
		c.fireGitNotify()
	}()
	return nil
}

func (c *GitController) CancelGenerate(key string) {
	c.mu.Lock()
	if s := c.states[key]; s != nil {
		s.generationSerial++
		s.commit.Generating = false
	}
	c.mu.Unlock()
	c.fireGitNotify()
}

func (c *GitController) CloseCommit(key string) {
	c.mu.Lock()
	if s := c.states[key]; s != nil {
		s.commitSerial++
		s.generationSerial++
		s.commit.Loading = false
		s.commit.Generating = false
	}
	c.mu.Unlock()
}

func (c *GitController) SubmitCommit(key string, push bool) error {
	var mode contracts.GitCommitMode
	var message string
	var assistBranch string
	var assistPaths []string
	return c.startGitOperation(key, "提交", func(s *gitState) error {
		if s.commit.Loading || s.commit.Generating {
			return fmt.Errorf("提交预览尚未完成")
		}
		mode = contracts.ResolveGitCommitMode(s.commit.Files, s.commit.Excluded)
		if len(mode.Paths) == 0 {
			return fmt.Errorf("请先选择要提交的文件")
		}
		if s.commit.BranchAssist {
			assistBranch = s.assistBranch
			assistPaths = append([]string(nil), s.assistPaths...)
		}
		message = strings.TrimSpace(s.commit.Message)
		if message == "" {
			if assistBranch == "" {
				return fmt.Errorf("请填写或生成提交信息")
			}
			// 分支受阻辅助沿用原版默认说明，避免为了切换分支再触发一次模型生成。
			message = "chore: checkpoint before switching to " + assistBranch
		}
		return nil
	}, func(target contracts.GitTarget) (gitOperationResult, error) {
		pathsToStage := mode.WorktreePaths
		if assistBranch != "" {
			pathsToStage = assistPaths
		}
		if len(pathsToStage) > 0 {
			if err := c.source.StagePaths(c.ctx, target, pathsToStage); err != nil {
				return gitOperationResult{}, err
			}
		}
		request := contracts.GitCommitRequest{Message: message, Paths: mode.Paths, StagedOnly: mode.StagedOnly}
		if assistBranch != "" {
			request.Paths = nil
			request.StagedOnly = false
		}
		result, err := c.source.Commit(c.ctx, target, request)
		if err != nil {
			return gitOperationResult{}, err
		}
		if assistBranch != "" {
			branch, switchErr := c.source.SwitchBranch(c.ctx, target, assistBranch)
			if switchErr != nil {
				return gitOperationResult{branch: &branch}, switchErr
			}
			if !branch.OK {
				// 已提交并不代表切换成功；保留弹层和结构化问题，不能显示成功关闭。
				return gitOperationResult{message: "已提交，但分支切换仍受阻", branch: &branch},
					fmt.Errorf("已提交，但分支切换仍受阻")
			}
			return gitOperationResult{message: "已提交并切换到 " + assistBranch, branch: &branch}, nil
		}
		if push {
			if _, err := c.source.Push(c.ctx, target); err != nil {
				return gitOperationResult{message: "已提交 " + result.CommitHash}, fmt.Errorf("提交成功，但推送失败: %w", err)
			}
		}
		c.mu.Lock()
		if s := c.states[key]; s != nil && s.target == target {
			s.commit.Message = ""
			s.commit.MessageRevision++
			s.generatedKey = ""
		}
		c.mu.Unlock()
		return gitOperationResult{message: "已提交 " + result.CommitHash}, nil
	})
}

func (c *GitController) OpenBranchAssist(key string) bool {
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || s.assistBranch == "" || s.busy != "" {
		c.mu.Unlock()
		return false
	}
	blocked := false
	for _, issue := range s.branchIssues {
		if issue.Code == "tracked-changes-would-be-overwritten" || issue.Code == "untracked-changes-would-be-overwritten" {
			blocked = true
		}
	}
	if !blocked {
		c.mu.Unlock()
		return false
	}
	s.commit.Files = contracts.BuildGitCommitFiles(s.datasets[contracts.GitSourceStaged].Changes, s.datasets[contracts.GitSourceUnstaged].Changes, nil, s.summary)
	// 原版辅助会额外暂存结构化问题列出的仓库相对路径，避免子目录工作区仍被阻塞。
	seen := map[string]bool{}
	s.assistPaths = nil
	for _, file := range s.commit.Files {
		if !seen[file.Path] {
			seen[file.Path] = true
			s.assistPaths = append(s.assistPaths, file.Path)
		}
	}
	for _, issue := range s.branchIssues {
		for _, path := range issue.Paths {
			path = strings.TrimSpace(path)
			if path != "" && !seen[path] {
				seen[path] = true
				s.assistPaths = append(s.assistPaths, path)
			}
		}
	}
	s.commit.BranchAssist = true
	s.commit.Excluded = map[string]bool{}
	s.commit.Loading = false
	s.sessionPaths = nil
	c.mu.Unlock()
	c.fireGitNotify()
	return true
}
