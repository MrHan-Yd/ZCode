package contracts

import (
	"strings"
	"testing"
)

func TestTerminalProfileValidation(t *testing.T) {
	size := 14.0
	profile := TerminalSessionProfile{
		ID: "t1", Shell: "pwsh", FontFamily: "Cascadia Mono", FontSize: &size,
		FontFamilySource: TerminalFontCustom,
		Theme:            &TerminalThemeProfile{Background: stringPtr("#101010"), Foreground: stringPtr("#f0f0f0")},
		WindowsPty:       &TerminalWindowsPty{Backend: "conpty"},
	}
	if err := profile.Validate(); err != nil {
		t.Fatalf("有效 profile 被拒: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*TerminalSessionProfile)
	}{
		{"missing id", func(p *TerminalSessionProfile) { p.ID = "" }},
		{"missing shell", func(p *TerminalSessionProfile) { p.Shell = "" }},
		{"bad font source", func(p *TerminalSessionProfile) { p.FontFamilySource = "other" }},
		{"bad font size", func(p *TerminalSessionProfile) { bad := 0.0; p.FontSize = &bad }},
		{"bad pty backend", func(p *TerminalSessionProfile) { p.WindowsPty.Backend = "unknown" }},
		{"empty theme color", func(p *TerminalSessionProfile) { p.Theme.Background = stringPtr("") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			copy := profile
			tc.mutate(&copy)
			if err := copy.Validate(); err == nil {
				t.Fatal("应拒绝无效 profile")
			}
		})
	}
}

func TestTerminalTabPlanning(t *testing.T) {
	if got := NextTerminalIndex(nil); got != 1 {
		t.Fatalf("首个编号=%d", got)
	}
	tabs := []TerminalTab{{SessionID: "a", Index: 1}, {SessionID: "c", Index: 3}}
	if got := NextTerminalIndex(tabs); got != 2 {
		t.Fatalf("最小空位=%d", got)
	}
	if got := TerminalTabTitle("project", 1); got != "project" {
		t.Fatalf("标题=%q", got)
	}
	if got := TerminalTabTitle("project", 2); got != "project 2" {
		t.Fatalf("标题=%q", got)
	}

	next, active, action := PlanCloseTerminalTab([]TerminalTab{{SessionID: "only", Index: 1}}, "only", "only")
	if action != TerminalTabActionHidePanel || len(next) != 1 || active != "only" {
		t.Fatalf("最后 tab 关闭应保活: next=%v active=%q action=%q", next, active, action)
	}

	next, active, action = PlanCloseTerminalTab(
		[]TerminalTab{{SessionID: "a", Index: 1}, {SessionID: "b", Index: 2}, {SessionID: "c", Index: 3}},
		"b", "b",
	)
	if action != TerminalTabActionRemoveTab || len(next) != 2 || next[0].SessionID != "a" || next[1].SessionID != "c" || active != "a" {
		t.Fatalf("关闭中间 tab: next=%v active=%q action=%q", next, active, action)
	}

	next, active, action = PlanExitTerminalTab([]TerminalTab{{SessionID: "only", Index: 1}}, "only", "only")
	if action != TerminalTabActionHidePanel || len(next) != 0 || active != "" {
		t.Fatalf("最后 tab 退出: next=%v active=%q action=%q", next, active, action)
	}
}

func TestBackgroundBashTabIDStable(t *testing.T) {
	first := BackgroundBashTabID("ws:/a", "", "root", "session", "work:1")
	second := BackgroundBashTabID("ws:/a", "", "root", "session", "work:1")
	if first != second || !strings.HasPrefix(first, "bash-output:") {
		t.Fatalf("id 不稳定: %q / %q", first, second)
	}
	if first == BackgroundBashTabID("ws:/a", "", "root", "session", "work:2") {
		t.Fatal("不同 work 不能复用 id")
	}
	if first == BackgroundBashTabID("ws:/b", "", "root", "session", "work:1") {
		t.Fatal("不同 workspace 不能复用 id")
	}
}

func TestBackgroundBashResultValidation(t *testing.T) {
	valid := BackgroundBashResult{
		Kind: BackgroundBashKindOutput, WorkID: "w", Status: BackgroundBashRunning,
		Output: "hello", OutputPath: "/tmp/out.log",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("有效结果被拒: %v", err)
	}
	if err := (BackgroundBashResult{Kind: BackgroundBashKindUnavailable, WorkID: "w", Code: "missing"}).Validate(); err != nil {
		t.Fatalf("错误结果被拒: %v", err)
	}
	tooLong := valid
	tooLong.Output = strings.Repeat("x", BackgroundBashMaxOutputLength+1)
	if err := tooLong.Validate(); err == nil {
		t.Fatal("超长输出应拒绝")
	}
	badStatus := valid
	badStatus.Status = "unknown"
	if err := badStatus.Validate(); err == nil {
		t.Fatal("未知状态应拒绝")
	}
	missingPath := valid
	missingPath.OutputPath = ""
	if err := missingPath.Validate(); err == nil {
		t.Fatal("缺少输出路径应拒绝")
	}
	if err := (BackgroundBashResult{Kind: "unknown", WorkID: "w"}).Validate(); err == nil {
		t.Fatal("未知 kind 应拒绝")
	}
}

func stringPtr(value string) *string { return &value }
