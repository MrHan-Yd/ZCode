package app

import (
	"testing"

	"zcode-native/internal/contracts"
)

func TestTitleUsesContractName(t *testing.T) {
	if got, want := Title(), contracts.AppName; got != want {
		t.Fatalf("Title() = %q, want %q", got, want)
	}
}
