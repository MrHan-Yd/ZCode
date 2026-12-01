package contracts

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestBase64ByteLengthAndChunkMath(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("hello"))
	if length, err := DecodedBase64ByteLength(encoded); err != nil || length != 5 {
		t.Fatalf("解码长度 = %d, %v", length, err)
	}
	for _, invalid := range []string{"abc", "!!!!", "AAAA=AAA", "A==="} {
		if _, err := DecodedBase64ByteLength(invalid); err == nil {
			t.Fatalf("非法 base64 应失败: %q", invalid)
		}
	}
	if count := AttachmentChunkCount(0); count != 0 {
		t.Fatalf("零字节分片数 = %d", count)
	}
	if count := AttachmentChunkCount(AttachmentUploadChunkBytes); count != 1 {
		t.Fatalf("单分片数 = %d", count)
	}
	if count := AttachmentChunkCount(AttachmentUploadChunkBytes + 1); count != 2 {
		t.Fatalf("跨分片数 = %d", count)
	}
	data := make([]byte, AttachmentUploadChunkBytes+16)
	chunk, err := EncodeAttachmentChunk(data, 1)
	if err != nil {
		t.Fatalf("编码末片失败: %v", err)
	}
	length, err := DecodedBase64ByteLength(chunk)
	if err != nil || length != 16 {
		t.Fatalf("末片长度 = %d, %v", length, err)
	}
	if _, _, err := AttachmentChunkRange(int64(len(data)), 2); err == nil {
		t.Fatal("越界分片应失败")
	}
}

func TestAttachmentChecksum(t *testing.T) {
	checksum := AttachmentChecksum([]byte("hello"))
	if !ValidAttachmentChecksum(checksum) {
		t.Fatalf("checksum 格式非法: %q", checksum)
	}
	if !strings.HasPrefix(checksum, "sha256:") || len(checksum) != len("sha256:")+64 {
		t.Fatalf("checksum 形状非法: %q", checksum)
	}
	if ValidAttachmentChecksum("sha256:XYZ") {
		t.Fatal("非法 checksum 不应通过")
	}
}

func TestAttachmentBeginValidate(t *testing.T) {
	target := AttachmentTarget{WorkspacePath: "/w", SessionID: "s1"}
	valid := AttachmentBeginParams{
		Target: target, UploadID: "upload-1", FileName: "a.bin", MIMEType: "application/octet-stream",
		TotalBytes: 10, TotalChunks: 1, Checksum: AttachmentChecksum([]byte("0123456789")),
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法 begin 校验失败: %v", err)
	}
	zero := valid
	zero.TotalBytes = 0
	zero.TotalChunks = 0
	if err := zero.Validate(); err != nil {
		t.Fatalf("零字节 begin 应合法: %v", err)
	}
	cases := []AttachmentBeginParams{
		func() AttachmentBeginParams { p := valid; p.Target.SessionID = ""; return p }(),
		func() AttachmentBeginParams { p := valid; p.UploadID = "-bad"; return p }(),
		func() AttachmentBeginParams { p := valid; p.FileName = "a\nb"; return p }(),
		func() AttachmentBeginParams { p := valid; p.MIMEType = "not-a-mime"; return p }(),
		func() AttachmentBeginParams { p := valid; p.TotalBytes = AttachmentMaxBytes + 1; return p }(),
		func() AttachmentBeginParams { p := valid; p.TotalChunks = 2; return p }(),
		func() AttachmentBeginParams { p := valid; p.Checksum = "sha256:bad"; return p }(),
		func() AttachmentBeginParams { p := zero; p.TotalChunks = 1; return p }(),
	}
	for _, params := range cases {
		if err := params.Validate(); err == nil {
			t.Fatalf("非法 begin 应失败: %+v", params)
		}
	}
}

func TestAttachmentBeginResultValidate(t *testing.T) {
	staging := AttachmentBeginResult{UploadID: "upload-1", State: "staging", NextChunkIndex: 0}
	if err := staging.Validate(); err != nil {
		t.Fatalf("staging 应合法: %v", err)
	}
	committed := AttachmentBeginResult{UploadID: "upload-1", State: "committed", Ref: "artifact://x"}
	if err := committed.Validate(); err != nil {
		t.Fatalf("committed 应合法: %v", err)
	}
	bad := []AttachmentBeginResult{
		{UploadID: "upload-1", State: "staging", Ref: "x"},
		{UploadID: "upload-1", State: "committed"},
		{UploadID: "upload-1", State: "unknown"},
		{State: "staging"},
		{UploadID: "upload-1", State: "staging", NextChunkIndex: -1},
	}
	for _, result := range bad {
		if err := result.Validate(); err == nil {
			t.Fatalf("非法 begin 结果应失败: %+v", result)
		}
	}
}

func TestAttachmentChunkValidate(t *testing.T) {
	valid := AttachmentChunkParams{
		UploadID: "upload-1", SessionID: "s1", ChunkIndex: 0,
		DataBase64: base64.StdEncoding.EncodeToString([]byte("hi")),
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法分片校验失败: %v", err)
	}
	oversized := valid
	oversized.DataBase64 = base64.StdEncoding.EncodeToString(make([]byte, AttachmentChunkMaxBytes+1))
	if err := oversized.Validate(); err == nil {
		t.Fatal("超大分片应失败")
	}
	terminal := AttachmentTerminalParams{UploadID: "upload-1", SessionID: "s1"}
	if err := terminal.Validate(); err != nil {
		t.Fatalf("合法终止参数校验失败: %v", err)
	}
}

func TestAttachmentReadValidate(t *testing.T) {
	index := 0
	valid := AttachmentReadParams{
		SessionID: "s1", Ref: "artifact://x", Offset: 0, Limit: 1024,
		TargetRow: json.RawMessage(`{"rowId":"r1"}`), AttachmentIndex: &index,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法 read 校验失败: %v", err)
	}
	bad := []AttachmentReadParams{
		{SessionID: "s1", Ref: "x", Offset: -1, Limit: 1024},
		{SessionID: "s1", Ref: "x", Limit: 0},
		{SessionID: "s1", Ref: "x", Limit: AttachmentChunkMaxBytes + 1},
		{SessionID: "s1", Ref: "x", Limit: 10, TargetRow: json.RawMessage(`{}`)},
		{SessionID: "s1", Ref: "x", Limit: 10, AttachmentIndex: &index},
	}
	for _, params := range bad {
		if err := params.Validate(); err == nil {
			t.Fatalf("非法 read 应失败: %+v", params)
		}
	}
}

func TestAttachmentReadResultValidate(t *testing.T) {
	next := int64(2)
	valid := AttachmentReadResult{
		DataBase64: base64.StdEncoding.EncodeToString([]byte("hi")),
		MediaType:  "image/png", TotalBytes: 2, NextOffset: &next,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法 read 结果校验失败: %v", err)
	}
	bad := []AttachmentReadResult{
		{DataBase64: "", MediaType: "text/plain", TotalBytes: 0},
		{DataBase64: "aGk=", MediaType: "image/png", TotalBytes: AttachmentMaxBytes + 1},
		{DataBase64: "aGk=", MediaType: "image/png", TotalBytes: 2, NextOffset: ptrInt64(3)},
		{DataBase64: "!!!!", MediaType: "image/png", TotalBytes: 2},
	}
	for _, result := range bad {
		if err := result.Validate(); err == nil {
			t.Fatalf("非法 read 结果应失败: %+v", result)
		}
	}
}

func ptrInt64(value int64) *int64 { return &value }
