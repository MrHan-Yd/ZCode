package app

import (
	"context"
	"sync"

	"zcode-native/internal/contracts"
)

func (c *ShareController) watchPublishProgress(ctx context.Context, operationID string) func() {
	stream, err := c.gateway.ListenPublishProgress(ctx, operationID)
	if err != nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		defer func() { _ = stream.Close() }()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case event, ok := <-stream.Events():
				if !ok {
					return
				}
				progress, err := contracts.ParseSharePublishProgress(event.Data)
				if err != nil {
					continue
				}
				c.mu.Lock()
				c.state.publishProgress = &progress
				c.mu.Unlock()
				c.fireNotify()
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

func (c *ShareController) watchImportProgress(ctx context.Context, operationID string) func() {
	stream, err := c.gateway.ListenImportProgress(ctx, operationID)
	if err != nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		defer func() { _ = stream.Close() }()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case event, ok := <-stream.Events():
				if !ok {
					return
				}
				progress, err := contracts.ParseShareImportProgress(event.Data)
				if err != nil {
					continue
				}
				c.mu.Lock()
				c.state.importProgress = &progress
				c.mu.Unlock()
				c.fireNotify()
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}
