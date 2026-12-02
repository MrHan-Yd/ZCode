package ports

import (
	"context"

	"zcode-native/internal/contracts"
)

// FileBrowserSource 是 ND21 文件浏览的数据面。
//
// 目录、文本与搜索都以 Host 侧 file 服务为准；原生只做缓存、投影与失效。
type FileBrowserSource interface {
	// ReadDir 读取一个目录；includeHidden 为 true 时包含点文件。
	ReadDir(ctx context.Context, path string, includeHidden bool) ([]contracts.FileNode, error)
	// StatFile 返回路径类型与大小。
	StatFile(ctx context.Context, path string) (contracts.FileStat, error)
	// ReadTextFile 读取一段文本；length<=0 时由实现使用默认上限。
	ReadTextFile(ctx context.Context, path string, offset, length int) (contracts.FileTextSlice, error)
	// ReadMediaPreview 读取图片预览字节；maxBytes<=0 时由 Host 使用默认上限。
	ReadMediaPreview(ctx context.Context, path string, maxBytes int) (contracts.FileMediaPreview, error)
	// SearchWorkspaceFiles 在当前 workspace 内做有界文件匹配。
	SearchWorkspaceFiles(ctx context.Context, rootPath, workspaceIdentity, query string, limit int) ([]contracts.FileEntry, error)
}

// FileTreeWatcher 是目录级变更通知端口；事件只用于失效，不承载文件事实。
type FileTreeWatcher interface {
	// Watch 开始监听一个目录，返回 watcher id。
	Watch(ctx context.Context, path string, recursive bool) (string, error)
	// Unwatch 停止监听并释放资源。
	Unwatch(ctx context.Context, id string) error
	// WatchEvents 订阅 watcher 的变更事件。
	WatchEvents(ctx context.Context, id string) (EventStream, error)
}

// FileOpener 是外部编辑器与文件管理器的平台端口。
type FileOpener interface {
	// InstalledEditors 返回当前系统可用的编辑器/文件管理器。
	InstalledEditors(ctx context.Context) ([]contracts.EditorInfo, error)
	// OpenInEditor 用指定编辑器打开路径。
	OpenInEditor(ctx context.Context, editorID, path string) error
	// RevealInFileSystem 在系统文件管理器中定位或打开路径。
	RevealInFileSystem(ctx context.Context, path string) error
}
