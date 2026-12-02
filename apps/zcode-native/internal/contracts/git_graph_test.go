package contracts

import (
	"reflect"
	"slices"
	"testing"
)

func TestBuildGitGraphRowsTopology(t *testing.T) {
	for _, tc := range []struct {
		name       string
		commits    []GitGraphCommit
		lanes      []int
		laneCounts []int
		edges      [][]GitGraphEdge
	}{
		{
			name: "linear",
			commits: []GitGraphCommit{
				{Hash: "tip", Parents: []string{"middle"}}, {Hash: "middle", Parents: []string{"root"}}, {Hash: "root"},
			},
			lanes: []int{0, 0, 0}, laneCounts: []int{1, 1, 1},
			edges: [][]GitGraphEdge{{{0, 0}}, {{0, 0}}, nil},
		},
		{
			name: "merge_and_shared_parent",
			commits: []GitGraphCommit{
				{Hash: "merge", Parents: []string{"left", "right"}},
				{Hash: "left", Parents: []string{"root"}},
				{Hash: "right", Parents: []string{"root"}}, {Hash: "root"},
			},
			lanes: []int{0, 0, 1, 0}, laneCounts: []int{2, 2, 2, 1},
			edges: [][]GitGraphEdge{{{0, 0}, {0, 1}}, {{1, 1}, {0, 0}}, {{0, 0}, {1, 0}}, nil},
		},
		{
			name: "merge_second_parent_loaded_first",
			commits: []GitGraphCommit{
				{Hash: "merge", Parents: []string{"left", "right"}},
				{Hash: "right", Parents: []string{"root"}},
				{Hash: "left", Parents: []string{"root"}}, {Hash: "root"},
			},
			lanes: []int{0, 1, 0, 0}, laneCounts: []int{2, 2, 2, 1},
			edges: [][]GitGraphEdge{{{0, 0}, {0, 1}}, {{0, 0}, {1, 1}}, {{1, 0}, {0, 0}}, nil},
		},
		{
			name: "octopus_merge",
			commits: []GitGraphCommit{
				{Hash: "merge", Parents: []string{"one", "two", "three"}},
				{Hash: "one", Parents: []string{"root"}},
				{Hash: "two", Parents: []string{"root"}},
				{Hash: "three", Parents: []string{"root"}}, {Hash: "root"},
			},
			lanes: []int{0, 0, 1, 1, 0}, laneCounts: []int{3, 3, 3, 2, 1},
			edges: [][]GitGraphEdge{
				{{0, 0}, {0, 1}, {0, 2}}, {{1, 1}, {2, 2}, {0, 0}},
				{{0, 0}, {2, 1}, {1, 0}}, {{0, 0}, {1, 0}}, nil,
			},
		},
		{
			name: "unloaded_parent_persists_across_unrelated_root",
			commits: []GitGraphCommit{
				{Hash: "tip", Parents: []string{"unloaded"}}, {Hash: "unrelated-root"},
			},
			lanes: []int{0, 1}, laneCounts: []int{1, 2},
			edges: [][]GitGraphEdge{{{0, 0}}, {{0, 0}}},
		},
		{
			name: "existing_parent_reused_when_new_parent_inserted",
			commits: []GitGraphCommit{
				{Hash: "tip", Parents: []string{"shared"}},
				{Hash: "other", Parents: []string{"shared", "new"}},
				{Hash: "shared"}, {Hash: "new"},
			},
			lanes: []int{0, 1, 0, 0}, laneCounts: []int{1, 2, 2, 1},
			edges: [][]GitGraphEdge{{{0, 0}}, {{0, 0}, {1, 0}, {1, 1}}, {{1, 0}}, nil},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := nd22CloneGraphCommits(tc.commits)
			rows := BuildGitGraphRows(tc.commits)
			if len(rows) != len(tc.commits) {
				t.Fatalf("got %d rows for %d commits", len(rows), len(tc.commits))
			}
			for i, row := range rows {
				if row.Lane != tc.lanes[i] || row.LaneCount != tc.laneCounts[i] || !slices.Equal(row.Edges, tc.edges[i]) {
					t.Errorf("row %d (%s): lane=%d count=%d edges=%v, want %d/%d/%v", i, row.Commit.Hash, row.Lane, row.LaneCount, row.Edges, tc.lanes[i], tc.laneCounts[i], tc.edges[i])
				}
				if !reflect.DeepEqual(row.Commit, tc.commits[i]) {
					t.Errorf("row %d did not preserve original commit metadata", i)
				}
				if row.Lane < 0 || row.Lane >= row.LaneCount {
					t.Errorf("row %d node outside its lanes: %#v", i, row)
				}
				for _, edge := range row.Edges {
					if edge.From < 0 || edge.To < 0 || edge.From >= row.LaneCount || edge.To >= row.LaneCount {
						t.Errorf("row %d edge outside its lanes: %#v", i, edge)
					}
				}
			}
			if !reflect.DeepEqual(tc.commits, before) {
				t.Fatal("graph projection mutated source commits")
			}
			if !reflect.DeepEqual(rows, BuildGitGraphRows(tc.commits)) {
				t.Fatal("graph projection must be deterministic")
			}
		})
	}
}

func TestBuildGitGraphRowsPageBoundaryAndMetadata(t *testing.T) {
	commits := []GitGraphCommit{
		{
			Hash: "merge", Parents: []string{"left", "right"}, Subject: "merge topic",
			Refs:       []GitGraphRef{{Name: "main", Kind: "branch"}, {Name: "v1", Kind: "tag"}},
			AuthorName: nd22Ptr("author"), AuthorEmail: nd22Ptr("author@example.invalid"), AuthoredAtMs: nd22Ptr(int64(42)),
		},
		{Hash: "left", Parents: []string{"root"}},
		{Hash: "right", Parents: []string{"root"}}, {Hash: "root"},
	}
	prefix := BuildGitGraphRows(commits[:2])
	full := BuildGitGraphRows(commits)
	if !reflect.DeepEqual(prefix, full[:2]) || !reflect.DeepEqual(prefix[0].Commit, commits[0]) {
		t.Fatal("appending a page must retain earlier rows, parent continuation edges, and metadata")
	}
	last := prefix[len(prefix)-1]
	if last.LaneCount != 2 || !slices.Equal(last.Edges, []GitGraphEdge{{1, 1}, {0, 0}}) {
		t.Fatalf("page boundary lost unloaded parents: %#v", last)
	}
	if len(BuildGitGraphRows(nil)) != 0 || len(BuildGitGraphRows([]GitGraphCommit{})) != 0 {
		t.Fatal("empty history must have no fabricated rows")
	}
}

func nd22CloneGraphCommits(commits []GitGraphCommit) []GitGraphCommit {
	cloned := slices.Clone(commits)
	for i := range cloned {
		cloned[i].Parents = slices.Clone(commits[i].Parents)
		cloned[i].Refs = slices.Clone(commits[i].Refs)
	}
	return cloned
}
