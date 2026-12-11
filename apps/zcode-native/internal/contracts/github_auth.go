package contracts

import (
	"fmt"
	"strings"
)

// GitHub Device Flow 结果状态。
//
// token 的唯一所有者是 Host `GithubTokenProvider` + `ICredentialService`：
// 原生只消费状态投影，不读取、不缓存、不落盘 access/refresh token。
// 这里的常量只表达 `packages/services/src/github/githubAuth.ts` 的判别联合，
// 不引入新的 Host 语义。
const (
	// GithubAuthBeginStatusOK 表示 Host 已拿到设备码；设备码字段全部必填。
	GithubAuthBeginStatusOK = "ok"
	// GithubAuthBeginStatusNotConfigured 表示 Host 未配置 OAuth App，未发起任何网络请求。
	GithubAuthBeginStatusNotConfigured = "not_configured"
	// GithubAuthBeginStatusDeviceFlowDisabled 表示 OAuth App 未启用 Device Flow。
	GithubAuthBeginStatusDeviceFlowDisabled = "device_flow_disabled"
	// GithubAuthBeginStatusError 表示其它可预期 GitHub 错误；message 说明原因但不含 token。
	GithubAuthBeginStatusError = "error"
)

// 轮询一次设备码的状态。
//
// 服务端无状态、不保存 deviceCode；原生持有 deviceCode/interval/expiresAt 投影，
// 并把上次使用的 interval 原样回传，Host 据此在 slow_down 时递进。
const (
	GithubAuthPollStatusPending            = "pending"
	GithubAuthPollStatusSuccess            = "success"
	GithubAuthPollStatusDenied             = "denied"
	GithubAuthPollStatusExpired            = "expired"
	GithubAuthPollStatusDeviceFlowDisabled = "device_flow_disabled"
	GithubAuthPollStatusError              = "error"
)

// 账号态原因：只允许这两种。
//
// reauth_required 表示 refresh token 也已失效，此时 connected 必须为 false；
// unverified 表示凭据在但此刻无法向 GitHub 验证（仍按已连接展示）。
const (
	GithubAuthReasonReauthRequired = "reauth_required"
	GithubAuthReasonUnverified     = "unverified"
)

// 原生侧授权 phase。
//
// 这是原生 UI 的状态机（见 specs/native-desktop/nd33），
// 与 Host 的状态枚举不是一一映射；除这三个外，未连接/失败态由 UI 自行投影。
const (
	GithubAuthPhaseIdle        = "idle"
	GithubAuthPhaseAuthorizing = "authorizing"
	GithubAuthPhaseConnected   = "connected"
)

// GithubAuthAccount 是 GitHub 账号展示信息；来自 Host 的 GET /user，不持久化。
type GithubAuthAccount struct {
	Login     string  `json:"login"`
	Name      *string `json:"name"`
	AvatarURL *string `json:"avatarUrl"`
}

// Validate 校验账号展示信息：login 必填；name/avatarUrl 若存在不得为空白。
func (a GithubAuthAccount) Validate() error {
	if strings.TrimSpace(a.Login) == "" {
		return fmt.Errorf("GitHub 账号 login 不能为空")
	}
	if a.Name != nil && strings.TrimSpace(*a.Name) == "" {
		return fmt.Errorf("GitHub 账号 name 不能为空白")
	}
	if a.AvatarURL != nil && strings.TrimSpace(*a.AvatarURL) == "" {
		return fmt.Errorf("GitHub 账号 avatarUrl 不能为空白")
	}
	return nil
}

