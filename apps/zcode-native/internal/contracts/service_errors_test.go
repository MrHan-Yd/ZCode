package contracts

import (
	"errors"
	"fmt"
	"testing"
)

func TestIsServiceMethodUnavailable(t *testing.T) {
	wrappedService := fmt.Errorf("setting.update 失败: %w", &BridgeError{Kind: ErrorKindService, Code: ProtocolErrorMethodNotFound, Message: "Method not found: updateRecordPreferences"})
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"service method not found", &BridgeError{Kind: ErrorKindService, Code: ProtocolErrorMethodNotFound, Message: "Method not found: updateRecordPreferences"}, true},
		{"code only", &BridgeError{Code: ProtocolErrorMethodNotFound}, true},
		{"message lower", errors.New("method not found: updateRecordPreferences"), true},
		{"message mixed case", errors.New("Method Not Found: list"), true},
		{"message inside wrapper", fmt.Errorf("outer: %w", errors.New("Method not found: getSyncStatus")), true},
		{"bridge error wrapper", wrappedService, true},
		{"plain service failure", errors.New("service refused"), false},
		{"other code", &BridgeError{Kind: ErrorKindService, Code: ProtocolErrorInvalidParams, Message: "invalid params"}, false},
		{"method unavailable", errors.New("method unavailable"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsServiceMethodUnavailable(tc.err); got != tc.want {
				t.Fatalf("IsServiceMethodUnavailable(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
