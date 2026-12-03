//go:build integration

package office

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/transport"
)

func wordSample(t *testing.T) []byte {
	t.Helper()
	helper, err := locateHelper()
	if err != nil {
		t.Skip("Office helper未准备")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(helper), "..", "..", ".."))
	cmd := exec.Command("node", "--import", "tsx", "--input-type=module", "-e", `import {docxFixture} from './scripts/native/office/harness/tests/fixtures.ts';process.stdout.write(Buffer.from(docxFixture()).toString('base64'));`)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("Word fixture: %v", err)
	}
	data, err := base64.StdEncoding.DecodeString(string(out))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestOfficeRealHost(t *testing.T) {
	runtime, bundle := os.Getenv("ZCODE_NATIVE_HOST_RUNTIME"), os.Getenv("ZCODE_NATIVE_HOST_BUNDLE")
	if runtime == "" || bundle == "" {
		t.Skip("缺少隔离Host环境")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	host, err := transport.StartHost(transport.HostConfig{RuntimePath: runtime, BundlePath: bundle, WorkingDir: t.TempDir(), DataBaseDir: t.TempDir(), NativeVersion: os.Getenv("ZCODE_NATIVE_VERSION"), ClientID: "native-nd26-office"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = host.Close(context.Background()) })
	if _, err = host.Handshake(ctx); err != nil {
		t.Fatal(err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err = channel.WaitInitialize(ctx); err != nil {
		t.Fatal(err)
	}
	files, err := transport.NewFileClient(channel)
	if err != nil {
		t.Fatal(err)
	}
	engine := NewEngine()
	t.Cleanup(engine.Close)
	preview := app.NewFilePreviewController(files, nil, nil, nil, nil)
	preview.SetOfficeEngine(engine)
	t.Cleanup(preview.Close)
	dir := t.TempDir()
	scope := contracts.WorkspaceScope{WorkspacePath: dir, WorkspaceIdentity: "office-integration", WorkspacePurpose: contracts.WorkspacePurposeProject}
	for _, entry := range []struct {
		name string
		data []byte
	}{{"sample.xlsx", excelSample(t)}, {"sample.docx", wordSample(t)}} {
		t.Run(entry.name, func(t *testing.T) {
			path := filepath.Join(dir, entry.name)
			if err := os.WriteFile(path, entry.data, 0o600); err != nil {
				t.Fatal(err)
			}
			if !preview.Open(scope, path, 0) {
				t.Fatal("Office打开未被接纳")
			}
			deadline := time.Now().Add(40 * time.Second)
			for time.Now().Before(deadline) {
				view := preview.View(scope.Key(), path).Office
				if view.Error != "" {
					t.Fatal(view.Error)
				}
				if view.Ready {
					if view.Model.Kind == contracts.OfficeExcel {
						if view.Sheet == nil {
							time.Sleep(5 * time.Millisecond)
							continue
						}
						if err := view.Sheet.Validate(); err != nil {
							t.Fatal(err)
						}
						cache := ""
						for _, cell := range view.Sheet.Cells {
							if cell.Row == 0 && cell.Column == 2 {
								cache = cell.Text
							}
						}
						if cache != "99.00" {
							t.Fatalf("公式保存值=%q", cache)
						}
					} else {
						preview.RequestOfficePage(scope.Key(), path, 0)
						if len(view.PageRenders) == 0 {
							time.Sleep(5 * time.Millisecond)
							continue
						}
						if len(view.Model.Pages[0].Chars) == 0 {
							t.Fatal("Word没有真实文字几何")
						}
					}
					preview.ClosePreview(scope.Key(), path)
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
			t.Fatal("真实Host Office预览超时")
		})
	}
}

func pptxSample(t *testing.T) []byte {
	t.Helper()
	helper, err := locateHelper()
	if err != nil {
		t.Skip("Office helper未准备")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(helper), "..", "..", ".."))
	cmd := exec.Command("node", "--import", "tsx", "--input-type=module", "-e",
		`import {pptxFixture} from './scripts/native/office/harness/tests/presentation-fixtures.ts';process.stdout.write(Buffer.from(pptxFixture()).toString('base64'));`)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("PPTX fixture: %v", err)
	}
	data, err := base64.StdEncoding.DecodeString(string(out))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type integrationPDFSaver struct {
	dir  string
	path string
}

func (s *integrationPDFSaver) SavePDF(_ context.Context, name string, data []byte) (string, bool, error) {
	s.path = filepath.Join(s.dir, name)
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return "", false, err
	}
	return s.path, false, nil
}

func TestPresentationRealHost(t *testing.T) {
	runtime, bundle := os.Getenv("ZCODE_NATIVE_HOST_RUNTIME"), os.Getenv("ZCODE_NATIVE_HOST_BUNDLE")
	if runtime == "" || bundle == "" {
		t.Skip("缺少隔离Host环境")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	host, err := transport.StartHost(transport.HostConfig{RuntimePath: runtime, BundlePath: bundle,
		WorkingDir: t.TempDir(), DataBaseDir: t.TempDir(),
		NativeVersion: os.Getenv("ZCODE_NATIVE_VERSION"), ClientID: "native-nd27-pptx"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = host.Close(context.Background()) })
	if _, err = host.Handshake(ctx); err != nil {
		t.Fatal(err)
	}
	channel, err := host.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err = channel.WaitInitialize(ctx); err != nil {
		t.Fatal(err)
	}
	files, err := transport.NewFileClient(channel)
	if err != nil {
		t.Fatal(err)
	}
	engine := NewEngine()
	t.Cleanup(engine.Close)
	saver := &integrationPDFSaver{dir: t.TempDir()}
	preview := app.NewFilePreviewController(files, nil, nil, nil, nil)
	preview.SetPresentationEngine(engine)
	preview.SetPresentationPDFSaver(saver)
	t.Cleanup(preview.Close)
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.pptx")
	if err := os.WriteFile(path, pptxSample(t), 0o600); err != nil {
		t.Fatal(err)
	}
	scope := contracts.WorkspaceScope{WorkspacePath: dir, WorkspaceIdentity: "pptx-integration",
		WorkspacePurpose: contracts.WorkspacePurposeProject}
	if !preview.Open(scope, path, 0) {
		t.Fatal("PPTX 打开未被接纳")
	}
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		view := preview.View(scope.Key(), path).Presentation
		if view.Error != "" {
			t.Fatal(view.Error)
		}
		if view.Ready && len(view.PageRender.PNG) > 0 {
			if len(view.PageRender.Chars) == 0 {
				t.Fatal("PPTX 没有真实字符几何")
			}
			foundLink := false
			for _, link := range view.PageRender.Links {
				if link.Href == "https://example.com/nd27" {
					foundLink = true
				}
			}
			if !foundLink {
				t.Fatalf("PPTX 外链缺失: %+v", view.PageRender.Links)
			}
			if !preview.ExportPresentationPDF(scope.Key(), path) {
				t.Fatal("PPTX 导出未开始")
			}
			exportDeadline := time.Now().Add(40 * time.Second)
			for time.Now().Before(exportDeadline) {
				exported := preview.View(scope.Key(), path).Presentation
				if exported.ExportError != "" {
					t.Fatal(exported.ExportError)
				}
				if !exported.Exporting && exported.ExportNotice != "" {
					data, readErr := os.ReadFile(saver.path)
					if readErr != nil {
						t.Fatal(readErr)
					}
					if len(data) < 1000 || string(data[:5]) != "%PDF-" {
						t.Fatalf("PDF 导出无效: %d bytes", len(data))
					}
					preview.ClosePreview(scope.Key(), path)
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Fatal("PPTX PDF 导出超时")
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("真实 Host PPTX 预览超时")
}
