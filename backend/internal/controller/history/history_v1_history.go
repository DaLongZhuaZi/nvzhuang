package history

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "backend/api/history/v1"
	"backend/internal/logic/tryon"
	"backend/internal/middleware"
	"backend/internal/security"
	"backend/internal/store"
)

// List 历史列表（倒序分页），附总数与磁盘用量。
func (c *ControllerV1) List(ctx context.Context, req *v1.HistoryListReq) (res *v1.HistoryListRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	st := historyStore()
	if st == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	items, err := st.ListGenerations(limit, req.Before)
	if err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	total, _ := st.CountGenerations()
	used, _ := st.HistoryDiskUsage(historyDir(st))
	hs := Settings()
	out := make([]*v1.HistoryItem, 0, len(items))
	for _, g := range items {
		out = append(out, toItem(g))
	}
	return &v1.HistoryListRes{
		Items:     out,
		Total:     total,
		UsedBytes: used,
		MaxBytes:  hs.MaxDiskBytes,
	}, nil
}

// Image 取一条历史的结果图（thumb=1 时取缩略图）。
// 直接写文件字节流：MiddlewareHandlerResponse 见到已写内容会跳过 JSON 信封。
func (c *ControllerV1) Image(ctx context.Context, req *v1.HistoryImageReq) (res *v1.HistoryImageRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	st := historyStore()
	if st == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	g, err := st.GetGeneration(req.ID)
	if err != nil || g == nil {
		r.Response.WriteHeader(404)
		r.Response.Write([]byte("history record not found"))
		return nil, nil
	}
	rel := g.ResultPath
	if req.Thumb && g.ThumbPath != "" {
		rel = g.ThumbPath
	}
	if rel == "" {
		r.Response.WriteHeader(404)
		r.Response.Write([]byte("history image not found"))
		return nil, nil
	}
	abs, err := safeHistoryFile(historyDir(st), rel)
	if err != nil {
		r.Response.WriteHeader(404)
		r.Response.Write([]byte("history image not found"))
		return nil, nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		r.Response.WriteHeader(404)
		r.Response.Write([]byte("history image not found"))
		return nil, nil
	}
	r.Response.Header().Set("Content-Type", contentTypeForImage(abs))
	r.Response.Header().Set("Cache-Control", "private, max-age=86400")
	r.Response.Write(data)
	return nil, nil
}

// Export 导出全部历史记录为 JSON 清单（阶段 3 A19）：
// 含 id/created_at/model/provider/size/status/error_code 与结果图相对路径，
// 不含图片 base64。清理逻辑本身不动（仍按 200 条/90 天/2GB 上限）。
func (c *ControllerV1) Export(ctx context.Context, req *v1.HistoryExportReq) (res *v1.HistoryExportRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	if req.Format != "" && req.Format != "json" {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40002, "EXPORT_FORMAT_UNSUPPORTED", "仅支持 format=json"))
		return nil, nil
	}
	st := historyStore()
	if st == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	records, err := collectExportRecords(st)
	if err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if records == nil {
		records = []*v1.HistoryExportItem{}
	}
	return &v1.HistoryExportRes{
		ExportedAt: time.Now().UnixMilli(),
		Count:      len(records),
		Records:    records,
	}, nil
}

// Delete 删一条历史记录（含文件）；不存在时返回 deleted=false，不报错。
func (c *ControllerV1) Delete(ctx context.Context, req *v1.HistoryDeleteReq) (res *v1.HistoryDeleteRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	st := historyStore()
	if st == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	g, err := st.GetGeneration(req.ID)
	if err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if g == nil {
		return &v1.HistoryDeleteRes{Deleted: false}, nil
	}
	if err := st.DeleteGeneration(req.ID); err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	return &v1.HistoryDeleteRes{Deleted: true}, nil
}

// Clear 清空全部历史（含文件）。
func (c *ControllerV1) Clear(ctx context.Context, req *v1.HistoryClearReq) (res *v1.HistoryClearRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	st := historyStore()
	if st == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if err := st.ClearGenerations(); err != nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	return &v1.HistoryClearRes{Cleared: true}, nil
}

// Import 一次性导入浏览器旧历史：每条含 created_at、model、garment_id、
// image_b64、mime。单次上限 50 条 / 100MB；失败的单条跳过并计入 skipped。
// 上传的人像与服装原图不导入（设计稿默认：历史只存结果图）。
func (c *ControllerV1) Import(ctx context.Context, req *v1.HistoryImportReq) (res *v1.HistoryImportRes, err error) {
	r := ghttp.RequestFromCtx(ctx)
	st := historyStore()
	if st == nil {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	dir := historyDir(st)
	if dir == "" {
		middleware.WriteAPIError(r, security.ErrProviderError)
		return nil, nil
	}
	if len(req.Records) > 50 {
		middleware.WriteAPIError(r, security.NewAPIError(400, 40001, "IMPORT_TOO_LARGE", "单次导入上限 50 条"))
		return nil, nil
	}
	principal := r.GetCtxVar(middleware.CtxPrincipalID).String()
	if principal == "" {
		principal = "anonymous"
	}
	imported, skipped := 0, 0
	var totalBytes int64
	for _, item := range req.Records {
		if item == nil || item.ImageB64 == "" || item.CreatedAt <= 0 {
			skipped++
			continue
		}
		raw, err := decodeImageB64(item.ImageB64)
		if err != nil || len(raw) == 0 {
			skipped++
			continue
		}
		totalBytes += int64(len(raw))
		if totalBytes > 100*1024*1024 {
			skipped++
			continue
		}
		mime, err := tryon.DetectGeneratedImageMIME(item.ImageB64)
		if err != nil {
			mime = item.MIME
		}
		// 客户端提供的 ID 仅在安全字符集内才采用（它同时是落盘文件名）；
		// 已存在的 ID 直接跳过——迁移横幅重复点也不会产生重复记录。
		id := safeImportID(item.ID)
		if id == "" {
			id = store.NewGenerationID()
		} else if existing, _ := st.GetGeneration(id); existing != nil {
			skipped++
			continue
		}
		resultPath, thumbPath, err := store.WriteResultImage(dir, id, raw, mime)
		if err != nil {
			skipped++
			continue
		}
		rec := &store.Generation{
			ID:            id,
			CreatedAt:     item.CreatedAt,
			Principal:     principal,
			Model:         strings.TrimSpace(item.Model),
			GarmentID:     strings.TrimSpace(item.GarmentID),
			GarmentSource: "import",
			PersonSource:  "import",
			Status:        "success",
			ResultPath:    resultPath,
			ThumbPath:     thumbPath,
		}
		if err := st.InsertGeneration(rec); err != nil {
			skipped++
			continue
		}
		imported++
	}
	_ = st.PruneHistory(dir, Settings())
	return &v1.HistoryImportRes{Imported: imported, Skipped: skipped}, nil
}
