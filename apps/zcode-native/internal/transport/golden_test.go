package transport

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type goldenVector struct {
	Name       string `json:"name"`
	PayloadHex string `json:"payloadHex"`
	FrameHex   string `json:"frameHex"`
}

type goldenFile struct {
	SchemaVersion int            `json:"schemaVersion"`
	Cases         []goldenVector `json:"cases"`
}

func loadGolden(t *testing.T, name string) goldenFile {
	t.Helper()
	bytes, err := os.ReadFile(filepath.Join("testdata", "rpc", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	var file goldenFile
	if err := json.Unmarshal(bytes, &file); err != nil {
		t.Fatalf("parse golden %s: %v", name, err)
	}
	if len(file.Cases) == 0 {
		t.Fatalf("golden %s has no cases", name)
	}
	return file
}

func mustHex(t *testing.T, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil {
		t.Fatalf("decode hex %q: %v", value, err)
	}
	return decoded
}

func TestGoldenVQLValues(t *testing.T) {
	file := loadGolden(t, "vql-values.json")
	expectations := map[string]func(t *testing.T, value any){
		"undefined": func(t *testing.T, value any) {
			if _, ok := value.(UndefinedValue); !ok {
				t.Fatalf("got %T, want undefined", value)
			}
		},
		"string_ascii": func(t *testing.T, value any) {
			if value != "system" {
				t.Fatalf("got %#v", value)
			}
		},
		"string_unicode": func(t *testing.T, value any) {
			if value != "héllo" {
				t.Fatalf("got %#v", value)
			}
		},
		"bytes": func(t *testing.T, value any) {
			bytesValue, ok := value.([]byte)
			if !ok || !bytes.Equal(bytesValue, []byte{1, 2, 255}) {
				t.Fatalf("got %#v", value)
			}
		},
		"array_empty": func(t *testing.T, value any) {
			array, ok := value.([]any)
			if !ok || len(array) != 0 {
				t.Fatalf("got %#v", value)
			}
		},
		"array_mixed": func(t *testing.T, value any) {
			array, ok := value.([]any)
			if !ok || len(array) != 5 || array[0] != int32(1) || array[1] != "x" {
				t.Fatalf("got %#v", value)
			}
		},
		"int_zero":     func(t *testing.T, value any) { assertInt(t, value, 0) },
		"int_128":      func(t *testing.T, value any) { assertInt(t, value, 128) },
		"int_negative": func(t *testing.T, value any) { assertInt(t, value, -1) },
		"bool_true": func(t *testing.T, value any) {
			object, ok := value.(JSONValue)
			if !ok || string(object.Raw) != "true" {
				t.Fatalf("got %#v", value)
			}
		},
		"null": func(t *testing.T, value any) {
			object, ok := value.(JSONValue)
			if !ok || string(object.Raw) != "null" {
				t.Fatalf("got %#v", value)
			}
		},
		"object": func(t *testing.T, value any) {
			object, ok := value.(JSONValue)
			if !ok {
				t.Fatalf("got %T, want JSONValue", value)
			}
			var parsed map[string]any
			if err := json.Unmarshal(object.Raw, &parsed); err != nil {
				t.Fatalf("parse object: %v", err)
			}
			if parsed["z"] != float64(1) || parsed["a"] != "x" {
				t.Fatalf("object = %#v", parsed)
			}
		},
	}
	for _, vector := range file.Cases {
		t.Run(vector.Name, func(t *testing.T) {
			value, err := DecodeValue(bufio.NewReader(bytes.NewReader(mustHex(t, vector.PayloadHex))))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			expect, ok := expectations[vector.Name]
			if !ok {
				t.Fatalf("missing expectation for %s", vector.Name)
			}
			expect(t, value)
		})
	}
}

func TestGoldenChannelMessages(t *testing.T) {
	file := loadGolden(t, "channel-messages.json")
	exact := map[string]bool{
		"initialize": true, "call_info": true, "listen_dynamic": true,
		"cancel": true, "dispose": true,
	}
	for _, vector := range file.Cases {
		t.Run(vector.Name, func(t *testing.T) {
			payload := mustHex(t, vector.PayloadHex)
			header, body, err := decodeMessage(payload)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			assertMessageShape(t, vector.Name, header, body)

			if exact[vector.Name] {
				reencoded, err := encodeMessage(header, body)
				if err != nil {
					t.Fatalf("re-encode: %v", err)
				}
				if !bytes.Equal(reencoded, payload) {
					t.Fatalf("re-encode mismatch:\n got %x\nwant %x", reencoded, payload)
				}
			}

			if vector.FrameHex != "" {
				framePayload, err := readFrame(bufio.NewReader(bytes.NewReader(mustHex(t, vector.FrameHex))))
				if err != nil {
					t.Fatalf("read frame: %v", err)
				}
				if !bytes.Equal(framePayload, payload) {
					t.Fatalf("frame payload mismatch: got %x want %x", framePayload, payload)
				}
			}
		})
	}
}

func assertMessageShape(t *testing.T, name string, header []any, body any) {
	t.Helper()
	switch name {
	case "initialize":
		if len(header) != 1 || header[0] != int32(200) {
			t.Fatalf("header = %#v", header)
		}
		if _, ok := body.(UndefinedValue); !ok {
			t.Fatalf("body = %#v, want undefined", body)
		}
	case "call_info":
		assertHeader(t, header, 100, 0, "system", "info")
		if args, ok := body.([]any); !ok || len(args) != 0 {
			t.Fatalf("body = %#v", body)
		}
	case "call_watch":
		assertHeader(t, header, 100, 1, "file-watcher", "watch")
		args, ok := body.([]any)
		if !ok || len(args) != 1 {
			t.Fatalf("body = %#v", body)
		}
		object, ok := args[0].(JSONValue)
		if !ok {
			t.Fatalf("arg = %T, want JSONValue", args[0])
		}
		var parsed map[string]any
		if err := json.Unmarshal(object.Raw, &parsed); err != nil {
			t.Fatalf("parse arg: %v", err)
		}
		if parsed["path"] != `C:\tmp` || parsed["recursive"] != false {
			t.Fatalf("arg = %#v", parsed)
		}
	case "listen_dynamic":
		assertHeader(t, header, 102, 2, "file-watcher", "onDynamicChange")
		if body != "watch-1" {
			t.Fatalf("body = %#v", body)
		}
	case "cancel":
		assertHeader(t, header, 101, 3)
		if _, ok := body.(UndefinedValue); !ok {
			t.Fatalf("body = %#v", body)
		}
	case "dispose":
		assertHeader(t, header, 103, 4)
		if _, ok := body.(UndefinedValue); !ok {
			t.Fatalf("body = %#v", body)
		}
	case "success", "error", "event":
		if len(header) < 2 {
			t.Fatalf("header = %#v", header)
		}
		if _, ok := body.(JSONValue); !ok {
			t.Fatalf("body = %T, want JSONValue", body)
		}
	default:
		t.Fatalf("unknown message %s", name)
	}
}

func assertHeader(t *testing.T, header []any, wantType int32, wantID int32, rest ...string) {
	t.Helper()
	if len(header) < 2 || header[0] != wantType || header[1] != wantID {
		t.Fatalf("header = %#v", header)
	}
	for index, value := range rest {
		if header[2+index] != value {
			t.Fatalf("header[%d] = %#v, want %q", 2+index, header[2+index], value)
		}
	}
}

func assertInt(t *testing.T, value any, want int32) {
	t.Helper()
	got, ok := value.(int32)
	if !ok || got != want {
		t.Fatalf("got %#v, want %d", value, want)
	}
}
