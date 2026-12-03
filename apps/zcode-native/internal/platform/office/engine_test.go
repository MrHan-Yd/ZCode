package office

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ports"
)

func excelSample(t *testing.T) []byte {
	t.Helper()
	helper, err := locateHelper()
	if err != nil {
		t.Skip("Office helper不可用")
	}
	root := filepath.Dir(helper)
	cmd := exec.Command("node", "--input-type=module", "-e", `import {excelFixture} from './excel-fixtures.mjs';process.stdout.write(Buffer.from(excelFixture()).toString('base64'));`)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("生成正式fixture: %v", err)
	}
	data, err := base64.StdEncoding.DecodeString(string(out))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestOfficeEngineRealExcelProtocol(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	engine := NewEngine()
	t.Cleanup(engine.Close)
	doc, err := engine.Open(ctx, ports.OfficeSource{Kind: contracts.OfficeExcel, Path: "fixture.xlsx", Data: excelSample(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(doc.Close)
	model := doc.Model()
	if model.Kind != contracts.OfficeExcel || len(model.Sheets) != 3 || model.Sheets[1].Name != "中文二表" {
		t.Fatalf("模型=%+v", model)
	}
	sheet, err := doc.ReadSheet(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = sheet.Validate(); err != nil {
		t.Fatal(err)
	}
	cache := ""
	for _, cell := range sheet.Cells {
		if cell.Row == 0 && cell.Column == 2 {
			cache = cell.Text
		}
	}
	if cache != "99.00" {
		t.Fatalf("公式缓存=%q，不得重计算", cache)
	}
	if len(sheet.Merges) != 1 || sheet.ColumnWidths[1] != 0 || sheet.FrozenRows != 1 {
		t.Fatalf("布局=%+v", sheet)
	}
	doc.Close()
	doc.Close()
	if _, err = doc.ReadSheet(ctx, 0); err == nil {
		t.Fatal("关闭后必须拒绝读取")
	}
}

func TestOfficeEngineCanceledAndInvalidRequests(t *testing.T) {
	engine := NewEngine()
	t.Cleanup(engine.Close)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.Open(ctx, ports.OfficeSource{Kind: contracts.OfficeExcel, Path: "fixture.xlsx", Data: excelSample(t)}); err != context.Canceled {
		t.Fatalf("cancel=%v", err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel2()
	if _, err := engine.Open(ctx2, ports.OfficeSource{Kind: contracts.OfficeExcel, Path: "fixture.xlsx", Data: []byte("bad")}); err == nil {
		t.Fatal("损坏文件应拒绝")
	}
	var result json.RawMessage
	if err := engine.call(ctx2, "readSheet", map[string]any{"documentId": "absent", "index": 0}, &result); err == nil {
		t.Fatal("未知租约应拒绝")
	}
}
