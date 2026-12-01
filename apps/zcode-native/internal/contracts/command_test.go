package contracts

import "testing"

func TestResolveQueryScope(t *testing.T) {
	cases := []struct {
		raw      string
		query    string
		scope    SearchScope
		explicit bool
	}{
		{"  >open  ", "open", SearchScopeCommands, true},
		{"# 修复", "修复", SearchScopeConversations, true},
		{"@main.go", "main.go", SearchScopeFiles, true},
		{"  普通查询 ", "普通查询", SearchScopeAll, false},
		{"", "", SearchScopeAll, false},
	}
	for _, testCase := range cases {
		resolved := ResolveQueryScope(testCase.raw)
		if resolved.Query != testCase.query || resolved.PrefixScope != testCase.scope || resolved.Explicit != testCase.explicit {
			t.Fatalf("解析 %q 得到 %+v", testCase.raw, resolved)
		}
	}
}

func TestActiveSearchScope(t *testing.T) {
	explicit := ResolveQueryScope(">x")
	if got := ActiveSearchScope(SearchScopeFiles, explicit); got != SearchScopeCommands {
		t.Fatalf("显式前缀应覆盖手工 tab: %q", got)
	}
	plain := ResolveQueryScope("x")
	if got := ActiveSearchScope(SearchScopeFiles, plain); got != SearchScopeFiles {
		t.Fatalf("无前缀应使用手工 tab: %q", got)
	}
	if got := ActiveSearchScope("bogus", plain); got != SearchScopeAll {
		t.Fatalf("非法手工 tab 应回退 all: %q", got)
	}
}

func TestCommandMatches(t *testing.T) {
	command := Command{Title: "Open Folder", Keywords: []string{"workspace", "directory"}}
	if !command.Matches("") {
		t.Fatal("空查询应匹配全部")
	}
	if !command.Matches("open dir") {
		t.Fatal("分词后每段都应命中")
	}
	if command.Matches("open missing") {
		t.Fatal("未命中的分词应拒绝")
	}
	if got := PrefixForScope(SearchScopeConversations); got != "#" {
		t.Fatalf("会话前缀应为 #: %q", got)
	}
}
