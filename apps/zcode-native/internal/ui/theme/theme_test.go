package theme

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/ui/tokens"
)

func TestZaiLightKeyColors(t *testing.T) {
	p := ZaiLight()
	if p.Mode() != ModeLight {
		t.Fatalf("mode=%v", p.Mode())
	}
	cases := map[tokens.ColorRole]ui.Color{
		tokens.ColorBackground:        ui.Hex("#f8f8f8"),
		tokens.ColorForeground:        ui.Hex("#262626"),
		tokens.ColorPrimary:           ui.Hex("#000000"),
		tokens.ColorPrimaryForeground: ui.Hex("#ffffff"),
		tokens.ColorDestructive:       ui.Hex("#e03131"),
	}
	for role, want := range cases {
		got, ok := p.Color(role)
		if !ok || got != want {
			t.Fatalf("light %s = %v (ok=%v), want %v", role, got, ok, want)
		}
	}
}

func TestZaiDarkKeyColors(t *testing.T) {
	p := ZaiDark()
	if p.Mode() != ModeDark {
		t.Fatalf("mode=%v", p.Mode())
	}
	cases := map[tokens.ColorRole]ui.Color{
		tokens.ColorBackground:        ui.Hex("#161616"),
		tokens.ColorForeground:        ui.Hex("#d4d4d4"),
		tokens.ColorPrimary:           ui.Hex("#ffffff"),
		tokens.ColorPrimaryForeground: ui.Hex("#000000"),
		tokens.ColorDestructive:       ui.Hex("#ff5c5c"),
	}
	for role, want := range cases {
		got, ok := p.Color(role)
		if !ok || got != want {
			t.Fatalf("dark %s = %v (ok=%v), want %v", role, got, ok, want)
		}
	}
}

func TestPalettesCoverAllRoles(t *testing.T) {
	roles := tokens.AllColorRoles()
	for _, palette := range []Palette{ZaiLight(), ZaiDark()} {
		for _, role := range roles {
			if _, ok := palette.Color(role); !ok {
				t.Fatalf("mode %v missing role %s", palette.Mode(), role)
			}
		}
	}
}

func TestAlphaRolesAreTranslucent(t *testing.T) {
	p := ZaiLight()
	if c, _ := p.Color(tokens.ColorBorder); c.A == 255 {
		t.Fatal("border should be translucent")
	}
	if c, _ := p.Color(tokens.ColorBackground); c.A != 255 {
		t.Fatal("background should be opaque")
	}
}

// TestAdaptHighContrastStrengthensBordersAndSubtleText 检查高对比适配：
// 边框与次级文字向主前景靠近，背景等角色保持不变，全部角色仍然覆盖。
func TestAdaptHighContrastStrengthensBordersAndSubtleText(t *testing.T) {
	for _, palette := range []Palette{ZaiLight(), ZaiDark()} {
		adapted := palette.Adapt(true)
		foreground := palette.MustColor(tokens.ColorForeground)
		for _, role := range []tokens.ColorRole{
			tokens.ColorBorder,
			tokens.ColorInputBorder,
			tokens.ColorCardBorder,
			tokens.ColorPopoverBorder,
			tokens.ColorForegroundSubtle,
			tokens.ColorForegroundSubtlest,
		} {
			before := palette.MustColor(role)
			after := adapted.MustColor(role)
			if after.A <= before.A {
				t.Fatalf("mode %v %s 高对比后 alpha=%d，未强于 %d", palette.Mode(), role, after.A, before.A)
			}
			if distance(over(after, palette.MustColor(tokens.ColorBackground)), palette.MustColor(tokens.ColorBackground)) <=
				distance(over(before, palette.MustColor(tokens.ColorBackground)), palette.MustColor(tokens.ColorBackground)) {
				t.Fatalf("mode %v %s 高对比后叠在背景上未更强", palette.Mode(), role)
			}
			if after == foreground {
				t.Fatalf("mode %v %s 高对比后与主前景相同", palette.Mode(), role)
			}
		}
		if adapted.MustColor(tokens.ColorBackground) != palette.MustColor(tokens.ColorBackground) {
			t.Fatalf("mode %v 高对比改动了背景色", palette.Mode())
		}
		for _, role := range tokens.AllColorRoles() {
			if _, ok := adapted.Color(role); !ok {
				t.Fatalf("mode %v 高对比后缺少角色 %s", palette.Mode(), role)
			}
		}
	}
}

// distance 返回两色 RGB 通道差的平方和，用于比较强弱。
func distance(a, b ui.Color) int {
	dr := int(a.R) - int(b.R)
	dg := int(a.G) - int(b.G)
	db := int(a.B) - int(b.B)
	return dr*dr + dg*dg + db*db
}

// over 把半透明色叠在不透明底色上。
func over(top, base ui.Color) ui.Color {
	a := float32(top.A) / 255
	mix := func(f, b uint8) uint8 {
		return uint8(float32(f)*a + float32(b)*(1-a) + 0.5)
	}
	return ui.RGBA(mix(top.R, base.R), mix(top.G, base.G), mix(top.B, base.B), 1)
}
