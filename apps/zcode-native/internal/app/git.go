package app

import (
	"context"
	"sync"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

// GitController 拥有查询投影与未提交意图；磁盘、索引和网络操作始终归 Node Git 服务。
type GitController struct {
	source  ports.GitService
	watcher ports.FileTreeWatcher
	notify  func()
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	states  map[string]*gitState
	closed  bool
}

type GitView struct {
	Target                           contracts.GitTarget
	Loaded, Loading                  bool
	Error                            string
	Summary                          contracts.GitRepositorySummary
	Identity                         *contracts.GitIdentity
	Source                           contracts.GitSourceID
	Datasets                         map[contracts.GitSourceID]contracts.GitDataset
	Busy                             string
	OperationError, OperationMessage string
	Discard                          *GitDiscardIntent
	Branches                         contracts.GitLocalBranchList
	BranchesLoading                  bool
	BranchError                      string
	BranchIssues                     []contracts.GitBranchIssue
	Graph                            GitGraphView
	Commit                           GitCommitView
}

type GitDiffView struct {
	Loading  bool
	Error    string
	Revision uint64
	Result   contracts.GitDiffResult
}

type GitDiscardIntent struct {
	Source     contracts.GitSourceID
	Path       string
	Revision   uint64
	Generation uint64
}

type GitGraphView struct {
	Filters          contracts.GitGraphFilters
	Commits          []contracts.GitGraphCommit
	Options          contracts.GitGraphFilterOptions
	Loading, HasMore bool
	Error            string
	SelectedHash     string
}

type GitCommitView struct {
	Loading, Generating bool
	Files               []contracts.GitCommitFile
	Excluded            map[string]bool
	Message             string
	MessageRevision     uint64
	Selection           *contracts.DraftModelSelection
	Catalog             contracts.GitModelCatalog
	GeneratedBy, Error  string
	BranchAssist        bool
}

type gitDiffState struct {
	view   GitDiffView
	serial uint64
}
type gitWatch struct {
	path   contracts.GitWatchPath
	id     string
	cancel context.CancelFunc
}
type gitState struct {
	target                                 contracts.GitTarget
	generation, refreshSerial, revision    uint64
	loaded, loading, refreshPending        bool
	error                                  string
	summary                                contracts.GitRepositorySummary
	identity                               *contracts.GitIdentity
	source                                 contracts.GitSourceID
	datasets                               map[contracts.GitSourceID]contracts.GitDataset
	diffs                                  map[string]*gitDiffState
	busy, operationError, operationMessage string
	discard                                *GitDiscardIntent
	branches                               contracts.GitLocalBranchList
	branchesLoading                        bool
	branchError                            string
	branchIssues                           []contracts.GitBranchIssue
	branchSerial                           uint64
	graph                                  GitGraphView
	graphSerial                            uint64
	graphCursor                            string
	commit                                 GitCommitView
	commitSerial, generationSerial         uint64
	generatedKey                           string
	sessionPaths                           []string
	conversation                           *contracts.GitConversationContext
	assistBranch                           string
	assistPaths                            []string
	watchActive                            bool
	hostPlatform                           string
	platformKnown, platformLoading         bool
	watches                                map[string]*gitWatch
}

func NewGitController(source ports.GitService, watcher ports.FileTreeWatcher, notify func()) *GitController {
	ctx, cancel := context.WithCancel(context.Background())
	return &GitController{source: source, watcher: watcher, notify: notify, ctx: ctx, cancel: cancel, states: map[string]*gitState{}}
}

func (c *GitController) Open(target contracts.GitTarget) bool {
	if c == nil || c.source == nil || target.Validate() != nil || target.RemoteSessionID != "" {
		return false
	}
	key := target.Key()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	s := c.states[key]
	if s == nil {
		s = newGitState(target)
		c.states[key] = s
	} else if s.target != target {
		if s.busy != "" {
			c.mu.Unlock()
			return false
		}
		c.stopWatchesLocked(s)
		s = newGitState(target)
		c.states[key] = s
	}
	s.watchActive = true
	need := !s.loaded && !s.loading && s.error == ""
	c.mu.Unlock()
	if need {
		c.Refresh(key)
	} else {
		c.syncGitWatches(key)
	}
	return true
}

func newGitState(target contracts.GitTarget) *gitState {
	return &gitState{target: target, generation: 1, source: contracts.GitSourceUnstaged, datasets: map[contracts.GitSourceID]contracts.GitDataset{}, diffs: map[string]*gitDiffState{}, watches: map[string]*gitWatch{}, commit: GitCommitView{Excluded: map[string]bool{}}}
}

func (c *GitController) View(key string) GitView {
	if c == nil {
		return GitView{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.states[key]
	if s == nil {
		return GitView{}
	}
	view := GitView{Target: s.target, Loaded: s.loaded, Loading: s.loading, Error: s.error, Summary: s.summary, Identity: s.identity, Source: s.source, Busy: s.busy, OperationError: s.operationError, OperationMessage: s.operationMessage, Branches: s.branches, BranchesLoading: s.branchesLoading, BranchError: s.branchError, BranchIssues: append([]contracts.GitBranchIssue(nil), s.branchIssues...), Graph: s.graph, Commit: s.commit, Datasets: map[contracts.GitSourceID]contracts.GitDataset{}}
	for source, dataset := range s.datasets {
		dataset.Changes = append([]contracts.GitFileChange(nil), dataset.Changes...)
		view.Datasets[source] = dataset
	}
	if s.discard != nil {
		copy := *s.discard
		view.Discard = &copy
	}
	view.Summary.AutoRefreshWatchPaths = append([]contracts.GitWatchPath(nil), s.summary.AutoRefreshWatchPaths...)
	view.Branches.Branches = append([]contracts.GitLocalBranch(nil), s.branches.Branches...)
	view.Graph.Commits = append([]contracts.GitGraphCommit(nil), s.graph.Commits...)
	view.Graph.Options.Branches = append([]contracts.GitGraphFilterBranch(nil), s.graph.Options.Branches...)
	view.Graph.Options.Authors = append([]contracts.GitGraphAuthor(nil), s.graph.Options.Authors...)
	view.Commit.Files = append([]contracts.GitCommitFile(nil), s.commit.Files...)
	view.Commit.Excluded = map[string]bool{}
	for path, excluded := range s.commit.Excluded {
		view.Commit.Excluded[path] = excluded
	}
	return view
}

func (c *GitController) SetSource(key string, source contracts.GitSourceID) bool {
	if !source.Valid() {
		return false
	}
	c.mu.Lock()
	s := c.states[key]
	if s == nil || c.closed {
		c.mu.Unlock()
		return false
	}
	s.source = source
	c.mu.Unlock()
	c.fireGitNotify()
	return true
}

func (c *GitController) FileChangesSnapshot(scope contracts.WorkspaceScope) contracts.GitFileChangesSnapshot {
	if !c.Open(contracts.GitTargetFromScope(scope)) {
		return contracts.GitFileChangesSnapshot{}
	}
	view := c.View(scope.Key())
	result := contracts.GitFileChangesSnapshot{Available: view.Loaded && view.Summary.Available(), Loading: view.Loading || view.Busy != "", Error: view.Error}
	byPath := map[string]contracts.GitFileChange{}
	for _, source := range []contracts.GitSourceID{contracts.GitSourceStaged, contracts.GitSourceUnstaged} {
		dataset := view.Datasets[source]
		if dataset.Revision > result.Revision {
			result.Revision = dataset.Revision
		}
		for _, file := range dataset.Changes {
			byPath[contracts.NormalizePathKey(file.Path)] = file
		}
	}
	for _, file := range byPath {
		result.Changes = append(result.Changes, file)
	}
	return result
}

func (c *GitController) Suspend(key string) {
	c.mu.Lock()
	if s := c.states[key]; s != nil {
		s.watchActive = false
		c.stopWatchesLocked(s)
	}
	c.mu.Unlock()
}

func (c *GitController) CloseWorkspace(key string) {
	c.mu.Lock()
	if s := c.states[key]; s != nil {
		s.generation++
		c.stopWatchesLocked(s)
		delete(c.states, key)
	}
	c.mu.Unlock()
}

func (c *GitController) Reconnect(key string) {
	c.mu.Lock()
	if s := c.states[key]; s != nil {
		s.generation++
		s.refreshSerial++
		s.graphSerial++
		s.branchSerial++
		s.generationSerial++
		s.loading = false
		s.graph.Loading = false
		s.branchesLoading = false
		s.commit.Generating = false
		s.commitSerial++
		s.commit.Loading = false
		s.graphCursor = ""
		s.graph.HasMore = false
		s.platformKnown = false
		s.platformLoading = false
		s.diffs = map[string]*gitDiffState{}
		c.stopWatchesLocked(s)
	}
	c.mu.Unlock()
	c.Refresh(key)
}

func (c *GitController) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	for _, s := range c.states {
		s.generation++
		c.stopWatchesLocked(s)
	}
	c.mu.Unlock()
	c.cancel()
}

func (c *GitController) fireGitNotify() {
	if c == nil {
		return
	}
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	if notify != nil {
		notify()
	}
}
