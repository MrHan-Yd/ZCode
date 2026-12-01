package ports

// WindowSurface 是 app 层驱动主窗口所需的最小能力；实现由平台层提供。
type WindowSurface interface {
	Show()
	Hide()
	Focus()
	IsVisible() bool
	Close()
	IsFullScreen() bool
	SetFullScreen(fullScreen bool)
}
