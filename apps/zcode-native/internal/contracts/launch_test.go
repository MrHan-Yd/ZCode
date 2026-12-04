package contracts

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseDeepLink(t *testing.T) {
	identity := NativeIdentity()
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "标准 host 形式", raw: "zcode-native://workspace/open?path=C%3A%5Cwork", want: `C:\work`},
		{name: "尾部斜杠", raw: "zcode-native://workspace/open/?path=%2Ftmp%2Fws", want: "/tmp/ws"},
		{name: "单斜杠形式", raw: "zcode-native:/workspace/open?path=%2Ftmp%2Fws", want: "/tmp/ws"},
		{name: "opaque 形式", raw: "zcode-native:workspace/open?path=%2Ftmp%2Fws", want: "/tmp/ws"},
		{name: "包裹引号", raw: `"zcode-native://workspace/open?path=%2Ftmp%2Fws"`, want: "/tmp/ws"},
	}
	for _, testCase := range cases {
		request, err := ParseDeepLink(identity, testCase.raw)
		if err != nil {
			t.Fatalf("%s: 解析失败: %v", testCase.name, err)
		}
		if request.Kind != LaunchOpenWorkspace || request.Path != testCase.want || request.Source != LaunchFromDeepLink {
			t.Fatalf("%s: 结果错误 %+v", testCase.name, request)
		}
	}
}

func TestParseDeepLinkRejections(t *testing.T) {
	identity := NativeIdentity()
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "原版 scheme", raw: "zcode://workspace/open?path=/tmp/ws", want: "原版"},
		{name: "未知 scheme", raw: "https://example.com/workspace/open", want: "未知深链 scheme"},
		{name: "缺少 path", raw: "zcode-native://workspace/open", want: "缺少 path"},
		{name: "oauth 延期", raw: "zcode-native://oauth/callback?state=x", want: "ND31"},
		{name: "原版分享 scheme", raw: "zcode://share/import?code=abc", want: "原版"},
		{name: "未知动作", raw: "zcode-native://settings/open", want: "不支持"},
		{name: "空深链", raw: "   ", want: "空深链"},
	}
	for _, testCase := range cases {
		if _, err := ParseDeepLink(identity, testCase.raw); err == nil || !strings.Contains(err.Error(), testCase.want) {
			t.Fatalf("%s: err = %v, want contains %q", testCase.name, err, testCase.want)
		}
	}
}

func TestParseLaunchArgs(t *testing.T) {
	identity := NativeIdentity()
	root := t.TempDir()
	sub := filepath.Join(root, "workspace")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("创建目录: %v", err)
	}
	file := filepath.Join(root, "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("创建文件: %v", err)
	}
	kind := func(path string) (bool, bool) {
		switch path {
		case sub:
			return true, true
		case file:
			return true, false
		default:
			return false, false
		}
	}

	t.Run("标志与等号形式", func(t *testing.T) {
		result := ParseLaunchArgs(identity, []string{"--open-workspace", sub, "--open-workspace=" + sub}, root, kind)
		if len(result.Requests) != 1 {
			t.Fatalf("重复路径应去重: %+v", result)
		}
		if result.Requests[0].Path != sub || result.Requests[0].Source != LaunchFromArgs {
			t.Fatalf("请求错误: %+v", result.Requests[0])
		}
	})

	t.Run("相对路径与引号", func(t *testing.T) {
		result := ParseLaunchArgs(identity, []string{`"workspace"`}, root, kind)
		if len(result.Requests) != 1 || result.Requests[0].Path != sub {
			t.Fatalf("相对路径解析错误: %+v", result)
		}
	})

	t.Run("文件与缺失路径拒绝", func(t *testing.T) {
		result := ParseLaunchArgs(identity, []string{file, filepath.Join(root, "missing")}, root, kind)
		if len(result.Requests) != 0 {
			t.Fatalf("文件/缺失路径不得成为请求: %+v", result.Requests)
		}
		if len(result.Rejected) != 2 {
			t.Fatalf("应记录两条拒绝: %+v", result.Rejected)
		}
	})

	t.Run("原生深链接受、原版与未知拒绝", func(t *testing.T) {
		link := "zcode-native://workspace/open?path=" + url.QueryEscape(sub)
		result := ParseLaunchArgs(identity, []string{link, "zcode://workspace/open?path=" + url.QueryEscape(sub), "https://example.com"}, root, kind)
		if len(result.Requests) != 1 || result.Requests[0].Path != sub || result.Requests[0].Source != LaunchFromDeepLink {
			t.Fatalf("深链结果错误: %+v", result)
		}
		if len(result.Rejected) != 2 {
			t.Fatalf("应拒绝原版与未知 scheme: %+v", result.Rejected)
		}
	})

	t.Run("深链工作区不存在", func(t *testing.T) {
		missing := filepath.Join(root, "missing")
		link := "zcode-native://workspace/open?path=" + url.QueryEscape(missing)
		result := ParseLaunchArgs(identity, []string{link}, root, kind)
		if len(result.Requests) != 0 || len(result.Rejected) != 1 {
			t.Fatalf("不存在的工作区应拒绝: %+v", result)
		}
	})

	t.Run("未知标志被忽略", func(t *testing.T) {
		result := ParseLaunchArgs(identity, []string{"--identity-check", "-v", "--foo=bar"}, root, kind)
		if len(result.Requests) != 0 || len(result.Rejected) != 0 {
			t.Fatalf("标志本身不应产生请求或拒绝: %+v", result)
		}
	})

	t.Run("标志值按路径校验", func(t *testing.T) {
		result := ParseLaunchArgs(identity, []string{"--tray-icon", "icon.png"}, root, kind)
		if len(result.Requests) != 0 || len(result.Rejected) != 1 {
			t.Fatalf("标志值不存在时应记录拒绝: %+v", result)
		}
	})

	t.Run("缺少工作目录拒绝相对路径", func(t *testing.T) {
		result := ParseLaunchArgs(identity, []string{"workspace"}, "", nil)
		if len(result.Requests) != 0 || len(result.Rejected) != 1 {
			t.Fatalf("相对路径缺少 cwd 应拒绝: %+v", result)
		}
	})
}

