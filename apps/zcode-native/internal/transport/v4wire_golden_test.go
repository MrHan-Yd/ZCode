package transport

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// 跨语言 golden：Go 必须能消费真实 TypeScript wire-codec 产出的 complete/fragment 帧，
// 并重组出与原逻辑帧字节完全一致的负载。

type v4GoldenBinary struct {
	Name     string `json:"name"`
	InputHex string `json:"inputHex"`
	CRC32    string `json:"crc32"`
	Base64   string `json:"base64"`
}

type v4GoldenFrameCase struct {
	Name                  string            `json:"name"`
	LogicalFrameJSON      string            `json:"logicalFrameJson"`
	DeliveryKind          string            `json:"deliveryKind"`
	Topic                 string            `json:"topic"`
	SubscriptionID        string            `json:"subscriptionId"`
	LogicalFrameID        string            `json:"logicalFrameId"`
	LogicalFrameOrdinal   int64             `json:"logicalFrameOrdinal"`
	MaxPhysicalFrameBytes int               `json:"maxPhysicalFrameBytes"`
	Kind                  string            `json:"kind"`
	WireFrames            []json.RawMessage `json:"wireFrames"`
}

type v4GoldenFile struct {
	SchemaVersion       int                 `json:"schemaVersion"`
	WireProtocolVersion int                 `json:"wireProtocolVersion"`
	Binary              []v4GoldenBinary    `json:"binary"`
	Frames              []v4GoldenFrameCase `json:"frames"`
}

func loadV4Golden(t *testing.T) v4GoldenFile {
	t.Helper()
	bytes, err := os.ReadFile(filepath.Join("testdata", "v4", "wire-golden.json"))
	if err != nil {
		t.Fatalf("read v4 golden: %v", err)
	}
	var file v4GoldenFile
	if err := json.Unmarshal(bytes, &file); err != nil {
		t.Fatalf("parse v4 golden: %v", err)
	}
	if file.SchemaVersion != 1 || file.WireProtocolVersion != 3 {
		t.Fatalf("unexpected golden header schema=%d wire=%d", file.SchemaVersion, file.WireProtocolVersion)
	}
	return file
}

func TestV4GoldenBinary(t *testing.T) {
	file := loadV4Golden(t)
	if len(file.Binary) == 0 {
		t.Fatal("golden has no binary cases")
	}
	for _, vector := range file.Binary {
		t.Run(vector.Name, func(t *testing.T) {
			input, err := hex.DecodeString(vector.InputHex)
			if err != nil {
				t.Fatalf("decode hex: %v", err)
			}
			if got := CRC32WireHex(input); got != vector.CRC32 {
				t.Fatalf("crc32 = %s, want %s", got, vector.CRC32)
			}
			if got := EncodeWireBase64(input); got != vector.Base64 {
				t.Fatalf("base64 = %q, want %q", got, vector.Base64)
			}
			if vector.Base64 == "" {
				return
			}
			decoded, err := DecodeWireBase64(vector.Base64)
			if err != nil {
				t.Fatalf("decode base64: %v", err)
			}
			if !bytes.Equal(decoded, input) {
				t.Fatalf("base64 round-trip mismatch: %x != %x", decoded, input)
			}
		})
	}
}

func TestV4GoldenFrameReassembly(t *testing.T) {
	file := loadV4Golden(t)
	if len(file.Frames) == 0 {
		t.Fatal("golden has no frame cases")
	}
	for _, testCase := range file.Frames {
		t.Run(testCase.Name, func(t *testing.T) {
			logical := []byte(testCase.LogicalFrameJSON)
			expectedKind := "complete"
			if len(testCase.WireFrames) > 1 {
				expectedKind = "fragment"
			}
			if testCase.Kind != expectedKind {
				t.Fatalf("golden kind %q != %q", testCase.Kind, expectedKind)
			}

			assembler := NewAssembler(AssemblerConfig{})
			var assembled *AssembledFrame
			for index, raw := range testCase.WireFrames {
				frame, err := DecodeTopicWireFrame(raw)
				if err != nil {
					t.Fatalf("decode wire frame %d: %v", index, err)
				}
				if frame.LogicalFrameID != testCase.LogicalFrameID ||
					frame.Topic != testCase.Topic ||
					frame.SubscriptionID != testCase.SubscriptionID ||
					frame.LogicalFrameOrdinal != testCase.LogicalFrameOrdinal {
					t.Fatalf("wire frame %d routing mismatch: %+v", index, frame)
				}
				result, fault := assembler.Accept(frame)
				if fault != nil {
					t.Fatalf("assembler fault on frame %d: %v", index, fault)
				}
				if result != nil {
					if assembled != nil {
						t.Fatalf("assembler produced multiple frames")
					}
					assembled = result
				}
			}
			if assembled == nil {
				t.Fatalf("no assembled frame for %s", testCase.Name)
			}
			if !bytes.Equal(assembled.LogicalBytes, logical) {
				t.Fatalf("assembled bytes mismatch: got %d want %d", len(assembled.LogicalBytes), len(logical))
			}
			if assembled.Topic != testCase.Topic || assembled.SubscriptionID != testCase.SubscriptionID {
				t.Fatalf("assembled routing mismatch: %+v", assembled)
			}

			if testCase.Kind == "fragment" {
				var first TopicWireFrame
				if err := json.Unmarshal(testCase.WireFrames[0], &first); err != nil {
					t.Fatalf("parse first fragment: %v", err)
				}
				if first.Checksum == nil || first.Checksum.Value != CRC32WireHex(logical) {
					t.Fatalf("checksum value mismatch: %+v", first.Checksum)
				}
			}
		})
	}
}
