package app

import (
	"fmt"

	"zcode-native/internal/contracts"
)

func (c *GitController) Refresh(key string) bool {
	return c.refreshGit(key, nil)
}

func (c *GitController) refreshGit(key string, done func(contracts.GitRefreshResult, error)) bool {
	if c == nil || c.source == nil {
		return false
	}
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	if s.busy != "" {
		s.refreshPending = true
		c.mu.Unlock()
		if done != nil {
			done(contracts.GitRefreshResult{}, fmt.Errorf("Git 写操作期间不能重建提交预览"))
		}
		return true
	}
	s.refreshSerial++
	serial, generation, target := s.refreshSerial, s.generation, s.target
	s.loading = true
	s.error = ""
	c.mu.Unlock()
	c.fireGitNotify()
	go func() {
		result, err := c.source.Refresh(c.ctx, target)
		if err == nil {
			err = result.Validate()
		}
		c.mu.Lock()
		if c.closed || c.states[key] != s || s.generation != generation || s.refreshSerial != serial {
			c.mu.Unlock()
			if done != nil {
				done(contracts.GitRefreshResult{}, fmt.Errorf("Git 查询已被新刷新或工作区换代取代"))
			}
			return
		}
		s.loading = false
		if err != nil {
			s.error = err.Error()
		} else {
			s.loaded = true
			s.summary, s.identity = result.Summary, result.Identity
			s.revision++
			s.datasets[contracts.GitSourceUnstaged] = contracts.GitDataset{Source: contracts.GitSourceUnstaged, Revision: s.revision, Changes: result.UnstagedChanges}
			s.datasets[contracts.GitSourceStaged] = contracts.GitDataset{Source: contracts.GitSourceStaged, Revision: s.revision, Changes: result.StagedChanges}
			var branch []contracts.GitFileChange
			if result.BranchComparison != nil {
				branch = result.BranchComparison.Changes
			}
			s.datasets[contracts.GitSourceBranch] = contracts.GitDataset{Source: contracts.GitSourceBranch, Revision: s.revision, Changes: branch}
			s.datasets[contracts.GitSourceLastTurn] = contracts.GitDataset{Source: contracts.GitSourceLastTurn, Revision: s.revision}
			s.diffs = map[string]*gitDiffState{}
		}
		pending := s.refreshPending
		s.refreshPending = false
		c.mu.Unlock()
		c.syncGitWatches(key)
		c.fireGitNotify()
		if done != nil {
			done(result, err)
		}
		if pending {
			c.Refresh(key)
		}
	}()
	return true
}

func (c *GitController) RequestDiff(key string, source contracts.GitSourceID, path string) bool {
	if !source.Valid() {
		return false
	}
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || !gitDatasetHasPath(s, source, path) {
		c.mu.Unlock()
		return false
	}
	dataset := s.datasets[source]
	cacheKey := gitDiffKey(source, path)
	if cached := s.diffs[cacheKey]; cached != nil && cached.view.Revision == dataset.Revision {
		c.mu.Unlock()
		return true
	}
	state := &gitDiffState{view: GitDiffView{Loading: true, Revision: dataset.Revision}, serial: 1}
	s.diffs[cacheKey] = state
	target, generation := s.target, s.generation
	c.mu.Unlock()
	c.fireGitNotify()
	go func() {
		result, err := c.source.GetDiff(c.ctx, target, source, path)
		if err == nil {
			err = result.Validate()
		}
		c.mu.Lock()
		if c.closed || c.states[key] != s || s.generation != generation || s.datasets[source].Revision != dataset.Revision || s.diffs[cacheKey] != state {
			c.mu.Unlock()
			return
		}
		state.view.Loading = false
		if err != nil {
			state.view.Error = err.Error()
		} else {
			state.view.Result = result
		}
		c.mu.Unlock()
		c.fireGitNotify()
	}()
	return true
}

func (c *GitController) Diff(key string, source contracts.GitSourceID, path string) GitDiffView {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.states[key]; s != nil {
		if diff := s.diffs[gitDiffKey(source, path)]; diff != nil {
			return diff.view
		}
	}
	return GitDiffView{}
}

func (c *GitController) RetryDiff(key string, source contracts.GitSourceID, path string) bool {
	c.mu.Lock()
	if s := c.states[key]; s != nil {
		delete(s.diffs, gitDiffKey(source, path))
	}
	c.mu.Unlock()
	return c.RequestDiff(key, source, path)
}

