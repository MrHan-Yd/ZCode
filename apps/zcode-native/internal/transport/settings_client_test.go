package transport

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

type settingsSource struct {
	conn ports.ChannelConn
	err  error
}

func (s *settingsSource) Channel() (ports.ChannelConn, error) { return s.conn, s.err }
func TestSettingsClientMethodsStrictDecodeAndConnectionReplacement(t *testing.T) {
	a := &fakeGitConn{responses: map[string]json.RawMessage{"setting.get": json.RawMessage(`{"locale":"en-US","future":123}`)}}
	source := &settingsSource{conn: a}
	c, err := NewSettingsClientFrom(source)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	got, err := c.Get(ctx)
	if err != nil || got.Locale != "en-US" {
		t.Fatal(got, err)
	}
	if err = c.Update(ctx, contracts.SettingsPatch{"messageStreamShowTodos": false}); err != nil {
		t.Fatal(err)
	}
	if a.calls[1].channel != "setting" || a.calls[1].method != "update" || len(a.calls[1].args) != 1 {
		t.Fatal(a.calls)
	}
	b := &fakeGitConn{}
	source.conn = b
	if err = c.UpdateDataBaseDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if len(b.calls) != 1 || b.calls[0].method != "updateDataBaseDir" {
		t.Fatal(b.calls)
	}
	if err = c.Update(ctx, contracts.SettingsPatch{"unknown": true}); err == nil || len(b.calls) != 1 {
		t.Fatal("invalid patch reached RPC")
	}
	source.conn = nil
	if _, err = c.Get(ctx); err == nil {
		t.Fatal("missing host accepted")
	}
	source.err = errors.New("offline")
	if c.Update(ctx, contracts.SettingsPatch{"locale": "en-US"}) == nil {
		t.Fatal("offline write accepted")
	}
	source.err = nil
	source.conn = &fakeGitConn{responses: map[string]json.RawMessage{"setting.get": json.RawMessage(`{"messageStreamShowTodos":null}`)}}
	if _, err = c.Get(ctx); err == nil {
		t.Fatal("malformed known field accepted")
	}
	shellConn := &fakeGitConn{responses: map[string]json.RawMessage{"system.listIntegratedTerminalShells": json.RawMessage(`[{"dialect":"cmd","id":"cmd","label":"Command Prompt","path":"C:/shell.exe"}]`)}}
	source.conn = shellConn
	shells, err := c.GetShellOptions(ctx)
	if err != nil || len(shells) != 1 || shells[0].Mode != "shell" || shellConn.calls[0].method != "listIntegratedTerminalShells" {
		t.Fatal(shells, err)
	}
}
