package v1

import "github.com/gogf/gf/v2/frame/g"

// ConfigAPIKey 脱敏后的个人模型 Key 状态：只告诉前端“有没有”与末 4 位，永不回显全文。
type ConfigAPIKey struct {
	Set   bool   `json:"set"`
	Last4 string `json:"last4,omitempty"`
}

// ConfigRes 服务端配置（唯一事实来源）。
type ConfigRes struct {
	Model     string       `json:"model"`
	UseCustom bool         `json:"useCustom"`
	Provider  string       `json:"provider"`
	BaseURL   string       `json:"baseUrl"`
	ModelName string       `json:"modelName"`
	Theme     string       `json:"theme"`
	Lang      string       `json:"lang"`
	Compress  bool         `json:"compress"`
	APIKey    ConfigAPIKey `json:"apiKey"`
}

// GetConfigReq 读服务端配置（须登录）。
type GetConfigReq struct {
	g.Meta `path:"/api/v1/config" method:"get" tags:"配置" summary:"读服务端配置"`
}

// PutConfigReq 整份替换服务端配置。
// apiKey 只有传了非空新值时才更新（传 "" 或不传表示保持不变）；
// 要清除 Key 请调 DELETE /api/v1/config/api-key。
type PutConfigReq struct {
	g.Meta    `path:"/api/v1/config" method:"put" tags:"配置" summary:"保存服务端配置"`
	Model     string `json:"model"`
	UseCustom bool   `json:"useCustom"`
	Provider  string `json:"provider"`
	BaseURL   string `json:"baseUrl"`
	ModelName string `json:"modelName"`
	Theme     string `json:"theme"`
	Lang      string `json:"lang"`
	Compress  bool   `json:"compress"`
	APIKey    string `json:"apiKey"`
}

// DeleteAPIKeyReq 清除已存的个人模型 Key。
type DeleteAPIKeyReq struct {
	g.Meta `path:"/api/v1/config/api-key" method:"delete" tags:"配置" summary:"清除个人模型 Key"`
}

// DeleteAPIKeyRes 清除结果。
type DeleteAPIKeyRes struct {
	Cleared bool `json:"cleared"`
}

// ImportConfigReq 一次性导入浏览器 localStorage 里的旧设置。
// 只接受旧 SETTINGS_DEFAULTS 的字段；backendUrl/backendToken 会被忽略。
type ImportConfigReq struct {
	g.Meta   `path:"/api/v1/config/import" method:"post" tags:"配置" summary:"导入浏览器旧设置"`
	Settings map[string]any `json:"settings"`
}

// ImportConfigRes 导入结果。
type ImportConfigRes struct {
	Imported bool `json:"imported"`
}
