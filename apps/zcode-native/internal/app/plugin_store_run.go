package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

func (c *PluginStoreController) Describe(pluginID, pluginName, marketplace string, force bool) {
	if c == nil {
		return
	}
	pluginID, pluginName, marketplace = strings.TrimSpace(pluginID), strings.TrimSpace(pluginName), strings.TrimSpace(marketplace)
	if pluginID == "" || pluginName == "" || marketplace == "" {
		return
	}
	c.mu.Lock()
	if c.closed || c.gateway == nil {
		c.mu.Unlock()
		return
	}
	existing, exists := c.snapshot.Describes[pluginID]
	if exists && !force && existing.Status != "error" {
		c.mu.Unlock()
		return
	}
	target := c.snapshot.Target
	generation := c.generation
	describes := clonePluginDescribes(c.snapshot.Describes)
	describes[pluginID] = PluginDescribeSnapshot{Status: "loading"}
	c.snapshot.Describes = describes
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		result, err := c.gateway.Describe(c.ctx, target, pluginName, marketplace)
		c.mu.Lock()
		if c.closed || c.generation != generation {
			c.mu.Unlock()
			return
		}
		describes := clonePluginDescribes(c.snapshot.Describes)
		if err != nil {
			describes[pluginID] = PluginDescribeSnapshot{Status: "error", Error: pluginStoreError(err)}
		} else if len(result.Components) == 0 {
			if diagnostic, ok := contracts.FirstErrorDiagnostic(result.Diagnostics); ok {
				describes[pluginID] = PluginDescribeSnapshot{Status: "error", Error: diagnostic.Message}
			} else {
				describes[pluginID] = PluginDescribeSnapshot{Status: "loaded", Result: result}
			}
		} else {
			describes[pluginID] = PluginDescribeSnapshot{Status: "loaded", Result: result}
		}
		c.snapshot.Describes = describes
		c.mu.Unlock()
		c.fire()
	}()
}

// Cancel 取消当前带 operationId 的 Host 操作。
func (c *PluginStoreController) Cancel() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.snapshot.Busy == "" || strings.TrimSpace(c.snapshot.OperationID) == "" || c.snapshot.CancelRequested {
		c.mu.Unlock()
		return
	}
	operationID := c.snapshot.OperationID
	c.snapshot.CancelRequested = true
	c.snapshot.Busy = ""
	c.snapshot.OperationID = ""
	c.snapshot.Refreshing = false
	c.snapshot.Notice = "已请求取消操作"
	c.generation++
	opCancel := c.opCancel
	c.opCancel = nil
	gateway := c.gateway
	c.mu.Unlock()
	c.fire()
	if opCancel != nil {
		opCancel()
	}
	if gateway == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), pluginCancelTimeout)
		defer cancel()
		_, _ = gateway.CancelOperation(ctx, operationID)
	}()
}

// Close 取消在途 RPC 并等待 worker 退出。

type operationOutcome struct {
	diagnostics []contracts.PluginDiagnostic
	err         error
	notice      string
	validate    func() error
}

// runOperation 串行执行一个写操作；开始时占用 Busy，成功后重新读取概览。
func (c *PluginStoreController) runOperation(kind string, withOperationID bool, op func(context.Context, contracts.PluginStoreTarget, string) operationOutcome) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.gateway == nil {
		c.mu.Unlock()
		return
	}
	target := c.snapshot.Target
	if err := target.Validate(); err != nil {
		c.mu.Unlock()
		c.setOperationError(err)
		return
	}
	if c.snapshot.Busy != "" || c.snapshot.Loading {
		c.mu.Unlock()
		return
	}
	c.generation++
	generation := c.generation
	operationID := ""
	if withOperationID {
		c.operationSeq++
		operationID = fmt.Sprintf("native-plugin-%d", c.operationSeq)
	}
	opCtx, opCancel := context.WithCancel(c.ctx)
	c.opCancel = opCancel
	c.snapshot.Busy = kind
	c.snapshot.OperationID = operationID
	c.snapshot.CancelRequested = false
	c.snapshot.Refreshing = false
	c.snapshot.Notice = ""
	c.snapshot.OperationError = ""
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()

	if operationID != "" {
		go c.watchProgress(opCtx, generation, operationID)
	}

	go func() {
		defer c.workers.Done()
		defer opCancel()
		outcome := op(opCtx, target, operationID)
		var operationErr error
		if outcome.err != nil {
			operationErr = outcome.err
		} else if outcome.validate != nil {
			operationErr = outcome.validate()
		}
		var diagnosticErr error
		if diagnostic, ok := contracts.FirstErrorDiagnostic(outcome.diagnostics); ok {
			diagnosticErr = fmt.Errorf("%s", diagnostic.Message)
		}

		c.mu.Lock()
		if c.closed || c.generation != generation {
			c.mu.Unlock()
			return
		}
		c.snapshot.Busy = ""
		c.snapshot.OperationID = ""
		c.snapshot.Refreshing = false
		c.opCancel = nil
		// 传输失败时保留旧概览；Host 已给出业务诊断或成功时重新读取事实。
		reload := operationErr == nil
		if operationErr != nil {
			c.snapshot.OperationError = pluginStoreError(operationErr)
		} else if diagnosticErr != nil {
			c.snapshot.OperationError = pluginStoreError(diagnosticErr)
		}
		if operationErr == nil && diagnosticErr == nil {
			c.snapshot.Notice = outcome.notice
		}
		c.mu.Unlock()
		c.fire()

		if !reload {
			return
		}
		overview, known, err := c.readOverview(target)
		c.mu.Lock()
		if c.closed || c.generation != generation {
			c.mu.Unlock()
			return
		}
		if err != nil {
			c.snapshot.OperationError = pluginStoreError(fmt.Errorf("操作已提交，但刷新插件列表失败: %w", err))
			c.mu.Unlock()
			c.fire()
			return
		}
		c.snapshot.Overview = overview
		c.snapshot.MarketplaceAvailabilityKnown = known
		c.snapshot.Loaded = true
		c.snapshot.Error = ""
		hook := c.changeHook
		c.mu.Unlock()
		c.fire()
		if hook != nil && operationErr == nil && diagnosticErr == nil {
			hook(target)
		}
	}()
}

func (c *PluginStoreController) watchProgress(ctx context.Context, generation uint64, operationID string) {
	if c == nil || c.gateway == nil {
		return
	}
	stream, err := c.gateway.WatchProgress(ctx, operationID)
	if err != nil || stream == nil {
		return
	}
	defer func() { _ = stream.Close() }()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-stream.Events():
			if !ok {
				return
			}
			var notification contracts.PluginProgressNotification
			if err := json.Unmarshal(event.Data, &notification); err != nil {
				continue
			}
			if notification.OperationID != operationID || notification.State != "refreshing" {
				continue
			}
			c.mu.Lock()
			if !c.closed && c.generation == generation && c.snapshot.OperationID == operationID {
				c.snapshot.Refreshing = true
			}
			c.mu.Unlock()
			c.fire()
		}
	}
}

func (c *PluginStoreController) setOperationError(err error) {
	if c == nil || err == nil {
		return
	}
	c.mu.Lock()
	if !c.closed {
		c.snapshot.OperationError = pluginStoreError(err)
	}
	c.mu.Unlock()
	c.fire()
}

func (c *PluginStoreController) setError(message string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if !c.closed {
		c.snapshot.Error = message
	}
	c.mu.Unlock()
	c.fire()
}
