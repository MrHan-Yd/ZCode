package transport

import (
	"encoding/json"
	"strings"
	"testing"
)

func mustWireJSON(t *testing.T, frame TopicWireFrame) []byte {
	t.Helper()
	encoded, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	return encoded
}

func validFragmentFrame() TopicWireFrame {
	index, count, logicalBytes := 0, 1, 4
	data := "AAAA"
	value := "cbf43926"
	return TopicWireFrame{
		WireVersion:         3,
		Kind:                WireKindFragment,
		DeliveryKind:        DeliveryKindOnline,
		LogicalFrameID:      "lf",
		LogicalFrameOrdinal: 1,
		Topic:               "conversation/s",
		SubscriptionID:      "sub",
		FragmentIndex:       &index,
		FragmentCount:       &count,
		LogicalBytes:        &logicalBytes,
		Checksum:            &TopicWireChecksum{Algorithm: "crc32", Value: value},
		DataBase64:          &data,
	}
}

func TestDecodeTopicWireFrameValid(t *testing.T) {
	complete := TopicWireFrame{
		WireVersion:         3,
		Kind:                WireKindComplete,
		DeliveryKind:        DeliveryKindInitial,
		LogicalFrameID:      "lf",
		LogicalFrameOrdinal: 1,
		Topic:               "conversation/s",
		SubscriptionID:      "sub",
		Frame:               json.RawMessage(`{"topic":"conversation/s","subscriptionId":"sub"}`),
	}
	if _, err := DecodeTopicWireFrame(mustWireJSON(t, complete)); err != nil {
		t.Fatalf("valid complete rejected: %v", err)
	}
	if _, err := DecodeTopicWireFrame(mustWireJSON(t, validFragmentFrame())); err != nil {
		t.Fatalf("valid fragment rejected: %v", err)
	}
}

func TestDecodeTopicWireFrameRejects(t *testing.T) {
	cases := map[string]func(*TopicWireFrame){
		"bad_wire_version": func(f *TopicWireFrame) { f.WireVersion = 4 },
		"unknown_kind":     func(f *TopicWireFrame) { f.Kind = "maybe" },
		"unknown_delivery": func(f *TopicWireFrame) { f.DeliveryKind = "later" },
		"empty_id":         func(f *TopicWireFrame) { f.LogicalFrameID = "" },
		"zero_ordinal":     func(f *TopicWireFrame) { f.LogicalFrameOrdinal = 0 },
		"bad_checksum":     func(f *TopicWireFrame) { f.Checksum.Value = "ZZZ" },
		"bad_algo":         func(f *TopicWireFrame) { f.Checksum.Algorithm = "md5" },
		"index_ge_count": func(f *TopicWireFrame) {
			index := 2
			f.FragmentIndex = &index
		},
		"zero_count":         func(f *TopicWireFrame) { count := 0; f.FragmentCount = &count },
		"zero_logical_bytes": func(f *TopicWireFrame) { lb := 0; f.LogicalBytes = &lb },
		"bad_base64":         func(f *TopicWireFrame) { data := "!!!!"; f.DataBase64 = &data },
		"missing_data":       func(f *TopicWireFrame) { f.DataBase64 = nil },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			frame := validFragmentFrame()
			mutate(&frame)
			if _, err := DecodeTopicWireFrame(mustWireJSON(t, frame)); err == nil {
				t.Fatalf("expected rejection for %s", name)
			}
		})
	}
}

func TestDecodeCompleteInnerMismatch(t *testing.T) {
	complete := TopicWireFrame{
		WireVersion:         3,
		Kind:                WireKindComplete,
		DeliveryKind:        DeliveryKindInitial,
		LogicalFrameID:      "lf",
		LogicalFrameOrdinal: 1,
		Topic:               "conversation/s",
		SubscriptionID:      "sub",
		Frame:               json.RawMessage(`{"topic":"conversation/other","subscriptionId":"sub"}`),
	}
	if _, err := DecodeTopicWireFrame(mustWireJSON(t, complete)); err == nil {
		t.Fatal("expected inner topic mismatch rejection")
	}
}

func TestDecodeRejectsUnknownFieldAndTrailing(t *testing.T) {
	base := string(mustWireJSON(t, validFragmentFrame()))
	withUnknown := strings.Replace(base, `"kind"`, `"extra":1,"kind"`, 1)
	if _, err := DecodeTopicWireFrame([]byte(withUnknown)); err == nil {
		t.Fatal("expected unknown field rejection")
	}
	if _, err := DecodeTopicWireFrame([]byte(base + " 0")); err == nil {
		t.Fatal("expected trailing bytes rejection")
	}
}

func TestWireBase64Strict(t *testing.T) {
	invalid := []string{"", "abc", "ab=c", "ab cd", "====", "AAAA====", "AB=C"}
	for _, value := range invalid {
		if IsWireBase64(value) {
			t.Fatalf("IsWireBase64(%q) = true, want false", value)
		}
		if _, err := DecodeWireBase64(value); err == nil {
			t.Fatalf("DecodeWireBase64(%q) succeeded, want error", value)
		}
	}
	for _, value := range []string{"AAAA", "AA==", "AAA=", "aGVsbG8="} {
		if !IsWireBase64(value) {
			t.Fatalf("IsWireBase64(%q) = false, want true", value)
		}
	}
}
