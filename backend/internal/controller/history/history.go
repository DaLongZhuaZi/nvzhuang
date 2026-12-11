package history

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "backend/api/history/v1"
	"backend/internal/security"
	"backend/internal/store"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 {
	return &ControllerV1{}
}

// historyStore 取服务端 store；测试用的 fallback Service 没有 store，返回 nil。
func historyStore() *store.Store {
	svc := security.GetService()
	if svc == nil {
		return nil
	}
	return svc.Store
}

// Settings 取保留策略；未初始化时用设计稿默认值。
// 导出给 tryon 控制器用（记录历史时传保留策略）。
func Settings() store.HistorySettings {
	svc := security.GetService()
	if svc == nil {
		return store.DefaultHistorySettings()
	}
	hs := svc.HistorySettings
	if hs.MaxItems <= 0 && hs.RetentionDays <= 0 && hs.MaxDiskBytes <= 0 {
		return store.DefaultHistorySettings()
	}
	return hs
}

// historyDir 取历史图片根目录；内存库（测试）返回 ""，表示不落盘。
func historyDir(st *store.Store) string {
	if st == nil || st.DataDir() == "" {
		return ""
	}
	return st.HistoryDir(st.DataDir())
}

// toItem 把库里的记录转成前端用的条目（含图片 URL，不含 base64）。
func toItem(g *store.Generation) *v1.HistoryItem {
	expiresAt, expiringSoon := expiryFor(g.CreatedAt)
	item := &v1.HistoryItem{
		ID:            g.ID,
		RequestID:     g.RequestID,
		CreatedAt:     g.CreatedAt,
		Model:         g.Model,
		Provider:      g.Provider,
		GarmentID:     g.GarmentID,
		GarmentSource: g.GarmentSource,
		PersonSource:  g.PersonSource,
		Size:          g.Size,
		Status:        g.Status,
		ErrorCode:     g.ErrorCode,
		DurationMs:    g.DurationMs,
		ExpiresAt:     expiresAt,
		ExpiringSoon:  expiringSoon,
	}
	if g.ResultPath != "" {
		item.ImageURL = "/api/v1/history/" + g.ID + "/image"
	}
	if g.ThumbPath != "" {
		item.ThumbURL = "/api/v1/history/" + g.ID + "/image?thumb=1"
	}
	return item
}

// expiryFor 按保留策略算一条记录的过期时间（阶段 3 A19）：
// expires_at = 创建时间 + 保留天数（默认 90 天）；expiring_soon 表示
// 7 天内过期（已过期的不算“即将过期”，只算已过期）。
func expiryFor(createdAt int64) (expiresAt int64, expiringSoon bool) {
	days := Settings().RetentionDays
	if days <= 0 {
		days = 90
	}
	expiresAt = createdAt + int64(days)*24*60*60*1000
	now := time.Now().UnixMilli()
	expiringSoon = now < expiresAt && expiresAt-now <= 7*24*60*60*1000
	return expiresAt, expiringSoon
}

// toExportItem 把库里的记录转成导出清单条目（阶段 3 A19）：
// 只有元数据与结果图相对路径，不含图片 base64。
func toExportItem(g *store.Generation) *v1.HistoryExportItem {
	expiresAt, expiringSoon := expiryFor(g.CreatedAt)
	return &v1.HistoryExportItem{
		ID:           g.ID,
		CreatedAt:    g.CreatedAt,
		Model:        g.Model,
		Provider:     g.Provider,
		Size:         g.Size,
		Status:       g.Status,
		ErrorCode:    g.ErrorCode,
		ResultPath:   g.ResultPath,
		ExpiresAt:    expiresAt,
		ExpiringSoon: expiringSoon,
	}
}

// collectExportRecords 分页取全部历史记录（阶段 3 A19）：
// 保留策略上限 200 条，分页循环可覆盖全部；顺序与列表一致（倒序）。
func collectExportRecords(st *store.Store) ([]*v1.HistoryExportItem, error) {
	var out []*v1.HistoryExportItem
	var before string
	for {
		page, err := st.ListGenerations(100, before)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		for _, g := range page {
			out = append(out, toExportItem(g))
		}
		before = page[len(page)-1].ID
		if len(page) < 100 {
			break
		}
	}
	return out, nil
}

// safeHistoryFile 把库里存的相对路径解析成 historyDir 下的绝对路径，
// 拒绝任何跳出 historyDir 的路径（防路径穿越：路径只由服务端写库，
// 但导入与旧数据仍可能带异常值，这里是最后一道防线）。
func safeHistoryFile(dir, rel string) (string, error) {
	if dir == "" || rel == "" {
		return "", fmt.Errorf("路径为空")
	}
	clean := filepath.Clean(filepath.Join(dir, rel))
	if clean != dir && !strings.HasPrefix(clean, dir+string(os.PathSeparator)) {
		return "", fmt.Errorf("非法路径")
	}
	return clean, nil
}

// contentTypeForImage 按扩展名返回图片 Content-Type（只认三种服务端会写的文件）。
func contentTypeForImage(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

// RecordGeneration 把一次换装尝试记进历史：成功时 imgB64 非空则落图，
// 失败时只记元数据。任何一步失败只记一条脱敏日志，绝不影响本次换装响应。
// 调用方（tryon 控制器）在生成成功/模型调用失败后调它；
// 校验/限流等未到达模型调用的拒绝不记（它们由阶段 3 的请求日志覆盖）。
func RecordGeneration(ctx context.Context, st *store.Store, hs store.HistorySettings, rec *store.Generation, imgB64, mime string) {
	if st == nil {
		return
	}
	dir := historyDir(st)
	if dir == "" {
		// 内存库（测试）不落盘：只记元数据行，不写文件。
		rec.ResultPath = ""
		rec.ThumbPath = ""
		if err := st.InsertGeneration(rec); err != nil {
			g.Log().Warningf(ctx, "写入历史记录失败: %v", err)
		}
		return
	}
	if imgB64 != "" {
		raw, err := decodeImageB64(imgB64)
		if err != nil {
			g.Log().Warningf(ctx, "历史结果图解码失败 request_id=%s: %v", rec.RequestID, err)
		} else {
			resultPath, thumbPath, err := store.WriteResultImage(dir, rec.ID, raw, mime)
			if err != nil {
				g.Log().Warningf(ctx, "历史结果图落盘失败 request_id=%s: %v", rec.RequestID, err)
			} else {
				rec.ResultPath = resultPath
				rec.ThumbPath = thumbPath
			}
		}
	}
	if err := st.InsertGeneration(rec); err != nil {
		g.Log().Warningf(ctx, "写入历史记录失败: %v", err)
		return
	}
	if err := st.PruneHistory(dir, hs); err != nil {
		g.Log().Warningf(ctx, "历史保留清理失败: %v", err)
	}
}

// safeImportID 校验客户端提供的导入 ID：仅允许安全字符集（它同时是落盘文件名）。
// 空或含非法字符、超长时返回 ""，调用方改用新生成的 ID。
func safeImportID(id string) string {
	if len(id) == 0 || len(id) > 128 {
		return ""
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return ""
		}
	}
	return id
}

// decodeImageB64 解结果图 base64（允许带 data: 前缀与空白）。
func decodeImageB64(value string) ([]byte, error) {
	s := strings.TrimSpace(value)
	if i := strings.Index(s, ","); strings.HasPrefix(s, "data:") && i >= 0 {
		s = s[i+1:]
	}
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, s)
	return base64.StdEncoding.DecodeString(s)
}
