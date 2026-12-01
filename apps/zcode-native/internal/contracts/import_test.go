package contracts

import (
	"path/filepath"
	"testing"
)

func testLayout(t *testing.T) RootPaths {
	t.Helper()
	home := t.TempDir()
	layout, err := BuildRootPaths(NativeIdentity(), RootInput{
		HomeDir:      home,
		UserDataRoot: filepath.Join(home, "appdata"),
		CacheRoot:    filepath.Join(home, "cache"),
	})
	if err != nil {
		t.Fatalf("构造布局失败: %v", err)
	}
	return layout
}

func validPlan(t *testing.T, layout RootPaths) ImportPlan {
	t.Helper()
	sourceRoot := filepath.Join(layout.HomeDir, ClassicRootDirName)
	artifact, _ := ImportArtifact(ArtifactMemories)
	return ImportPlan{
		BatchID:    "20260101T000000Z-deadbeef",
		SourceRoot: sourceRoot,
		DestRoot:   layout.DataRoot,
		Policy:     ConflictPolicyFail,
		Artifacts:  []Artifact{artifact},
		Entries: []ImportEntry{{
			ArtifactID: ArtifactMemories,
			SourcePath: filepath.Join(sourceRoot, "cli", "memories", "projects", "p1", "a.md"),
			DestPath:   filepath.Join(layout.DataRoot, "cli", "memories", "projects", "p1", "a.md"),
		}},
	}
}

func TestImportArtifactTable(t *testing.T) {
	for _, id := range []ArtifactID{ArtifactMemories, ArtifactSkills, ArtifactAgents} {
		artifact, ok := ImportArtifact(id)
		if !ok || !artifact.Importable {
			t.Fatalf("%s 应可导入", id)
		}
	}
	for _, id := range []ArtifactID{ArtifactHistory, ArtifactSettings, ArtifactCommands} {
		artifact, ok := ImportArtifact(id)
		if !ok || artifact.Importable {
			t.Fatalf("%s 不应可导入", id)
		}
		if artifact.Reason == "" {
			t.Fatalf("%s 必须说明延期原因", id)
		}
	}
	if _, ok := ImportArtifact(ArtifactID("nope")); ok {
		t.Fatalf("未知产物不应存在")
	}
}

func TestImportPlanValidateAcceptsValidPlan(t *testing.T) {
	layout := testLayout(t)
	if err := validPlan(t, layout).Validate(); err != nil {
		t.Fatalf("合法计划被拒绝: %v", err)
	}
}

func TestImportPlanValidateRejects(t *testing.T) {
	layout := testLayout(t)

	cases := map[string]func(ImportPlan) ImportPlan{
		"bad batch": func(p ImportPlan) ImportPlan { p.BatchID = "../escape"; return p },
		"bad source": func(p ImportPlan) ImportPlan {
			p.SourceRoot = filepath.Join(layout.HomeDir, ".not-zcode")
			p.Entries[0].SourcePath = filepath.Join(p.SourceRoot, "a.md")
			return p
		},
		"bad dest root": func(p ImportPlan) ImportPlan { p.DestRoot = filepath.Join(layout.HomeDir, "elsewhere"); return p },
		"source inside dest": func(p ImportPlan) ImportPlan {
			p.SourceRoot = filepath.Join(layout.DataRoot, "cli", ClassicRootDirName)
			p.Entries[0].SourcePath = filepath.Join(p.SourceRoot, "a.md")
			return p
		},
		"escaping entry": func(p ImportPlan) ImportPlan {
			p.Entries[0].DestPath = filepath.Join(layout.HomeDir, "escaped.md")
			return p
		},
		"duplicate dest": func(p ImportPlan) ImportPlan {
			p.Entries = append(p.Entries, p.Entries[0])
			return p
		},
		"bad policy": func(p ImportPlan) ImportPlan { p.Policy = "overwrite"; return p },
		"blocked artifact": func(p ImportPlan) ImportPlan {
			artifact, _ := ImportArtifact(ArtifactSettings)
			p.Artifacts = []Artifact{artifact}
			return p
		},
	}
	for name, mutate := range cases {
		plan := mutate(validPlan(t, layout))
		if err := plan.Validate(); err == nil {
			t.Fatalf("%s: 非法计划应被拒绝", name)
		}
	}
}

func TestValidateImportSourceForLayoutRejectsNativeRoot(t *testing.T) {
	layout := testLayout(t)
	for _, source := range []string{layout.DataRoot, layout.BootstrapRoot, layout.UserDataRoot, layout.CacheRoot} {
		if err := ValidateImportSourceForLayout(layout, source); err == nil {
			t.Fatalf("原生根不应作为导入源: %s", source)
		}
	}
	if err := ValidateImportSourceForLayout(layout, filepath.Join(layout.HomeDir, ClassicRootDirName)); err != nil {
		t.Fatalf("原版根应放行: %v", err)
	}
}
