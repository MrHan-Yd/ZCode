package app

import (
	"errors"
	"fmt"
	"log"
	"sync"

	"zcode-native/internal/contracts"
)

var (
	// ErrStartupShuttingDown 表示退出已开始，拒绝新的启动请求。
	ErrStartupShuttingDown = errors.New("应用正在退出")
	// ErrStartupFailed 表示启动失败，拒绝新的启动请求。
	ErrStartupFailed = errors.New("应用启动失败")
)

// Startup 是启动阶段与写门禁的唯一所有者。
// 深链在就绪前入队，MarkReady 后按到达顺序交付。
type Startup struct {
	mu      sync.Mutex
	state   contracts.StartupState
	pending []contracts.LaunchRequest
	deliver func(contracts.LaunchRequest)
}

// NewStartup 返回处于 Booting 阶段的启动协调器。
func NewStartup() *Startup {
	return &Startup{state: contracts.NewStartupState()}
}

// State 返回当前启动状态快照。
func (s *Startup) State() contracts.StartupState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// CanWrite 表示当前是否允许写操作。
func (s *Startup) CanWrite() bool {
	return s.State().CanWrite()
}

// Advance 迁移启动阶段。
func (s *Startup) Advance(to contracts.StartupPhase) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.state.Advance(to)
	if err != nil {
		return err
	}
	s.state = next
	return nil
}

// Fail 记录启动失败；写门禁保持关闭。
func (s *Startup) Fail(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.state.Fail(reason)
	if err != nil {
		log.Printf("记录启动失败被忽略: %v", err)
		return
	}
	s.state = next
	log.Printf("启动失败（%s）: %s", next.Phase, next.Failure)
}

// BeginShutdown 进入退出阶段；重复调用幂等。
func (s *Startup) BeginShutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.state.BeginShutdown()
	if err != nil {
		return err
	}
	s.state = next
	return nil
}

// SetLaunchDelivery 设置就绪后交付启动请求的处理器。
func (s *Startup) SetLaunchDelivery(fn func(contracts.LaunchRequest)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deliver = fn
}

// SubmitLaunch 提交一条启动请求；未就绪时排队。
func (s *Startup) SubmitLaunch(request contracts.LaunchRequest) error {
	s.mu.Lock()
	switch s.state.Phase {
	case contracts.PhaseReady:
		deliver := s.deliver
		s.mu.Unlock()
		deliverLaunch(deliver, request)
		return nil
	case contracts.PhaseShuttingDown:
		s.mu.Unlock()
		return ErrStartupShuttingDown
	case contracts.PhaseFailed:
		s.mu.Unlock()
		return ErrStartupFailed
	default:
		// 启动参数和second-instance relay可能重复送达；只合并pending，
		// 不能按空Path吞不同分享码，也不能全局去重阻止Ready后的显式重开。
		for _, pending := range s.pending {
			if pending.Kind == request.Kind &&
				((request.Kind == contracts.LaunchImportShare && pending.ShareCode == request.ShareCode) ||
					(request.Kind != contracts.LaunchImportShare && pending.Path == request.Path)) {
				s.mu.Unlock()
				return nil
			}
		}
		s.pending = append(s.pending, request)
		s.mu.Unlock()
		return nil
	}
}

// MarkReady 进入 Ready 并清空队列；已就绪时只清空队列。
func (s *Startup) MarkReady() error {
	s.mu.Lock()
	if s.state.Phase == contracts.PhaseShuttingDown {
		s.mu.Unlock()
		return ErrStartupShuttingDown
	}
	if s.state.Phase != contracts.PhaseReady {
		next, err := s.state.Advance(contracts.PhaseReady)
		if err != nil {
			s.mu.Unlock()
			return err
		}
		s.state = next
	}
	pending := s.pending
	s.pending = nil
	deliver := s.deliver
	s.mu.Unlock()
	flushLaunchQueue(deliver, pending)
	return nil
}

// RunPhase 迁移到指定阶段并执行阶段函数；panic 被转换为失败并记录阶段名。
func (s *Startup) RunPhase(to contracts.StartupPhase, fn func() error) (err error) {
	if err := s.Advance(to); err != nil {
		return err
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("启动阶段 %s panic: %v", to, recovered)
			s.Fail(err.Error())
		}
	}()
	if fn == nil {
		return nil
	}
	if runErr := fn(); runErr != nil {
		s.Fail(runErr.Error())
		return runErr
	}
	return nil
}

func flushLaunchQueue(deliver func(contracts.LaunchRequest), pending []contracts.LaunchRequest) {
	for _, request := range pending {
		deliverLaunch(deliver, request)
	}
}

func deliverLaunch(deliver func(contracts.LaunchRequest), request contracts.LaunchRequest) {
	if deliver == nil {
		log.Printf("未注册启动请求处理器，忽略 %s %s", request.Kind, request.Path)
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("交付启动请求 panic: %v", recovered)
		}
	}()
	deliver(request)
}
