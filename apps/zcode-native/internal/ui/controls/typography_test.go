package controls

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"zcode-native/internal/ui/tokens"
)

func TestControlsFontRoleConsumesContextWithoutScalingGeometry(t *testing.T) {
	var size float64
	var beforeSpacing, afterSpacing float32
	tester := ui.NewTester(func(c *ui.Context) {
		beforeSpacing = c.Theme().Spacing
		themed := *c.Theme()
		themed.FontSize = 20
		c.SetTheme(&themed)
		size = fontSize(c, tokens.UIFontSM)
		afterSpacing = c.Theme().Spacing
		value := "draft"
		selected := "one"
		on := false
		index := 0
		ui.Column(c).Children(func() {
			Button(c, ButtonOptions{Label: "Button"})
			TextInput(c, &value, InputOptions{Label: "Input"})
			Select(c, &selected, []string{"one", "two"}, SelectOptions{Label: "Select"})
			Toggle(c, &on, ToggleOptions{Label: "Toggle"})
			Tabs(c, &index, []string{"Tab"}, TabsOptions{})
		})
	}, 600, 500)
	tester.Frame()
	if size != 18 {
		t.Fatalf("sm字号=%v，期望20-2", size)
	}
	if beforeSpacing != afterSpacing {
		t.Fatal("UI字号不能缩放spacing")
	}
	input, ok := tester.Find("Input")
	if !ok {
		t.Fatal("input未呈现")
	}
	if input.H != float32(tokens.ControlHeight8) {
		t.Fatalf("输入控件几何随字号变化: %v", input.H)
	}
}
