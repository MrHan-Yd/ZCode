package contracts

import (
	"encoding/json"
	"errors"
	"strings"
)

func ParseShareFailure(err error) ShareFailure {
	if err == nil {
		return ShareFailure{}
	}
	failure := ShareFailure{Message: err.Error()}
	var bridgeErr *BridgeError
	if !errors.As(err, &bridgeErr) || len(bridgeErr.Data) == 0 {
		return failure
	}
	var payload struct {
		Message string          `json:"message"`
		Code    int             `json:"code"`
		Status  int             `json:"status"`
		Details json.RawMessage `json:"details"`
	}
	if json.Unmarshal(bridgeErr.Data, &payload) != nil {
		return failure
	}
	if strings.TrimSpace(payload.Message) != "" {
		failure.Message = payload.Message
	}
	failure.Code = payload.Code
	failure.StatusCode = payload.Status
	details := payload.Details
	if len(details) == 0 {
		// 兼容直接把 details 平铺在错误载荷上的宿主。
		details = bridgeErr.Data
	}
	var detailWire struct {
		RequestID  string           `json:"requestId"`
		ReasonCode string           `json:"reasonCode"`
		Message    string           `json:"message"`
		Issues     []shareIssueWire `json:"issues"`
	}
	if json.Unmarshal(details, &detailWire) == nil {
		failure.RequestID = strings.TrimSpace(detailWire.RequestID)
		failure.ReasonCode = strings.TrimSpace(detailWire.ReasonCode)
		failure.Issues = decodeShareIssues(detailWire.Issues)
		if failure.Message == "" {
			failure.Message = strings.TrimSpace(detailWire.Message)
		}
	}
	return failure
}

func appendUnique(values []string, value string) []string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return values
	}
	for _, existing := range values {
		if existing == trimmed {
			return values
		}
	}
	return append(values, trimmed)
}
