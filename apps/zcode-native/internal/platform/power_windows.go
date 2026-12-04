//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

const powerRequestSystemRequired uint32 = 1

var powerKernel32 = syscall.NewLazyDLL("kernel32.dll")
var powerCreateRequest = powerKernel32.NewProc("PowerCreateRequest")
var powerSetRequest = powerKernel32.NewProc("PowerSetRequest")
var powerClearRequest = powerKernel32.NewProc("PowerClearRequest")

// 与 MyGo 的 simple REASON_CONTEXT 同布局，完整保留 union 大小。
type powerReasonContext struct {
	version uint32
	flags   uint32
	reason  *uint16
	padding [2]uintptr
}

type windowsPowerAPI struct {
	create func() (uintptr, error)
	set    func(uintptr, uint32) error
	clear  func(uintptr, uint32) error
	close  func(uintptr) error
}

func nativePowerAcquire(ctx context.Context) (io.Closer, error) {
	for _, proc := range []*syscall.LazyProc{powerCreateRequest, powerSetRequest, powerClearRequest} {
		if err := proc.Find(); err != nil {
			return nil, fmt.Errorf("%s: %w", proc.Name, err)
		}
	}
	return acquireWindowsPower(ctx, windowsPowerAPI{
		create: func() (uintptr, error) {
			reason, err := syscall.UTF16PtrFromString("ZCode Native running work")
			if err != nil {
				return 0, err
			}
			reasonContext := powerReasonContext{flags: 1, reason: reason}
			handle, _, callErr := powerCreateRequest.Call(uintptr(unsafe.Pointer(&reasonContext)))
			runtime.KeepAlive(reasonContext)
			if handle == 0 || handle == ^uintptr(0) {
				return 0, powerCallError("PowerCreateRequest", callErr)
			}
			return handle, nil
		},
		set: func(handle uintptr, kind uint32) error {
			result, _, err := powerSetRequest.Call(handle, uintptr(kind))
			if result == 0 {
				return powerCallError("PowerSetRequest", err)
			}
			return nil
		},
		clear: func(handle uintptr, kind uint32) error {
			result, _, err := powerClearRequest.Call(handle, uintptr(kind))
			if result == 0 {
				return powerCallError("PowerClearRequest", err)
			}
			return nil
		},
		close: func(handle uintptr) error { return syscall.CloseHandle(syscall.Handle(handle)) },
	})
}

func powerCallError(name string, err error) error {
	if err == nil || errors.Is(err, syscall.Errno(0)) {
		return fmt.Errorf("%s failed", name)
	}
	return fmt.Errorf("%s: %w", name, err)
}

func acquireWindowsPower(ctx context.Context, api windowsPowerAPI) (io.Closer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	handle, err := api.create()
	if err != nil {
		return nil, err
	}
	// SystemRequired 仅防自动 idle sleep；绝不设置 DisplayRequired，也不改手动/合盖策略。
	if err := api.set(handle, powerRequestSystemRequired); err != nil {
		return nil, errors.Join(err, api.close(handle))
	}
	lease := &windowsPowerLease{handle: handle, api: api}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, lease.Close())
	}
	return lease, nil
}

type windowsPowerLease struct {
	once   sync.Once
	handle uintptr
	api    windowsPowerAPI
	err    error
}

func (l *windowsPowerLease) Close() error {
	l.once.Do(func() {
		// Clear 失败也必须 CloseHandle；同一请求只释放一次，错误不可被后续 Close 掩盖。
		l.err = errors.Join(l.api.clear(l.handle, powerRequestSystemRequired), l.api.close(l.handle))
	})
	return l.err
}
