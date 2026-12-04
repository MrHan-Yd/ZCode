//go:build !windows && !darwin && !linux

package platform

import (
	"context"
	"io"
)

func nativePowerAcquire(ctx context.Context) (io.Closer, error) { return unsupportedPowerAcquire(ctx) }
