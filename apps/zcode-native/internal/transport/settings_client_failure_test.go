package transport

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"zcode-native/internal/contracts"
)

func TestSettingsClientStrictAckErrorIdentityAndCancellation(t *testing.T) {
	conn := &fakeGitConn{responses: map[string]json.RawMessage{"setting.update": json.RawMessage(`{}`)}}
	client, _ := NewSettingsClientFrom(&settingsSource{conn: conn})
	if err := client.Update(context.Background(), contracts.SettingsPatch{"locale": "en-US"}); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatal("invalid ACK accepted", err)
	}
	serviceErr := errors.New("NATIVE_SETTINGS_SYNC_FAILED: 已保存、同步失败")
	conn.err = serviceErr
	if err := client.Update(context.Background(), contracts.SettingsPatch{"locale": "en-US"}); !errors.Is(err, serviceErr) {
		t.Fatal("RPC cause identity lost", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := len(conn.calls)
	if _, err := client.Get(ctx); !errors.Is(err, context.Canceled) || len(conn.calls) != calls {
		t.Fatal("canceled call reached host", err)
	}
	for _, raw := range []string{`null`, `{}`, `[null]`, `[{"dialect":"cmd","id":1,"label":"cmd","path":"/shell"}]`, `[{"dialect":"powershell","id":"x","label":"x","path":"/shell"}]`} {
		conn.err = nil
		conn.responses["system.listIntegratedTerminalShells"] = json.RawMessage(raw)
		if _, err := client.GetShellOptions(context.Background()); err == nil {
			t.Errorf("invalid shell catalog accepted %s", raw)
		}
	}
}
