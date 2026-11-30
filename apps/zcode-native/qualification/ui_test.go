package qualification

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// ND01-I1：输入法组合期间 Enter 不得提交；提交后只提交一次。
func TestComposingEnterDoesNotSubmit(t *testing.T) {
	var draft string
	submits := 0
	tt := ui.NewTester(func(c *ui.Context) {
		in := ui.TextInput(c, &draft).AutoFocus().Label("消息")
		if in.Submitted() {
			submits++
		}
	}, 600, 300)
	tt.Frame()
	tt.Compose("中", 1)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if submits != 0 || draft != "" {
		t.Fatalf("组合期间 Enter: submits=%d draft=%q，期望 0 和空", submits, draft)
	}
	tt.Type("中")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if submits != 1 || draft != "中" {
		t.Fatalf("提交后 Enter: submits=%d draft=%q，期望 1 和 中", submits, draft)
	}
}

// ND01-I4：组合期间的普通按键不得触发快捷键；Ctrl 组合键会被框架转发，
// 因此产品层必须用 Composing() 显式拦截，否则会在选词阶段发送。
func TestShortcutDuringComposition(t *testing.T) {
	var draft string
	raw, guarded := 0, 0
	tt := ui.NewTester(func(c *ui.Context) {
		in := ui.TextInput(c, &draft).AutoFocus().Label("输入")
		if c.Shortcut(ui.Ctrl, ui.KeyEnter) {
			raw++
			if !in.Composing() {
				guarded++
			}
		}
	}, 500, 240)
	tt.Frame()
	tt.Compose("に", 1)
	tt.Key(ui.Ctrl, ui.KeyEnter)
	tt.Frame()
	if guarded != 0 {
		t.Fatalf("组合期间经 Composing() 拦截后仍发送了 %d 次", guarded)
	}
	if raw == 0 {
		t.Log("框架在组合期间直接丢弃了 Ctrl+Enter")
	}
	tt.Type("に")
	tt.Key(ui.Ctrl, ui.KeyEnter)
	tt.Frame()
	if guarded != 1 {
		t.Fatalf("组合结束后发送 %d 次，期望 1（raw=%d）", guarded, raw)
	}
}

// ND01-I3：CJK、emoji 与全角触发符进入草稿，宽度与内容不丢失。
func TestUnicodeDraftAndTriggers(t *testing.T) {
	var draft string
	tt := ui.NewTester(func(c *ui.Context) {
		ui.TextInput(c, &draft).AutoFocus().Label("输入")
	}, 500, 240)
	tt.Frame()
	tt.Type("中文😀／＠＄＃；")
	tt.Frame()
	if draft != "中文😀／＠＄＃；" {
		t.Fatalf("draft=%q，期望全角与 emoji 原样保留", draft)
	}
	if _, ok := tt.TextCaret(); !ok {
		t.Fatal("TextCaret 不可用，候选窗无法定位")
	}
}

// ND01-V1：一万行虚拟列表只构建可见行，滚动后仍保持有界构建。
func TestVirtualListBuildsBoundedRows(t *testing.T) {
	var state ui.ListState
	built := 0
	view := func(c *ui.Context) {
		built = 0
		ui.List(c, &state, 10000, func(i int) {
			built++
			ui.Text(c, fmt.Sprintf("Row %d", i))
		}).Fill()
	}
	tt := ui.NewTester(view, 600, 400)
	start := time.Now()
	tt.Frame()
	first := built
	firstFrame := time.Since(start)
	if first == 0 || first >= 10000 {
		t.Fatalf("首帧构建 %d 行，期望 1..9999", first)
	}
	for i := 0; i < 10; i++ {
		tt.Scroll(300, 200, 0, -200)
		tt.Frame()
		if built >= 10000 {
			t.Fatalf("第 %d 次滚动后仍构建 %d 行", i+1, built)
		}
	}
	if !tt.HasText("Row 0") && !tt.HasText("Row 1") && built == first {
		t.Fatalf("滚动后没有变化：built=%d，文本 %q", built, tt.Texts())
	}
	t.Logf("首帧构建=%d 用时=%s 滚动后构建=%d 文本数=%d", first, firstFrame, built, len(tt.Texts()))
}

// ND01-A1：可访问性树暴露名称、角色、焦点与标题层级。
func TestAccessibilityTree(t *testing.T) {
	var draft string
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Text(c, "设置").Role(ui.RoleHeading).Level(1)
		ui.TextInput(c, &draft).AutoFocus().Label("搜索")
		ui.PrimaryButton(c, "发送")
	}, 500, 300)
	tt.Frame()
	heading, ok := tt.Access("设置")
	if !ok || heading.Role != ui.RoleHeading {
		t.Fatalf("标题: ok=%v role=%v", ok, heading.Role)
	}
	field, ok := tt.Access("搜索")
	if !ok || field.Role != ui.RoleTextField || !field.Focusable {
		t.Fatalf("搜索框: ok=%v role=%v focusable=%v", ok, field.Role, field.Focusable)
	}
	send, ok := tt.Access("发送")
	if !ok || send.Role != ui.RoleButton {
		t.Fatalf("发送按钮: ok=%v role=%v", ok, send.Role)
	}
}

