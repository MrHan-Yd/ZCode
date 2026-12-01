package transport

import (
	"fmt"

	"zcode-native/internal/contracts"
)

func (c *Channel) send(header []any, body any) error {
	payload, err := encodeMessage(header, body)
	if err != nil {
		return err
	}
	return writeFrame(c.writer, payload)
}

func (c *Channel) sendCancel(id uint32) error {
	return c.send([]any{int32(contracts.RequestTypePromiseCancel), int32(id)}, Undefined)
}

func (c *Channel) readLoop() {
	for {
		payload, err := readFrame(c.reader)
		if err != nil {
			c.fail(err)
			return
		}
		header, body, err := decodeMessage(payload)
		if err != nil {
			c.fail(err)
			return
		}
		if err := c.dispatch(header, body); err != nil {
			c.fail(err)
			return
		}
	}
}

func (c *Channel) dispatch(header []any, body any) error {
	kind, err := headerInt(header, 0)
	if err != nil {
		return err
	}
	switch byte(kind) {
	case contracts.ResponseTypeInitialize:
		c.initOnce.Do(func() { close(c.initCh) })
		return nil
	case contracts.ResponseTypePromiseOK, contracts.ResponseTypePromiseError, contracts.ResponseTypePromiseErrObj:
		id, err := headerInt(header, 1)
		if err != nil {
			return err
		}
		c.deliverPending(uint32(id), responseResult{kind: kind, body: body})
		return nil
	case contracts.ResponseTypeEventFire:
		id, err := headerInt(header, 1)
		if err != nil {
			return err
		}
		c.deliverEvent(uint32(id), body)
		return nil
	default:
		return fmt.Errorf("%w: unknown response type %d", contracts.ErrProtocol, kind)
	}
}

func (c *Channel) deliverPending(id uint32, result responseResult) {
	c.mu.Lock()
	ch, ok := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- result:
	default:
	}
}

func (c *Channel) removePending(id uint32) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}
