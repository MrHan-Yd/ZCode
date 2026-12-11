package contracts

import (
	"errors"
	"fmt"
	"testing"
)

func validProjectMemoryWorkspace() ProjectMemoryWorkspaceSummary {
	return ProjectMemoryWorkspaceSummary{
		ID:        "F--ws-0123456789abcdef",
		Label:     "ws",
		UpdatedAt: 1700000000000,
		Files: []ProjectMemoryFileSummary{{
			Name:      "MEMORY.md",
			Path:      "/root/projects/F--ws/memory/MEMORY.md",
			Kind:      ProjectMemoryKindIndex,
			Size:      128,
			UpdatedAt: 1700000000000,
		}},
	}
}

func TestProjectMemoryFileAndWorkspaceValidate(t *testing.T) {
	if err := validProjectMemoryWorkspace().Validate(); err != nil {
		t.Fatalf("有效 workspace 被拒绝: %v", err)
	}
	if err := (ProjectMemoryWorkspaceSummary{
		ID: "ws-1", Label: "ws", UpdatedAt: 0,
		Files: []ProjectMemoryFileSummary{{Name: "a.md", Path: "/p/a.md", Kind: ProjectMemoryKindItem, Size: 0, UpdatedAt: 0}},
	}).Validate(); err != nil {
		t.Fatalf("零大小 item 被拒绝: %v", err)
	}

	invalid := []struct {
		name  string
		value ProjectMemoryWorkspaceSummary
	}{
		{"empty id", ProjectMemoryWorkspaceSummary{ID: "", Label: "ws"}},
		{"id dot", ProjectMemoryWorkspaceSummary{ID: ".", Label: "ws"}},
		{"id dotdot", ProjectMemoryWorkspaceSummary{ID: "..", Label: "ws"}},
		{"id slash", ProjectMemoryWorkspaceSummary{ID: "a/b", Label: "ws"}},
		{"id backslash", ProjectMemoryWorkspaceSummary{ID: `a\b`, Label: "ws"}},
		{"empty label", ProjectMemoryWorkspaceSummary{ID: "ws-1", Label: ""}},
		{"negative updated", ProjectMemoryWorkspaceSummary{ID: "ws-1", Label: "ws", UpdatedAt: -1}},
		{"empty file name", ProjectMemoryWorkspaceSummary{ID: "ws-1", Label: "ws",
			Files: []ProjectMemoryFileSummary{{Path: "/p/x", Kind: ProjectMemoryKindItem}}}},
		{"unknown kind", ProjectMemoryWorkspaceSummary{ID: "ws-1", Label: "ws",
			Files: []ProjectMemoryFileSummary{{Name: "x.md", Path: "/p/x", Kind: "other"}}}},
		{"empty file path", ProjectMemoryWorkspaceSummary{ID: "ws-1", Label: "ws",
			Files: []ProjectMemoryFileSummary{{Name: "x.md", Kind: ProjectMemoryKindItem}}}},
		{"negative size", ProjectMemoryWorkspaceSummary{ID: "ws-1", Label: "ws",
			Files: []ProjectMemoryFileSummary{{Name: "x.md", Path: "/p/x", Kind: ProjectMemoryKindItem, Size: -1}}}},
		{"negative file updated", ProjectMemoryWorkspaceSummary{ID: "ws-1", Label: "ws",
			Files: []ProjectMemoryFileSummary{{Name: "x.md", Path: "/p/x", Kind: ProjectMemoryKindItem, UpdatedAt: -1}}}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.value.Validate(); err == nil {
				t.Fatalf("非法 workspace 未被拒绝: %+v", tc.value)
			}
		})
	}
}

func TestProjectMemoryRootsDescriptionValidate(t *testing.T) {
	valid := ProjectMemoryRootsDescription{
		ActiveRootPath: "/data/cli/memories/projects",
		InactiveRoots: []ProjectMemoryInactiveRootSummary{
			{RootID: ProjectMemoryRootHome, Path: "/home/u/.zcode/cli/memories/projects", WorkspaceCount: 1, FileCount: 2},
			{RootID: ProjectMemoryRootDataBaseDir, Path: "/old/cli/memories/projects", WorkspaceCount: 0, FileCount: 0},
		},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("有效 roots 被拒绝: %v", err)
	}
	if err := (ProjectMemoryRootsDescription{ActiveRootPath: "/x"}).Validate(); err != nil {
		t.Fatalf("空 inactiveRoots 被拒绝: %v", err)
	}

	invalid := []struct {
		name  string
		value ProjectMemoryRootsDescription
	}{
		{"empty active", ProjectMemoryRootsDescription{}},
		{"unknown root", ProjectMemoryRootsDescription{ActiveRootPath: "/x",
			InactiveRoots: []ProjectMemoryInactiveRootSummary{{RootID: "remote", Path: "/y"}}}},
		{"empty path", ProjectMemoryRootsDescription{ActiveRootPath: "/x",
			InactiveRoots: []ProjectMemoryInactiveRootSummary{{RootID: ProjectMemoryRootHome}}}},
		{"negative workspace count", ProjectMemoryRootsDescription{ActiveRootPath: "/x",
			InactiveRoots: []ProjectMemoryInactiveRootSummary{{RootID: ProjectMemoryRootHome, Path: "/y", WorkspaceCount: -1}}}},
		{"negative file count", ProjectMemoryRootsDescription{ActiveRootPath: "/x",
			InactiveRoots: []ProjectMemoryInactiveRootSummary{{RootID: ProjectMemoryRootHome, Path: "/y", FileCount: -1}}}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.value.Validate(); err == nil {
				t.Fatalf("非法 roots 未被拒绝: %+v", tc.value)
			}
		})
	}
}

func TestProjectMemoryFileContentValidate(t *testing.T) {
	// 空正文是合法的：零字节记忆文件不应被当成协议错误。
	if err := (ProjectMemoryFileContent{Content: "", UpdatedAt: 0}).Validate(); err != nil {
		t.Fatalf("空正文被拒绝: %v", err)
	}
	if err := (ProjectMemoryFileContent{Content: "# 记忆", UpdatedAt: 1}).Validate(); err != nil {
		t.Fatalf("有效正文被拒绝: %v", err)
	}
	if err := (ProjectMemoryFileContent{UpdatedAt: -1}).Validate(); err == nil {
		t.Fatal("负时间戳未被拒绝")
	}
}

func TestProjectMemoryPathSegment(t *testing.T) {
	for _, value := range []string{"", " ", ".", "..", "a/b", `a\b`} {
		if err := ValidateProjectMemoryPathSegment("workspaceId", value); err == nil {
			t.Fatalf("非法 path segment %q 未被拒绝", value)
		}
	}
	for _, value := range []string{"ws-1", "MEMORY.md", "2026-12-11-note.md"} {
		if err := ValidateProjectMemoryPathSegment("fileName", value); err != nil {
			t.Fatalf("合法 path segment %q 被拒绝: %v", value, err)
		}
	}
}

func TestProjectMemoryErrorCode(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"file changed", fmt.Errorf("readProjectMemoryFile 失败: %s", ProjectMemoryFileChangedCode), ProjectMemoryFileChangedCode},
		{"limit", errors.New("Error: " + ProjectMemoryPreviewLimitExceededCode), ProjectMemoryPreviewLimitExceededCode},
		{"other", errors.New("io error"), ""},
	}
	for _, tc := range cases {
		if got := ProjectMemoryErrorCode(tc.err); got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}
