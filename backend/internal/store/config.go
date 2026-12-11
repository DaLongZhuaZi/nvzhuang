package store

import (
	"database/sql"
	"encoding/json"
	"time"
)

// UserConfig 是服务端存的换装配置（单行，id=1）。
// 注意：backendUrl 与 backendToken 不进这张表——后端地址就是同源，
// Token 只存在服务端环境变量，浏览器永远拿不到。
type UserConfig struct {
	// Model 是服务端预设模型别名（前端下拉框的值，如 gemini）。
	Model string `json:"model"`
	// UseCustom 为 true 时换装用下面的个人模型配置。
	UseCustom bool `json:"useCustom"`
	// Provider 是个人模型协议：gemini / openai / doubao / comfyui。
	Provider string `json:"provider"`
	// BaseURL 是个人模型 Base URL。
	BaseURL string `json:"baseUrl"`
	// ModelName 是个人模型在服务商侧的真实模型名。
	ModelName string `json:"modelName"`
	// Theme 是界面主题 light/dark；Lang 是界面语言 zh/en；Compress 是生成前是否压缩图片。
	Theme    string `json:"theme"`
	Lang     string `json:"lang"`
	Compress bool   `json:"compress"`
}

// DefaultUserConfig 与前端 SETTINGS_DEFAULTS 对齐的服务端默认值。
func DefaultUserConfig() *UserConfig {
	return &UserConfig{
		Model:    "gemini",
		UseCustom: false,
		Provider: "gemini",
		BaseURL:  "https://generativelanguage.googleapis.com/v1beta",
		ModelName: "gemini-3.1-flash-image",
		Theme:    "light",
		Lang:     "zh",
		Compress: true,
	}
}

const userConfigRowID = 1

// GetUserConfig 读服务端配置；从未写过时返回默认值（不报错）。
func (s *Store) GetUserConfig() (*UserConfig, error) {
	var raw string
	err := s.db.QueryRow("SELECT data FROM user_config WHERE id = ?", userConfigRowID).Scan(&raw)
	if err == sql.ErrNoRows {
		return DefaultUserConfig(), nil
	}
	if err != nil {
		return nil, err
	}
	cfg := DefaultUserConfig()
	if err := json.Unmarshal([]byte(raw), cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// PutUserConfig 整份替换服务端配置（不含个人 API Key，Key 走 SetAPIKey）。
func (s *Store) PutUserConfig(cfg *UserConfig) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO user_config(id, data, updated_at) VALUES(?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`,
		userConfigRowID, string(raw), time.Now().UnixMilli(),
	)
	return err
}

// apiKeyMeta 是 user_config 表之外的个人 Key 存储：
// 加密后的 Key 存在 meta 表（k = personal_api_key_enc，base64），
// 明文 Key 永不落盘、永不进日志。
const (
	metaAPIKeyEnc = "personal_api_key_enc"
	metaAPIKeySalt = "personal_api_key_salt"
)

// GetAPIKeyEnc 返回加密后的个人模型 Key（base64 字符串）；未设置返回 ""。
func (s *Store) GetAPIKeyEnc() (string, error) {
	return s.MetaGet(metaAPIKeyEnc)
}

// SetAPIKeyEnc 保存加密后的个人模型 Key（base64 字符串）；传 "" 表示清除。
func (s *Store) SetAPIKeyEnc(enc string) error {
	if enc == "" {
		_, err := s.db.Exec("DELETE FROM meta WHERE k = ?", metaAPIKeyEnc)
		return err
	}
	return s.MetaSet(metaAPIKeyEnc, enc)
}

// GetAPIKeySalt 返回个人 Key 加密用的盐（base64）；不存在返回 ""。
func (s *Store) GetAPIKeySalt() (string, error) {
	return s.MetaGet(metaAPIKeySalt)
}

// SetAPIKeySalt 保存个人 Key 加密用的盐（base64）。
func (s *Store) SetAPIKeySalt(salt string) error {
	return s.MetaSet(metaAPIKeySalt, salt)
}

// APIKeyLast4 供前端“已设置 ••••后 4 位”显示用：解密后取末 4 位。
// 调用方负责解密；这里只做纯函数，方便测试。
func APIKeyLast4(plain string) string {
	if len(plain) <= 4 {
		return "****"
	}
	return plain[len(plain)-4:]
}
