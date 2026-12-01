package tokens

import "testing"

func TestSpacingFollowsFourPixelGrid(t *testing.T) {
	for _, step := range SpacingSteps() {
		if step <= 0 || step/SpaceUnit != float64(int(step/SpaceUnit)) {
			t.Fatalf("spacing %v is not a positive multiple of %v", step, SpaceUnit)
		}
	}
}

func TestControlRadiusForParent(t *testing.T) {
	cases := []struct {
		parent float64
		want   float64
	}{
		{RadiusNone, RadiusLG},
		{Radius2XL, RadiusLG},
		{RadiusXL, RadiusLG},
		{RadiusLG, RadiusMD},
		{RadiusMD, RadiusSM},
		{RadiusSM, RadiusSM},
	}
	for _, c := range cases {
		if got := ControlRadiusForParent(c.parent); got != c.want {
			t.Errorf("parent %v: got %v, want %v", c.parent, got, c.want)
		}
	}
}

func TestRadiusNestingOrder(t *testing.T) {
	order := []float64{RadiusSM, RadiusMD, RadiusLG, RadiusXL, Radius2XL}
	for i := 1; i < len(order); i++ {
		if order[i] <= order[i-1] {
			t.Fatalf("radius order not increasing at index %d: %v", i, order)
		}
	}
}

func TestControlHeightsAndIcons(t *testing.T) {
	if len(ControlHeights()) != 4 || len(IconSizes()) != 5 {
		t.Fatalf("unexpected control/icon token counts")
	}
	if ControlHeight6 != 24 || ControlHeight9 != 36 {
		t.Fatalf("control height tokens changed: %v..%v", ControlHeight6, ControlHeight9)
	}
	if IconSize3 != 12 || IconSize6 != 24 {
		t.Fatalf("icon size tokens changed: %v..%v", IconSize3, IconSize6)
	}
}
