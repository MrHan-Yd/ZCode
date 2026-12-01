package contracts

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestHelloMessageJSONFieldNames(t *testing.T) {
	raw, err := json.Marshal(HelloMessage{
		Type:     HelloMessageType,
		Version:  "4.1.3",
		Platform: "win32",
		Arch:     "x64",
		PID:      4242,
	})
	if err != nil {
		t.Fatalf("marshal hello: %v", err)
	}
	want := `{"type":"zcode-hello","version":"4.1.3","platform":"win32","arch":"x64","pid":4242}`
	if string(raw) != want {
		t.Fatalf("hello JSON = %s, want %s", raw, want)
	}
}

func TestHelloAckMessageJSONFieldNames(t *testing.T) {
	raw, err := json.Marshal(HelloAckMessage{
		Type:     HelloAckMessageType,
		Version:  "4.1.3",
		ClientID: "native-1",
	})
	if err != nil {
		t.Fatalf("marshal hello-ack: %v", err)
	}
	want := `{"type":"zcode-hello-ack","version":"4.1.3","clientId":"native-1"}`
	if string(raw) != want {
		t.Fatalf("hello-ack JSON = %s, want %s", raw, want)
	}
}

func TestValidateHello(t *testing.T) {
	valid := HelloMessage{
		Type: HelloMessageType, Version: "4.1.3", Platform: "win32", Arch: "x64", PID: 1,
	}
	if err := ValidateHello(valid); err != nil {
		t.Fatalf("valid hello rejected: %v", err)
	}

	cases := []struct {
		name string
		msg  HelloMessage
	}{
		{"wrong type", HelloMessage{Type: "other", Version: "4", Platform: "win32", Arch: "x64", PID: 1}},
		{"empty version", HelloMessage{Type: HelloMessageType, Platform: "win32", Arch: "x64", PID: 1}},
		{"empty platform", HelloMessage{Type: HelloMessageType, Version: "4", Arch: "x64", PID: 1}},
		{"non-positive pid", HelloMessage{Type: HelloMessageType, Version: "4", Platform: "win32", Arch: "x64"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateHello(tc.msg); !errors.Is(err, ErrProtocol) {
				t.Fatalf("ValidateHello() = %v, want ErrProtocol", err)
			}
		})
	}
}

func TestValidateHandshakeVersionsRequiresExactMatch(t *testing.T) {
	if err := ValidateHandshakeVersions("4.1.3", "4.1.3"); err != nil {
		t.Fatalf("equal versions rejected: %v", err)
	}
	if err := ValidateHandshakeVersions("4.1.3", "4.1.4"); !errors.Is(err, ErrProtocol) {
		t.Fatalf("mismatched versions = %v, want ErrProtocol", err)
	}
	if err := ValidateHandshakeVersions("", "4.1.3"); !errors.Is(err, ErrProtocol) {
		t.Fatalf("empty version = %v, want ErrProtocol", err)
	}
}

func TestFrameHeaderRoundTripAndGoldenBytes(t *testing.T) {
	h := FrameHeader{Type: RequestTypePromise, ID: 0x01020304, Ack: 0, Length: 5}
	got := EncodeFrameHeader(h)
	want := []byte{
		100,
		0x01, 0x02, 0x03, 0x04,
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x05,
	}
	if len(got) != FrameHeaderSize {
		t.Fatalf("header length = %d, want %d", len(got), FrameHeaderSize)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("header byte %d = %#x, want %#x", i, got[i], want[i])
		}
	}

	decoded, err := DecodeFrameHeader(got)
	if err != nil {
		t.Fatalf("decode header: %v", err)
	}
	if decoded != h {
		t.Fatalf("decoded = %+v, want %+v", decoded, h)
	}
}

func TestDecodeFrameHeaderRejectsInvalid(t *testing.T) {
	short := make([]byte, FrameHeaderSize-1)
	if _, err := DecodeFrameHeader(short); !errors.Is(err, ErrProtocol) {
		t.Fatalf("short header = %v, want ErrProtocol", err)
	}

	unknown := EncodeFrameHeader(FrameHeader{Type: 250, Length: 0})
	if _, err := DecodeFrameHeader(unknown); !errors.Is(err, ErrProtocol) {
		t.Fatalf("unknown type = %v, want ErrProtocol", err)
	}

	oversized := EncodeFrameHeader(FrameHeader{Type: RequestTypePromise, Length: MaxChannelFrameBytes + 1})
	if _, err := DecodeFrameHeader(oversized); !errors.Is(err, ErrProtocol) {
		t.Fatalf("oversized frame = %v, want ErrProtocol", err)
	}
}

func TestServiceErrorPreservesCodeMessageAndData(t *testing.T) {
	data := json.RawMessage(`{"detail":"x"}`)
	err := NewServiceError(ProtocolErrorSessionUnavail, "session unavailable", data)

	if !errors.Is(err, ErrService) {
		t.Fatalf("errors.Is(ErrService) = false")
	}
	if err.Code != -32004 || err.Message != "session unavailable" {
		t.Fatalf("service error = %+v", err)
	}
	if string(err.Data) != string(data) {
		t.Fatalf("data = %s, want %s", err.Data, data)
	}
}

func TestClosedErrorCarriesExitCode(t *testing.T) {
	err := NewClosedError(3, errors.New("boom"))
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("errors.Is(ErrClosed) = false")
	}
	if err.ExitCode != 3 {
		t.Fatalf("exit code = %d, want 3", err.ExitCode)
	}
	if !errors.Is(err, err) || err.Unwrap() == nil {
		t.Fatalf("wrapped error is not exposed")
	}
}

func TestNonNilSliceDistinguishesEmptyFromNull(t *testing.T) {
	if got := NonNilSlice[int](nil); got == nil || len(got) != 0 {
		t.Fatalf("NonNilSlice(nil) = %#v, want non-nil empty", got)
	}
	if got, err := json.Marshal(NonNilSlice[string](nil)); err != nil || string(got) != "[]" {
		t.Fatalf("marshal empty slice = %s, %v; want []", got, err)
	}
}
