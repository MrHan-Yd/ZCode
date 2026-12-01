package transport

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"zcode-native/internal/contracts"
)

func TestWriteVQLKnownValues(t *testing.T) {
	cases := []struct {
		value uint32
		hex   string
	}{
		{0, "00"},
		{127, "7f"},
		{128, "8001"},
		{16383, "ff7f"},
		{16384, "808001"},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		writeVQL(&buf, tc.value)
		if got := hex.EncodeToString(buf.Bytes()); got != tc.hex {
			t.Fatalf("writeVQL(%d) = %s, want %s", tc.value, got, tc.hex)
		}
	}
}

func TestEncodeNegativeInt32MatchesJS(t *testing.T) {
	var buf bytes.Buffer
	if err := EncodeValue(&buf, int32(-1)); err != nil {
		t.Fatalf("encode -1: %v", err)
	}
	want := "06ffffffff0f"
	if got := hex.EncodeToString(buf.Bytes()); got != want {
		t.Fatalf("encode -1 = %s, want %s", got, want)
	}

	reader := bufio.NewReader(bytes.NewReader(buf.Bytes()))
	value, err := DecodeValue(reader)
	if err != nil {
		t.Fatalf("decode -1: %v", err)
	}
	if value != int32(-1) {
		t.Fatalf("decode -1 = %#v, want -1", value)
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	values := []any{
		Undefined,
		"héllo",
		[]byte{1, 2, 3},
		[]any{int32(1), "x", true, nil},
		map[string]any{"a": int32(1), "b": "c"},
		int32(-123),
	}
	for _, value := range values {
		var buf bytes.Buffer
		if err := EncodeValue(&buf, value); err != nil {
			t.Fatalf("encode %#v: %v", value, err)
		}
		decoded, err := DecodeValue(bufio.NewReader(bytes.NewReader(buf.Bytes())))
		if err != nil {
			t.Fatalf("decode %#v: %v", value, err)
		}
		if !sameValue(value, decoded) {
			t.Fatalf("round trip %#v -> %#v", value, decoded)
		}
	}
}

func TestEncodeMessageKnownBytes(t *testing.T) {
	payload, err := encodeMessage(
		[]any{int32(100), int32(0), "system", "info"},
		[]any{},
	)
	if err != nil {
		t.Fatalf("encode message: %v", err)
	}
	want := "040406640600010673797374656d0104696e666f0400"
	if got := hex.EncodeToString(payload); got != want {
		t.Fatalf("message = %s, want %s", got, want)
	}

	header, body, err := decodeMessage(payload)
	if err != nil {
		t.Fatalf("decode message: %v", err)
	}
	if len(header) != 4 || header[0] != int32(100) || header[2] != "system" {
		t.Fatalf("header = %#v", header)
	}
	args, ok := body.([]any)
	if !ok || len(args) != 0 {
		t.Fatalf("body = %#v, want empty array", body)
	}
}

func TestDecodeRejectsUnknownTagAndTrailingBytes(t *testing.T) {
	if _, err := DecodeValue(bufio.NewReader(bytes.NewReader([]byte{9}))); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("unknown tag error = %v, want ErrProtocol", err)
	}

	payload, _ := encodeMessage([]any{int32(200)}, Undefined)
	payload = append(payload, 0)
	if _, _, err := decodeMessage(payload); !errors.Is(err, contracts.ErrProtocol) {
		t.Fatalf("trailing byte error = %v, want ErrProtocol", err)
	}
}

func sameValue(want, got any) bool {
	switch expected := want.(type) {
	case UndefinedValue:
		_, ok := got.(UndefinedValue)
		return ok
	case []byte:
		actual, ok := got.([]byte)
		return ok && bytes.Equal(expected, actual)
	case []any:
		actual, ok := got.([]any)
		if !ok || len(actual) != len(expected) {
			return false
		}
		for i := range expected {
			if !sameValue(expected[i], actual[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		actual, ok := got.(JSONValue)
		if !ok {
			return false
		}
		var actualMap map[string]any
		if err := json.Unmarshal(actual.Raw, &actualMap); err != nil {
			return false
		}
		wantRaw, _ := marshalJSJSON(normalizeNestedBinary(expected))
		var wantMap map[string]any
		if err := json.Unmarshal(wantRaw, &wantMap); err != nil {
			return false
		}
		wantBytes, _ := json.Marshal(wantMap)
		actualBytes, _ := json.Marshal(actualMap)
		return bytes.Equal(wantBytes, actualBytes)
	case bool:
		actual, ok := got.(JSONValue)
		return ok && string(actual.Raw) == strconv.FormatBool(expected)
	case nil:
		actual, ok := got.(JSONValue)
		return ok && string(actual.Raw) == "null"
	default:
		return want == got
	}
}
