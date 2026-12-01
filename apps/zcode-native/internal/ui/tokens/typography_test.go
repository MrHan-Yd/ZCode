package tokens

import "testing"

func TestUIFontSizeDefaults(t *testing.T) {
	want := map[UIFontRole]float64{
		UIFontXL:      18,
		UIFontLG:      16,
		UIFontBase:    14,
		UIFontCaption: 13,
		UIFontSM:      12,
		UIFontXS:      10,
		UIFont2XS:     9,
	}
	for role, expected := range want {
		if got := UIFontSize(role, DefaultUIFontSize); got != expected {
			t.Errorf("%s: got %v, want %v", role.Name(), got, expected)
		}
	}
}

func TestUIFontSizeScalesWithBase(t *testing.T) {
	if got := UIFontSize(UIFontXL, 16); got != 20 {
		t.Fatalf("xl with base 16 = %v, want 20", got)
	}
	if got := UIFontSize(UIFont2XS, 12); got != 7 {
		t.Fatalf("2xs with base 12 = %v, want 7", got)
	}
}

func TestUIFontRoleNames(t *testing.T) {
	seen := map[string]bool{}
	for _, role := range AllUIFontRoles() {
		name := role.Name()
		if name == "" {
			t.Fatalf("role %d has empty name", role)
		}
		if seen[name] {
			t.Fatalf("duplicate role name %q", name)
		}
		seen[name] = true
	}
}

func TestMobileInputSafeIsFixed(t *testing.T) {
	if MobileInputSafeFontSize != 16 {
		t.Fatalf("mobile input safe = %v, want 16", MobileInputSafeFontSize)
	}
	if CodeDefaultFontSize != 14 {
		t.Fatalf("code default = %v, want 14", CodeDefaultFontSize)
	}
}