func gitDiffKey(source contracts.GitSourceID, path string) string {
	return string(source) + "\x00" + contracts.NormalizePathKey(path)
}
func gitDatasetHasPath(s *gitState, source contracts.GitSourceID, path string) bool {
	for _, file := range s.datasets[source].Changes {
		if contracts.NormalizePathKey(file.Path) == contracts.NormalizePathKey(path) {
			return true
		}
	}
	return false
}

func (c *GitController) LoadBranches(key string, force bool) bool {
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || (s.branchesLoading && !force) || (!force && s.branches.HeadRefType != "") {
		c.mu.Unlock()
		return false
	}
	s.branchSerial++
	serial, generation, target := s.branchSerial, s.generation, s.target
	s.branchesLoading, s.branchError = true, ""
	c.mu.Unlock()
	c.fireGitNotify()
	go func() {
		result, err := c.source.GetLocalBranches(c.ctx, target)
		c.mu.Lock()
		if c.closed || c.states[key] != s || s.generation != generation || s.branchSerial != serial {
			c.mu.Unlock()
			return
		}
		s.branchesLoading = false
		if err != nil {
			s.branchError = err.Error()
		} else {
			s.branches = result
		}
		c.mu.Unlock()
		c.fireGitNotify()
	}()
	return true
}

func (c *GitController) QueryGraph(key string, filters contracts.GitGraphFilters) bool {
	if err := filters.Validate(); err != nil {
		c.mu.Lock()
		if s := c.states[key]; s != nil {
			s.graphSerial++
			s.graph.Loading = false
			s.graph.Error = err.Error()
		}
		c.mu.Unlock()
		c.fireGitNotify()
		return false
	}
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	s.graphSerial++
	s.graph = GitGraphView{Filters: filters, Loading: true, Options: s.graph.Options}
	s.graphCursor = ""
	serial, generation, target := s.graphSerial, s.generation, s.target
	c.mu.Unlock()
	c.fireGitNotify()
	c.loadGraphPage(key, s, target, generation, serial, contracts.GitGraphQuery{MaxCount: 50, Filters: filters}, false)
	return true
}

func (c *GitController) MoreGraph(key string) bool {
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed || s.graph.Loading || !s.graph.HasMore {
		c.mu.Unlock()
		return false
	}
	s.graph.Loading = true
	query := contracts.GitGraphQuery{MaxCount: 50, Filters: s.graph.Filters, Cursor: s.graphCursor, Skip: len(s.graph.Commits)}
	serial, generation, target := s.graphSerial, s.generation, s.target
	c.mu.Unlock()
	c.fireGitNotify()
	c.loadGraphPage(key, s, target, generation, serial, query, true)
	return true
}

func (c *GitController) loadGraphPage(key string, s *gitState, target contracts.GitTarget, generation, serial uint64, query contracts.GitGraphQuery, appendPage bool) {
	go func() {
		result, err := c.source.GetCommitGraph(c.ctx, target, query)
		var options contracts.GitGraphFilterOptions
		if !appendPage && err == nil {
			options, _ = c.source.GetCommitGraphFilterOptions(c.ctx, target)
		}
		c.mu.Lock()
		if c.closed || c.states[key] != s || s.generation != generation || s.graphSerial != serial {
			c.mu.Unlock()
			return
		}
		s.graph.Loading = false
		if err != nil {
			s.graph.Error = err.Error()
		} else {
			if !appendPage {
				s.graph.Commits = nil
				s.graph.Options = options
			}
			seen := map[string]bool{}
			for _, commit := range s.graph.Commits {
				seen[commit.Hash] = true
			}
			for _, commit := range result.Commits {
				if !seen[commit.Hash] {
					s.graph.Commits = append(s.graph.Commits, commit)
					seen[commit.Hash] = true
				}
			}
			s.graph.HasMore, s.graphCursor = result.HasMore, result.Cursor
			s.graph.Error = ""
		}
		c.mu.Unlock()
		c.fireGitNotify()
	}()
}

func (c *GitController) SelectCommit(key, hash string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.states[key]; s != nil {
		for _, commit := range s.graph.Commits {
			if commit.Hash == hash {
				s.graph.SelectedHash = hash
				return nil
			}
		}
	}
	return fmt.Errorf("提交已不在当前图谱查询中")
}
