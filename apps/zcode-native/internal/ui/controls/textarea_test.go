package controls

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TextArea 的只读态必须拒绝输入，供会话只读/忙碌态复用。
func TestTextAreaReadOnlyRejectsTyping(t *testing.T) {
	value := ui.NewTextBuffer("固定正文")
	tt := ui.NewTester(func(c *ui.Context) {
		TextArea(c, value, InputOptions{Label: "只读草稿", ReadOnly: true})
	}, 500, 300)
	tt.Frame()
	info, ok := tt.Access("只读草稿")
	if !ok {
		t.Fatal("找不到只读草稿输入")
	}
	if !info.ReadOnly || !info.Multiline {
		t.Fatalf("应暴露只读多行输入: %+v", info)
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Type("新增")
	tt.Frame()
	if got := value.String(); got != "固定正文" {
		t.Fatalf("只读输入不应变化: %q", got)
	}
}
