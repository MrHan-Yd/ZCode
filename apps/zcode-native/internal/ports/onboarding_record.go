package ports

import "context"

// OnboardingRecordGateway 只镜像 onboarding record 的偏好字段，不是第二份偏好权威。
//
// 调用固定走窗口 base Host；失败由调用方降级为 best-effort，不回滚 setting 写入。
type OnboardingRecordGateway interface {
	UpdateRecordPreferences(ctx context.Context, memoryEnabled bool) error
}
