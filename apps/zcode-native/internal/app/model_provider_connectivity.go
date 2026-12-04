package app

import (
	"context"
	"strings"

	"zcode-native/internal/contracts"
)

func (c *ProviderSettingsController) TestConnectivity(input contracts.ProviderConnectivityInput) bool {
	if c == nil {
		return false
	}
	if err := input.Validate(); err != nil {
		c.setTestResult(ProviderTestKey(input.ProviderID, input.ModelID), ProviderTestState{Message: err.Error()})
		return false
	}
	key := ProviderTestKey(input.ProviderID, input.ModelID)
	c.mu.Lock()
	if c.closed || c.gateway == nil {
		c.mu.Unlock()
		return false
	}
	if existing, ok := c.snapshot.Tests[key]; ok && existing.Testing {
		c.mu.Unlock()
		return false
	}
	c.testGeneration++
	generation := c.testGeneration
	testCtx, cancel := context.WithCancel(c.ctx)
	c.testRequests[key] = &providerTestRequest{generation: generation, cancel: cancel}
	c.snapshot.Tests[key] = ProviderTestState{Testing: true}
	c.workers.Add(1)
	c.mu.Unlock()
	c.fireNotify()
	go func() {
		defer c.workers.Done()
		result, err := c.gateway.TestConnectivity(testCtx, input)
		c.finishTest(key, generation, result, err)
	}()
	return true
}

func (c *ProviderSettingsController) CancelConnectivity(providerID, modelID string) {
	if c == nil {
		return
	}
	key := ProviderTestKey(providerID, modelID)
	c.mu.Lock()
	request := c.testRequests[key]
	if request == nil {
		c.mu.Unlock()
		return
	}
	delete(c.testRequests, key)
	request.cancel()
	c.testGeneration++
	c.snapshot.Tests[key] = ProviderTestState{Cancelled: true, Message: "已取消"}
	c.mu.Unlock()
	c.fireNotify()
}

func (c *ProviderSettingsController) finishTest(key string, generation uint64, result contracts.ProviderConnectivityResult, err error) {
	c.mu.Lock()
	request := c.testRequests[key]
	if c.closed || request == nil || request.generation != generation {
		c.mu.Unlock()
		return
	}
	delete(c.testRequests, key)
	c.mu.Unlock()
	state := ProviderTestState{}
	if err != nil {
		state.Message = err.Error()
	} else if result.Success {
		state.Success = true
		state.Message = "连接成功"
	} else if result.Error != nil {
		state.Message = result.Error.Message
		state.Code = result.Error.Code
	} else {
		state.Message = "连接失败"
	}
	c.setTestResult(key, state)
}

func (c *ProviderSettingsController) setTestResult(key string, state ProviderTestState) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.snapshot.Tests[key] = state
	c.mu.Unlock()
	c.fireNotify()
}

func ProviderTestKey(providerID, modelID string) string {
	return providerID + "\x00" + modelID
}

func redactProviderSecret(message, secret string) string {
	if secret == "" || message == "" {
		return message
	}
	return strings.ReplaceAll(message, secret, "[redacted]")
}
