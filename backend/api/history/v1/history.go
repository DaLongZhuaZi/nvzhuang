package v1

import "github.com/gogf/gf/v2/frame/g"

// HistoryItem 是返回给前端的一条历史记录：元数据 + 图片 URL（不含 base64）。
type HistoryItem struct {
	ID            string `json:"id"`
	RequestID     string `json:"request_id"`
	CreatedAt     int64  `json:"created_at"`
	Model         string `json:"model"`
	Provider      string `json:"provider"`
	GarmentID     string `json:"garment_id"`
	GarmentSource string `json:"garment_source"`
	PersonSource  string `json:"person_source"`
	Size          string `json:"size"`
	Status        string `json:"status"`
	ErrorCode     string `json:"error_code"`
	DurationMs    int64  `json:"duration_ms"`
	// 结果图与缩略图的服务端地址（须会话才能打开）。
	ImageURL string `json:"image_url"`
	ThumbURL string `json:"thumb_url"`
	// 过期信息（阶段 3 A19）：expires_at 是创建时间 + 保留天数（默认 90 天）；
	// expiring_soon 表示 7 天内过期。清理逻辑本身不动（仍按 200 条/90 天/2GB 上限）。
	ExpiresAt    int64 `json:"expires_at"`
	ExpiringSoon bool  `json:"expiring_soon"`
}

// HistoryListReq 历史列表（倒序分页；before 是上一页最后一条的 id）。
type HistoryListReq struct {
	g.Meta `path:"/api/v1/history" method:"get" tags:"历史" summary:"历史列表（倒序分页）"`
	Limit  int    `json:"limit" d:"50" dc:"每页条数（1-100，默认 50）"`
	Before string `json:"before" dc:"上一页最后一条的 id（第一页为空）"`
}

// HistoryListRes 历史列表。
type HistoryListRes struct {
	Items      []*HistoryItem `json:"items"`
	Total      int            `json:"total"`
	UsedBytes  int64          `json:"used_bytes"`
	MaxBytes   int64          `json:"max_bytes"`
}

// HistoryImageReq 取一条历史的结果图（thumb=1 时取缩略图）。
// 直接写文件字节流，不走 GoFrame 的 JSON 信封。
type HistoryImageReq struct {
	g.Meta `path:"/api/v1/history/:id/image" method:"get" tags:"历史" summary:"取一条历史的结果图"`
	ID     string `json:"id" v:"required" dc:"历史记录 id"`
	Thumb  bool   `json:"thumb" dc:"为 true 时返回缩略图"`
}

// HistoryImageRes 图片直接写响应体，本结构只占位（不序列化）。
type HistoryImageRes struct{}

// HistoryDeleteReq 删一条历史记录（含文件）。
type HistoryDeleteReq struct {
	g.Meta `path:"/api/v1/history/:id" method:"delete" tags:"历史" summary:"删一条历史记录"`
	ID     string `json:"id" v:"required" dc:"历史记录 id"`
}

// HistoryDeleteRes 删除结果。
type HistoryDeleteRes struct {
	Deleted bool `json:"deleted"`
}

// HistoryClearReq 清空全部历史（含文件）。
type HistoryClearReq struct {
	g.Meta `path:"/api/v1/history" method:"delete" tags:"历史" summary:"清空全部历史"`
}

// HistoryClearRes 清空结果。
type HistoryClearRes struct {
	Cleared bool `json:"cleared"`
}

// HistoryExportItem 是导出清单里的一条记录（阶段 3 A19）：
// 只有元数据与结果图相对路径，不含图片 base64，以免导出过大。
type HistoryExportItem struct {
	ID           string `json:"id"`
	CreatedAt    int64  `json:"created_at"`
	Model        string `json:"model"`
	Provider     string `json:"provider"`
	Size         string `json:"size"`
	Status       string `json:"status"`
	ErrorCode    string `json:"error_code"`
	ResultPath   string `json:"result_path"`
	ExpiresAt    int64  `json:"expires_at"`
	ExpiringSoon bool   `json:"expiring_soon"`
}

// HistoryExportReq 导出全部历史记录为 JSON 清单（阶段 3 A19）。
type HistoryExportReq struct {
	g.Meta `path:"/api/v1/history/export" method:"get" tags:"历史" summary:"导出全部历史记录（JSON 清单）"`
	Format string `json:"format" dc:"导出格式，仅支持 json（缺省即 json）"`
}

// HistoryExportRes 导出结果。
type HistoryExportRes struct {
	ExportedAt int64                `json:"exported_at"`
	Count      int                  `json:"count"`
	Records    []*HistoryExportItem `json:"records"`
}

// HistoryImportItem 是浏览器旧 IndexedDB 里的一条记录（一次性导入用）。
type HistoryImportItem struct {
	ID        string `json:"id" dc:"客户端记录 ID（可选；提供时用于去重，重复导入会跳过）"`
	CreatedAt int64  `json:"created_at" v:"required" dc:"生成时间（毫秒）"`
	Model     string `json:"model" dc:"模型别名"`
	GarmentID string `json:"garment_id" dc:"服装图库 ID"`
	ImageB64  string `json:"image_b64" v:"required" dc:"结果图 base64"`
	MIME      string `json:"mime" dc:"结果图 MIME（image/jpeg/png/webp）"`
}

// HistoryImportReq 一次性导入浏览器旧历史（单次上限 50 条 / 100MB）。
type HistoryImportReq struct {
	g.Meta  `path:"/api/v1/history/import" method:"post" tags:"历史" summary:"一次性导入浏览器旧历史"`
	Records []*HistoryImportItem `json:"records" v:"required" dc:"旧历史记录列表"`
}

// HistoryImportRes 导入结果。
type HistoryImportRes struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}
