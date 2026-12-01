package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"zcode-native/internal/contracts"
)

// ExitStepTimeout 是单个退出步骤的上限，避免关闭时无限等待。
const ExitStepTimeout = 5 * time.Second

// ExitStepFunc 执行一个退出步骤；应响应 ctx 取消。
type ExitStepFunc func(ctx context.Context) error

// ExitStepFailure 记录失败的退出步骤。
type ExitStepFailure struct {
	Step  string `json:"step"`
	Error string `json:"error"`
}

// ExitResult 是一次退出清理的结果。
type ExitResult struct {
	Intent    contracts.ExitIntent `json:"intent"`
	Completed []contracts.ExitStep `json:"completed"`
	Failed    []ExitStepFailure    `json:"failed,omitempty"`
	Canceled  bool                 `json:"canceled,omitempty"`
}

// Err 汇总失败与取消；全部完成时返回 nil。
func (r ExitResult) Err() error {
	if len(r.Failed) == 0 && !r.Canceled {
		return nil
	}
	parts := make([]string, 0, len(r.Failed)+1)
	for _, failure := range r.Failed {
		parts = append(parts, fmt.Sprintf("%s: %s", failure.Step, failure.Error))
	}
	if r.Canceled {
		parts = append(parts, "已取消")
	}
	return fmt.Errorf("退出清理未完成（%s）: %s", r.Intent, strings.Join(parts, "; "))
}

// ExitCoordinator 按规范顺序执行退出步骤；Begin 幂等。
type ExitCoordinator struct {
	mu      sync.Mutex
	steps   map[contracts.ExitStep]ExitStepFunc
	started bool
	done    chan struct{}
	result  ExitResult
}

// NewExitCoordinator 复制步骤表，避免调用方后续修改影响执行。
func NewExitCoordinator(steps map[contracts.ExitStep]ExitStepFunc) *ExitCoordinator {
	copied := make(map[contracts.ExitStep]ExitStepFunc, len(steps))
	for step, fn := range steps {
		copied[step] = fn
	}
	return &ExitCoordinator{steps: copied, done: make(chan struct{})}
}

// Begin 执行退出计划；重复调用等待首次执行并返回同一结果。
func (c *ExitCoordinator) Begin(ctx context.Context, plan contracts.ExitPlan) ExitResult {
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	if c.started {
		done := c.done
		c.mu.Unlock()
		<-done
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.result
	}
	c.started = true
	c.mu.Unlock()

	result := c.run(ctx, plan)

	c.mu.Lock()
	c.result = result
	close(c.done)
	c.mu.Unlock()
	return result
}

// Result 返回已完成的结果；未开始或未完成时 ok 为 false。
func (c *ExitCoordinator) Result() (ExitResult, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.done:
		return c.result, true
	default:
		return ExitResult{}, false
	}
}

func (c *ExitCoordinator) run(ctx context.Context, plan contracts.ExitPlan) ExitResult {
	result := ExitResult{Intent: plan.Intent}
	if err := plan.Validate(); err != nil {
		result.Failed = append(result.Failed, ExitStepFailure{Step: "plan", Error: err.Error()})
		return result
	}
	for _, step := range plan.Steps {
		if err := ctx.Err(); err != nil {
			result.Canceled = true
			return result
		}
		fn := c.steps[step]
		if fn == nil {
			result.Failed = append(result.Failed, ExitStepFailure{Step: string(step), Error: "未注册退出步骤"})
			continue
		}
		stepCtx, cancel := context.WithTimeout(ctx, ExitStepTimeout)
		err := runExitStep(stepCtx, fn)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				result.Canceled = true
				return result
			}
			result.Failed = append(result.Failed, ExitStepFailure{Step: string(step), Error: err.Error()})
			continue
		}
		result.Completed = append(result.Completed, step)
	}
	return result
}

func runExitStep(ctx context.Context, fn ExitStepFunc) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return fn(ctx)
}
