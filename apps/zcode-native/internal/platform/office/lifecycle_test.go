package office

import (
	"context"
	"strings"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func TestOfficeOldLeaseCannotReadOrCloseRestartedProcess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	engine := NewEngine()
	t.Cleanup(engine.Close)
	source := ports.OfficeSource{Kind: contracts.OfficeExcel, Path: "fixture.xlsx", Data: excelSample(t)}
	old, err := engine.Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	engine.mu.Lock()
	process := engine.cmd
	generation := engine.generation
	engine.mu.Unlock()
	if err = process.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		engine.mu.Lock()
		stopped := engine.cmd == nil
		engine.mu.Unlock()
		if stopped {
			break
		}
		time.Sleep(time.Millisecond)
	}
	current, err := engine.Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(current.Close)
	engine.mu.Lock()
	next := engine.generation
	engine.mu.Unlock()
	if next == generation {
		t.Fatal("重启未推进代际")
	}
	if _, err = old.ReadSheet(ctx, 0); err == nil || !strings.Contains(err.Error(), "失效") {
		t.Fatalf("旧租约读取未拒绝=%v", err)
	}
	old.Close()
	sheet, err := current.ReadSheet(ctx, 0)
	if err != nil {
		t.Fatalf("旧关闭影响新租约=%v", err)
	}
	if sheet.Name != "Styled" {
		t.Fatalf("新租约=%q", sheet.Name)
	}
}
