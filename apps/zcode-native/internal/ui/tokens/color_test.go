package tokens

import (
	"strings"
	"testing"
)

func TestColorRolesAreUniqueAndPrefixed(t *testing.T) {
	seen := map[ColorRole]bool{}
	for _, role := range AllColorRoles() {
		if seen[role] {
			t.Fatalf("duplicate color role %q", role)
		}
		seen[role] = true
		if !strings.HasPrefix(string(role), "color-") {
			t.Fatalf("role %q must start with color-", role)
		}
		if got := role.CSSVar(); got != "--"+string(role) {
			t.Fatalf("CSSVar for %q = %q", role, got)
		}
	}
	if len(AllColorRoles()) < 40 {
		t.Fatalf("expected at least 40 semantic roles, got %d", len(AllColorRoles()))
	}
}

func TestCoreColorRolesPresent(t *testing.T) {
	required := []ColorRole{
		ColorBackground, ColorForeground, ColorCard, ColorSurface,
		ColorPopover, ColorMenu, ColorBorder, ColorPrimary, ColorPrimaryForeground,
		ColorSuccess, ColorWarning, ColorDestructive, ColorTooltip, ColorToast,
	}
	set := map[ColorRole]bool{}
	for _, role := range AllColorRoles() {
		set[role] = true
	}
	for _, role := range required {
		if !set[role] {
			t.Fatalf("missing required color role %q", role)
		}
	}
}
