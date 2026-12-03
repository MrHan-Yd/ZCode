//go:build !windows

package pdfium

import "github.com/ebitengine/purego"

// 非 Windows 平台由 purego 提供 dlopen/dlsym。
func openLibrary(path string) (*sharedLib, error) {
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	return &sharedLib{
		handle: handle,
		closeFn: func() error {
			return purego.Dlclose(handle)
		},
		symbolFn: func(name string) (uintptr, error) {
			return purego.Dlsym(handle, name)
		},
	}, nil
}
