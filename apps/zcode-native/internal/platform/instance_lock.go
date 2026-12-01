package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"zcode-native/internal/contracts"
)

// ErrInstanceLocked 表示同一身份已有存活实例持有锁。
var ErrInstanceLocked = errors.New("原生实例已在运行")

// LockHolder 记录锁持有者，用于诊断、陈旧锁判定与第二实例参数转发。
type LockHolder struct {
	AppID     string    `json:"appId"`
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"startedAt"`
	// RelayAddress/RelayToken 由首个实例在获取锁前发布，供后启动实例转发命令行。
	RelayAddress string `json:"relayAddress,omitempty"`
	RelayToken   string `json:"relayToken,omitempty"`
}

// InstanceLock 是已获取的独占锁句柄。
type InstanceLock struct {
	path   string
	holder LockHolder
}

// InstanceGuard 按根布局获取与释放原生单实例锁。
type InstanceGuard struct {
	Path   string
	Holder LockHolder
	lock   *InstanceLock
}

// NewInstanceGuard 返回使用当前进程 PID 的锁守卫。
// classic 版使用 Electron 自己的 SingletonLock，路径与命名均不同，不会互相阻塞。
func NewInstanceGuard(layout contracts.RootPaths) *InstanceGuard {
	return &InstanceGuard{
		Path: layout.InstanceLockFile(),
		Holder: LockHolder{
			AppID:     layout.Identity.AppID,
			PID:       os.Getpid(),
			StartedAt: time.Now().UTC(),
		},
	}
}

// SetRelay 发布中继地址与令牌；必须在 Acquire 之前调用。
func (g *InstanceGuard) SetRelay(address, token string) {
	g.Holder.RelayAddress = address
	g.Holder.RelayToken = token
}

// Acquire 实现 ports.InstanceGuard。
func (g *InstanceGuard) Acquire() error {
	if g.lock != nil {
		return nil
	}
	lock, err := AcquireInstanceLock(g.Path, g.Holder)
	if err != nil {
		return err
	}
	g.lock = lock
	return nil
}

// Release 实现 ports.InstanceGuard；锁被他人接管时不误删。
func (g *InstanceGuard) Release() error {
	if g.lock == nil {
		return nil
	}
	err := g.lock.Release()
	g.lock = nil
	return err
}

// AcquireInstanceLock 以原子发布方式获取锁；允许清理进程已退出的陈旧锁。
// 锁内容先写入同目录临时文件再 link 到目标，读者不会看到写了一半的持有者信息。
func AcquireInstanceLock(path string, holder LockHolder) (*InstanceLock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("创建锁目录失败: %w", err)
	}
	data, err := json.Marshal(holder)
	if err != nil {
		return nil, fmt.Errorf("序列化锁持有者失败: %w", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		created, publishErr := publishLockFile(path, append(data, '\n'))
		if publishErr != nil {
			return nil, fmt.Errorf("获取实例锁失败: %w", publishErr)
		}
		if created {
			return &InstanceLock{path: path, holder: holder}, nil
		}
		existing, readErr := readLockHolder(path)
		if readErr != nil {
			// 损坏的锁来自外部编辑或旧版本崩溃，按陈旧锁处理。
			if rmErr := os.Remove(path); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				return nil, fmt.Errorf("清理损坏实例锁失败: %w", rmErr)
			}
			continue
		}
		if processAlive(existing.PID) {
			return nil, fmt.Errorf("%w: pid %d, app %s", ErrInstanceLocked, existing.PID, existing.AppID)
		}
		if rmErr := os.Remove(path); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("清理陈旧实例锁失败: %w", rmErr)
		}
	}
	return nil, ErrInstanceLocked
}

// publishLockFile 返回 true 表示成功把锁发布到目标路径；目标已存在返回 false。
func publishLockFile(path string, data []byte) (bool, error) {
	temp, err := os.CreateTemp(filepath.Dir(path), ".instance-lock-*")
	if err != nil {
		return false, err
	}
	tempName := temp.Name()
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		os.Remove(tempName)
		return false, err
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return false, err
	}
	linkErr := os.Link(tempName, path)
	os.Remove(tempName)
	if linkErr == nil {
		return true, nil
	}
	if _, statErr := os.Lstat(path); statErr == nil {
		return false, nil
	}
	return false, linkErr
}

// Release 删除自己持有的锁；若锁已被其他进程接管则不删除。
func (l *InstanceLock) Release() error {
	current, err := readLockHolder(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取实例锁失败: %w", err)
	}
	if current.PID != l.holder.PID || current.AppID != l.holder.AppID {
		return fmt.Errorf("实例锁已被其他进程接管，跳过释放")
	}
	if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("释放实例锁失败: %w", err)
	}
	return nil
}

func readLockHolder(path string) (LockHolder, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return LockHolder{}, err
	}
	var holder LockHolder
	if err := json.Unmarshal(data, &holder); err != nil {
		return LockHolder{}, err
	}
	if holder.PID <= 0 {
		return LockHolder{}, fmt.Errorf("实例锁缺少有效 PID")
	}
	return holder, nil
}
