package transport

import (
	"context"
	"encoding/json"
	"errors"

	"zcode-native/internal/contracts"
)

func (c *Channel) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isClosedLocked()
}

func (c *Channel) isClosedLocked() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func (c *Channel) fail(err error) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closeErr = err
		streams := c.streams
		c.streams = make(map[uint32]*EventStream)
		c.mu.Unlock()
		close(c.done)
		closed := contracts.NewClosedError(0, err)
		for _, stream := range streams {
			stream.terminate(closed)
		}
	})
}

func (c *Channel) closedError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closedErrorLocked()
}

func (c *Channel) closedErrorLocked() error {
	err := c.closeErr
	if err == nil {
		err = contracts.ErrClosed
	}
	return contracts.NewClosedError(0, err)
}

func contextError(ctx context.Context) error {
	kind := contracts.ErrorKindCanceled
	base := contracts.ErrCanceled
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		kind = contracts.ErrorKindTimeout
		base = contracts.ErrTimeout
	}
	return &contracts.BridgeError{Kind: kind, Message: ctx.Err().Error(), Err: errors.Join(base, ctx.Err())}
}

func bodyToJSON(body any) (json.RawMessage, error) {
	switch v := body.(type) {
	case JSONValue:
		if len(v.Raw) == 0 {
			return json.RawMessage("null"), nil
		}
		return append(json.RawMessage(nil), v.Raw...), nil
	case UndefinedValue:
		return json.RawMessage("null"), nil
	case nil:
		return json.RawMessage("null"), nil
	default:
		raw, err := marshalJSJSON(v)
		return json.RawMessage(raw), err
	}
}

func serviceErrorFromBody(body any) error {
	if value, ok := body.(JSONValue); ok {
		payload := map[string]any{}
		if err := json.Unmarshal(value.Raw, &payload); err != nil {
			return contracts.NewServiceError(0, err.Error(), value.Raw)
		}
		code := int32(0)
		if rawCode, ok := payload["code"]; ok {
			if parsed, ok := rawCode.(float64); ok {
				code = int32(parsed)
			}
		}
		message, _ := payload["message"].(string)
		if message == "" {
			message, _ = payload["name"].(string)
		}
		return contracts.NewServiceError(code, message, append([]byte(nil), value.Raw...))
	}
	if text, ok := body.(string); ok {
		return contracts.NewServiceError(0, text, nil)
	}
	return contracts.NewServiceError(0, "service rejection", nil)
}
