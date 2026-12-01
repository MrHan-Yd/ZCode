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
