package contracts

// LegacyReport 是对原版根的只读盘点结果；不含任何写入路径。
type LegacyReport struct {
	HomeDir               string           `json:"homeDir"`
	BootstrapSettingsPath string           `json:"bootstrapSettingsPath"`
	DataBaseDir           string           `json:"dataBaseDir"`
	Roots                 []LegacyRootView `json:"roots"`
	Warnings              []string         `json:"warnings"`
}

// LegacyRootView 是单个原版根的盘点视图。
type LegacyRootView struct {
	ID                   string             `json:"id"`
	Path                 string             `json:"path"`
	Exists               bool               `json:"exists"`
	SettingsPresent      bool               `json:"settingsPresent"`
	SettingsModifiedUnix int64              `json:"settingsModifiedUnix,omitempty"`
	TaskIndex            SQLiteInventory    `json:"taskIndex"`
	SessionDB            SQLiteInventory    `json:"sessionDb"`
	Content              []ContentInventory `json:"content"`
}

// SQLiteInventory 由文件头解析得到，不打开数据库连接、不加锁。
type SQLiteInventory struct {
	Path         string `json:"path"`
	Exists       bool   `json:"exists"`
	Size         int64  `json:"size,omitempty"`
	HeaderValid  bool   `json:"headerValid"`
	UserVersion  uint32 `json:"userVersion"`
	VersionKnown bool   `json:"versionKnown"`
}

// ContentInventory 汇总一类可迁移内容的规模。
type ContentInventory struct {
	ArtifactID ArtifactID `json:"artifact"`
	Path       string     `json:"path"`
	Exists     bool       `json:"exists"`
	DirCount   int        `json:"dirCount"`
	FileCount  int        `json:"fileCount"`
	Bytes      int64      `json:"bytes"`
}