// GithubAuthBeginResult 是发起设备码授权的结果。
//
// ok 时 deviceCode/userCode/verificationUri/interval/expiresAt 全部必填，
// 以免消费者拿不到设备码却永久空转；not_configured/device_flow_disabled 不携带业务字段。
type GithubAuthBeginResult struct {
	Status          string `json:"status"`
	DeviceCode      string `json:"deviceCode"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	// Interval 为轮询间隔（秒），GitHub 默认 5。
	Interval int `json:"interval"`
	// ExpiresAt 为设备码过期时间（epoch ms），由 Host 时钟产生。
	ExpiresAt int64   `json:"expiresAt"`
	Message   *string `json:"message"`
}

// Validate 校验发起结果：状态必须在枚举内；ok 要求设备码字段完整；
// error 要求 message 非空；其余状态不强制业务字段。
func (r GithubAuthBeginResult) Validate() error {
	switch r.Status {
	case GithubAuthBeginStatusOK:
		if strings.TrimSpace(r.DeviceCode) == "" {
			return fmt.Errorf("GitHub 授权 ok 结果缺少 deviceCode")
		}
		if strings.TrimSpace(r.UserCode) == "" {
			return fmt.Errorf("GitHub 授权 ok 结果缺少 userCode")
		}
		if strings.TrimSpace(r.VerificationURI) == "" {
			return fmt.Errorf("GitHub 授权 ok 结果缺少 verificationUri")
		}
		if r.Interval <= 0 {
			return fmt.Errorf("GitHub 授权 interval 必须为正数")
		}
		if r.ExpiresAt <= 0 {
			return fmt.Errorf("GitHub 授权 expiresAt 必须为正数")
		}
	case GithubAuthBeginStatusError:
		if r.Message == nil || strings.TrimSpace(*r.Message) == "" {
			return fmt.Errorf("GitHub 授权 error 结果缺少 message")
		}
	case GithubAuthBeginStatusNotConfigured, GithubAuthBeginStatusDeviceFlowDisabled:
		// 这两种状态不携带设备码，不额外校验。
	default:
		return fmt.Errorf("GitHub 授权状态无效: %s", r.Status)
	}
	return nil
}

// GithubAuthPollResult 是轮询一次设备码的结果。
//
// 服务端无状态；success 时 account 可选（token 有效但 GET /user 暂不可达时缺失）。
type GithubAuthPollResult struct {
	Status   string             `json:"status"`
	Interval int                `json:"interval"`
	Account  *GithubAuthAccount `json:"account"`
	Message  *string            `json:"message"`
}

// Validate 校验轮询结果：pending 必须有正 interval 且没有 account；
// success 的 account 可选但非空时须自身合法；denied/expired/device_flow_disabled 不得携带 interval/account；
// error 必须带 message。
func (r GithubAuthPollResult) Validate() error {
	switch r.Status {
	case GithubAuthPollStatusPending:
		if r.Interval <= 0 {
			return fmt.Errorf("GitHub 轮询 pending 结果缺少正 interval")
		}
		if r.Account != nil {
			return fmt.Errorf("GitHub 轮询 pending 结果不得携带 account")
		}
	case GithubAuthPollStatusSuccess:
		if r.Account != nil {
			if err := r.Account.Validate(); err != nil {
				return err
			}
		}
	case GithubAuthPollStatusDenied, GithubAuthPollStatusExpired, GithubAuthPollStatusDeviceFlowDisabled:
		if r.Interval != 0 {
			return fmt.Errorf("GitHub 轮询 %s 结果不得携带 interval", r.Status)
		}
		if r.Account != nil {
			return fmt.Errorf("GitHub 轮询 %s 结果不得携带 account", r.Status)
		}
	case GithubAuthPollStatusError:
		if r.Message == nil || strings.TrimSpace(*r.Message) == "" {
			return fmt.Errorf("GitHub 轮询 error 结果缺少 message")
		}
	default:
		return fmt.Errorf("GitHub 轮询状态无效: %s", r.Status)
	}
	return nil
}

// GithubAuthAccountState 是当前 GitHub 账号连接态。
//
// connected 只表示本机存在凭据，不代表 token 此刻一定可用；
// reauth_required 时必须 connected=false。
type GithubAuthAccountState struct {
	Connected bool    `json:"connected"`
	Login     *string `json:"login"`
	Name      *string `json:"name"`
	AvatarURL *string `json:"avatarUrl"`
	Reason    string  `json:"reason"`
}

// Validate 校验账号态：reason 为空或属于枚举；reauth_required 时不得声称已连接。
func (s GithubAuthAccountState) Validate() error {
	switch s.Reason {
	case "":
		// 未给出原因。
	case GithubAuthReasonReauthRequired:
		if s.Connected {
			return fmt.Errorf("GitHub 账号态 reauth_required 时 connected 必须为 false")
		}
	case GithubAuthReasonUnverified:
		// 凭据在但当前无法验证，仍按已连接展示。
	default:
		return fmt.Errorf("GitHub 账号态 reason 无效: %s", s.Reason)
	}
	return nil
}