func TestParseShareImportDeepLink(t *testing.T) {
	for _, code := range []string{"a", "ABCabc012._~-", strings.Repeat("a", 512)} {
		raw := "zcode-native://share/import?code=" + url.QueryEscape(code)
		request, err := ParseDeepLink(NativeIdentity(), raw)
		if err != nil || request.Kind != LaunchImportShare || request.ShareCode != code || request.Path != "" || request.Source != LaunchFromDeepLink || request.Raw != raw {
			t.Fatalf("分享深链解析错误: %+v, %v", request, err)
		}
	}
	for _, code := range []string{"", " ", "a b", "a/b", "a+b", "a%", "中文", "a\n", "\"abc\"", strings.Repeat("a", 513)} {
		raw := "zcode-native://share/import?code=" + url.QueryEscape(code)
		if _, err := ParseDeepLink(NativeIdentity(), raw); err == nil {
			t.Fatalf("非法分享码应拒绝: %q", code)
		}
	}
	for _, query := range []string{"", "code=%ZZ", "code=abc&code=def", "code=abc&extra=%ZZ", "code=abc;code=def"} {
		if _, err := ParseDeepLink(NativeIdentity(), "zcode-native://share/import?"+query); err == nil {
			t.Fatalf("缺失、损坏或歧义query应拒绝: %q", query)
		}
	}
}

func TestParseLaunchArgsShareImportDedupAndPathBoundary(t *testing.T) {
	pathChecks := 0
	kind := func(string) (bool, bool) { pathChecks++; return true, true }
	result := ParseLaunchArgs(NativeIdentity(), []string{
		"zcode-native://share/import?code=abc",
		"zcode-native://share/import?code=def",
		"zcode-native://share/import?code=abc",
		"zcode-native://workspace/open?path=/tmp/ws",
		"zcode://share/import?code=abc",
	}, "", kind)
	if pathChecks != 1 || len(result.Requests) != 3 || len(result.Rejected) != 1 {
		t.Fatalf("仅workspace可查询文件系统且不同分享码不可被吞: checks=%d %+v", pathChecks, result)
	}
	if result.Requests[0].ShareCode != "abc" || result.Requests[1].ShareCode != "def" || result.Requests[2].Kind != LaunchOpenWorkspace {
		t.Fatalf("请求FIFO或kind错误: %+v", result.Requests)
	}
}

func TestResolveLaunchPath(t *testing.T) {
	root := t.TempDir()
	resolved, err := ResolveLaunchPath(filepath.Join(root, "a", "..", "b"), root)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if resolved != filepath.Join(root, "b") {
		t.Fatalf("路径未清理: %s", resolved)
	}
	if _, err := ResolveLaunchPath("", root); err == nil {
		t.Fatalf("空路径应报错")
	}
}

func TestTrimLaunchValue(t *testing.T) {
	cases := map[string]string{
		` "C:\work\ws" `: `C:\work\ws`,
		`'C:\work\ws'`:   `C:\work\ws`,
		`C:\work\`:       `C:\work\`,
	}
	if runtime.GOOS == "windows" {
		cases[`C:\work\ws"`] = `C:\work\ws\`
	}
	for input, want := range cases {
		if got := trimLaunchValue(input); got != want {
			t.Fatalf("trimLaunchValue(%q) = %q want %q", input, got, want)
		}
	}
}
