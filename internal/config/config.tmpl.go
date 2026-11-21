// Package config 是唯一读取外部输入（env / 平台目录）的地方。
// 其他包一律接参数，不自个儿去 os.Getenv 或 xdg。
package config

import (
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

// AppID 决定数据目录名。模板复用时这一处要和 go.mod module 一起改（见 README）。
const AppID = "{{.BinaryName}}"

// UpdateConfig 是更新渠道的外部输入。全部来自环境变量：构建/安装时注入，
// 不写 SQLite、不进导出字段，也不被任何 Wails 绑定方法返回。
// 渠道为空表示该功能未配置，应用照常离线运行。
type UpdateConfig struct {
	PolicyURL     string // 策略 JSON（GitHub Pages / 自有服务器）
	Repository    string // "owner/repo"，GitHub Releases provider
	ManifestURL   string // Wails Update Manifest URL，endpoint provider
	Token         string // GitHub PAT / 更新服务器 Authorization
	PublicKey     string // base64 编码的验签公钥，留空则只做摘要校验
	ChecksumAsset string // Releases 里的 SHA256SUMS 同名资产
}

type Config struct {
	DataDir string
	DBPath  string
	// AIAPIKey 只来自环境变量，永不写进 SQLite。
	AIAPIKey string
	Update   UpdateConfig
}

func Load() (Config, error) {
	dir := filepath.Join(xdg.DataHome, AppID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Config{}, err
	}
	checksum := os.Getenv("WAILS_UPDATE_CHECKSUM")
	if checksum == "" {
		checksum = "SHA256SUMS"
	}
	return Config{
		DataDir:  dir,
		DBPath:   filepath.Join(dir, "app.db"),
		AIAPIKey: os.Getenv("WAILS_AI_API_KEY"),
		Update: UpdateConfig{
			PolicyURL:     os.Getenv("WAILS_UPDATE_POLICY_URL"),
			Repository:    os.Getenv("WAILS_UPDATE_REPO"),
			ManifestURL:   os.Getenv("WAILS_UPDATE_MANIFEST_URL"),
			Token:         os.Getenv("WAILS_UPDATE_TOKEN"),
			PublicKey:     os.Getenv("WAILS_UPDATE_PUBLIC_KEY"),
			ChecksumAsset: checksum,
		},
	}, nil
}