// ND01-A1：live region 公告可被测试器读取。
func TestAnnouncement(t *testing.T) {
	announced := false
	tt := ui.NewTester(func(c *ui.Context) {
		if !announced {
			c.Announce("正在发送")
			announced = true
		}
		ui.Text(c, "状态")
	}, 300, 160)
	tt.Frame()
	got := tt.Announcements()
	if len(got) == 0 || got[0] != "正在发送" {
		t.Fatalf("announcements=%q", got)
	}
}

// ND01-S3：缩放只改变每个 DIP 的像素，不改变 DIP 布局与命中测试。
// 这验证的是 DPI 缩放的几何前提；真实 150%/200% 显示器仍需手动矩阵。
func TestScaleDevicePixelsAndHitTesting(t *testing.T) {
	clicks := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Text(c, "缩放")
			if ui.PrimaryButton(c, "发送").Clicked() {
				clicks++
			}
		})
	}, 400, 300)
	tt.Frame()
	if b := tt.Image().Bounds(); b.Dx() != 400 || b.Dy() != 300 {
		t.Fatalf("100%% 图像=%dx%d，期望 400x300", b.Dx(), b.Dy())
	}
	for _, tc := range []struct {
		scale float32
		w, h  int
	}{
		{1.5, 600, 450},
		{2.0, 800, 600},
	} {
		tt.SetScale(tc.scale)
		tt.Frame()
		b := tt.Image().Bounds()
		if math.Abs(float64(b.Dx()-tc.w)) > 2 || math.Abs(float64(b.Dy()-tc.h)) > 2 {
			t.Fatalf("scale %.1f 图像=%dx%d，期望约 %dx%d", tc.scale, b.Dx(), b.Dy(), tc.w, tc.h)
		}
		if err := tt.Click("发送"); err != nil {
			t.Fatalf("scale %.1f 命中测试失败: %v", tc.scale, err)
		}
	}
	if clicks != 2 {
		t.Fatalf("缩放后点击命中 %d 次，期望 2", clicks)
	}
}

// ND01-I5：外部文件拖放可送达原生目标，路径按顺序保留。
func TestFileDropDeliversPaths(t *testing.T) {
	var dropped []string
	tt := ui.NewTester(func(c *ui.Context) {
		zone := ui.Box(c).Size(200, 100)
		if files := zone.DroppedFiles(); len(files) > 0 {
			dropped = append(dropped, files...)
		}
	}, 300, 300)
	tt.Frame()
	files := []string{`C:\tmp\a.txt`, `C:\tmp\b.png`}
	if !tt.DropFiles(50, 50, files...) {
		t.Fatal("拖放没有被目标接收")
	}
	tt.Frame()
	if !slices.Equal(dropped, files) {
		t.Fatalf("dropped=%q，期望 %q", dropped, files)
	}
}

// ND01-V3：可变行高的树形列表同样只构建可见行。
func TestOutlineVariableHeightBounded(t *testing.T) {
	const n = 10000
	roots := make([]int, n)
	for i := range roots {
		roots[i] = i
	}
	var state ui.OutlineState[int]
	built := 0
	tt := ui.NewTester(func(c *ui.Context) {
		built = 0
		ui.Outline(c, &state, roots, func(int) []int { return nil }, func(k int) {
			built++
			ui.Column(c).Children(func() {
				ui.Text(c, fmt.Sprintf("节点 %d", k))
				if k%2 == 0 {
					ui.Text(c, "副行")
				}
			})
		}).Fill()
	}, 600, 400)
	tt.Frame()
	first := built
	if first == 0 || first >= n {
		t.Fatalf("首帧构建 %d 行，期望 1..%d", first, n-1)
	}
	for i := 0; i < 10; i++ {
		tt.Scroll(300, 200, 0, -200)
		tt.Frame()
		if built >= n {
			t.Fatalf("第 %d 次滚动后仍构建了全部 %d 行", i+1, n)
		}
	}
	t.Logf("可变行高树：首帧构建=%d 滚动后构建=%d", first, built)
}

// ND01-V2：流式增长时只构建可见行，输入值不被覆盖。
func TestStreamingBoundedRows(t *testing.T) {
	var draft string
	lines := 0
	built := 0
	view := func(c *ui.Context) {
		built = 0
		ui.Column(c).Fill().Children(func() {
			ui.TextInput(c, &draft).AutoFocus().Label("输入")
			ui.List(c, nil, lines+1, func(i int) {
				built++
				ui.Text(c, fmt.Sprintf("stream %d", i))
			}).Grow(1)
		})
	}
	tt := ui.NewTester(view, 600, 400)
	tt.Frame()
	tt.Type("草稿保持")
	for i := 0; i < 50; i++ {
		lines += 20
		tt.Frame()
		if built > 400 {
			t.Fatalf("第 %d 次流式更新构建 %d 行", i+1, built)
		}
	}
	if draft != "草稿保持" {
		t.Fatalf("流式更新覆盖了草稿: %q", draft)
	}
	t.Logf("50 次更新后总行=%d 单帧构建=%d", lines+1, built)
}
