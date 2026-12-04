package app

import (
	"errors"
	"testing"
	"zcode-native/internal/contracts"
)

func TestSettingsLocalePreferenceCommitsBothOwners(t *testing.T) {
	gateway := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	store := &settingsTestStore{value: contracts.DefaultClientPreferences()}
	controller := NewSettingsController(gateway, store, nil)
	defer controller.Close()
	controller.Load()
	settingsWait(t, controller, func(s SettingsSnapshot) bool { return s.Loaded && !s.Loading })
	if !controller.UpdateLocalePreference("en-US", "zh-CN") {
		t.Fatal("locale rejected")
	}
	settingsWait(t, controller, func(s SettingsSnapshot) bool { return !s.Saving })
	snapshot := controller.Snapshot()
	if snapshot.Settings.Locale != "en-US" || snapshot.Settings.LocalePreference != "en-US" || snapshot.Preferences.LocalePreference != "en-US" {
		t.Fatal(snapshot)
	}
	store.err = errors.New("preference storage unavailable")
	if !controller.UpdateLocalePreference("zh-CN", "en-US") {
		t.Fatal("locale rejected")
	}
	settingsWait(t, controller, func(s SettingsSnapshot) bool { return !s.Saving })
	snapshot = controller.Snapshot()
	if !snapshot.Persisted || snapshot.Settings.Locale != "zh-CN" || snapshot.Preferences.LocalePreference != "en-US" || snapshot.PreferencesError == "" {
		t.Fatal(snapshot)
	}
}

func TestSettingsLocaleSystemKeepsPreferenceAndResolvesHost(t *testing.T) {
	gateway := &settingsTestGateway{value: contracts.DefaultAppSettings()}
	controller := NewSettingsController(gateway, &settingsTestStore{value: contracts.DefaultClientPreferences()}, nil)
	defer controller.Close()
	controller.Load()
	settingsWait(t, controller, func(s SettingsSnapshot) bool { return s.Loaded && !s.Loading })
	if !controller.UpdateLocalePreference("system", "en-GB") {
		t.Fatal("system rejected")
	}
	settingsWait(t, controller, func(s SettingsSnapshot) bool { return !s.Saving })
	snapshot := controller.Snapshot()
	if snapshot.Settings.Locale != "en-US" || snapshot.Settings.LocalePreference != "system" || snapshot.Preferences.LocalePreference != "system" {
		t.Fatal(snapshot)
	}
	if controller.UpdateLocalePreference("unknown", "en-US") {
		t.Fatal("invalid locale accepted")
	}
}
