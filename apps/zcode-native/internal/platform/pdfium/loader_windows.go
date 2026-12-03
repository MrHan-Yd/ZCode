//go:build windows

package pdfium

import "syscall"

// Windows 使用标准库 LoadDLL；purego 在 v0.11.1 没有 Windows 的 dlopen。
func openLibrary(path string) (*sharedLib, error) {
	dll, err := syscall.LoadDLL(path)
	if err != nil {
		return nil, err
	}
	return &sharedLib{
		handle: uintptr(dll.Handle),
		closeFn: func() error {
			return dll.Release()
		},
		symbolFn: func(name string) (uintptr, error) {
			proc, err := dll.FindProc(name)
			if err != nil {
				return 0, err
			}
			return proc.Addr(), nil
		},
	}, nil
}
