package history

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"

	"backend/internal/store"
)

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("生成测试图片失败: %v", err)
	}
	return buf.Bytes()
}

// TestRecordGenerationSuccess 验证成功记录：落图 + 缩略图 + 入库。
func TestRecordGenerationSuccess(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	img := makeTestJPEG(t, 960, 1440)
	rec := &store.Generation{
		ID: "test-rec-1", RequestID: "req-1", CreatedAt: time.Now().UnixMilli(),
		Principal: "site-user", Model: "gemini", Provider: "gemini",
		GarmentID: "SPR-0001", GarmentSource: "gallery", PersonSource: "portrait:f000",
		Size: "1024x1536", Status: "success",
	}
	RecordGeneration(context.Background(), st, store.DefaultHistorySettings(), rec, base64.StdEncoding.EncodeToString(img), "image/jpeg")
	got, err := st.GetGeneration("test-rec-1")
	if err != nil || got == nil {
		t.Fatalf("记录应已入库: %v", err)
	}
	if got.ResultPath == "" || got.ThumbPath == "" {
		t.Fatalf("成功记录应有图片路径: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(st.HistoryDir(dir), got.ResultPath)); err != nil {
		t.Fatalf("结果文件不存在: %v", err)
	}
	if _, err := os.Stat(filepath.Join(st.HistoryDir(dir), got.ThumbPath)); err != nil {
		t.Fatalf("缩略图不存在: %v", err)
	}
}

// TestRecordGenerationFailed 验证失败记录：只记元数据，不落图。
func TestRecordGenerationFailed(t *testing.T) {
	st, err := store.OpenMemory()
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer st.Close()
	rec := &store.Generation{
		ID: "test-rec-2", RequestID: "req-2", CreatedAt: time.Now().UnixMilli(),
		Principal: "site-user", Model: "gemini", Status: "failed", ErrorCode: "50001",
	}
	RecordGeneration(context.Background(), st, store.DefaultHistorySettings(), rec, "", "")
	got, err := st.GetGeneration("test-rec-2")
	if err != nil || got == nil {
		t.Fatalf("失败记录应已入库: %v", err)
	}
	if got.ErrorCode != "50001" || got.Status != "failed" {
		t.Fatalf("失败记录字段不对: %+v", got)
	}
}

// TestRecordGenerationNilStore 验证无 store 时静默跳过（不 panic、不报错）。
func TestRecordGenerationNilStore(t *testing.T) {
	RecordGeneration(context.Background(), nil, store.DefaultHistorySettings(), &store.Generation{ID: "x"}, "", "")
}

// TestExpiryFor（阶段 3 A19）：expires_at = 创建时间 + 90 天；
// 7 天内过期为 expiring_soon；已过期的不算临近。
func TestExpiryFor(t *testing.T) {
	now := time.Now().UnixMilli()
	day := int64(24 * 60 * 60 * 1000)
	exp, soon := expiryFor(now)
	if exp != now+90*day {
		t.Fatalf("expires_at = %d, want %d", exp, now+90*day)
	}
	if soon {
		t.Fatal("fresh record must not be expiring_soon")
	}
	if _, soon := expiryFor(now - 85*day); !soon {
		t.Fatal("record expiring in 5 days must be expiring_soon")
	}
	if _, soon := expiryFor(now - 100*day); soon {
		t.Fatal("expired record must not be expiring_soon")
	}
	item := toItem(&store.Generation{ID: "exp-1", CreatedAt: now, Model: "gemini", Status: "success"})
	if item.ExpiresAt != now+90*day || item.ExpiringSoon {
		t.Fatalf("toItem expiry = (%d, %v)", item.ExpiresAt, item.ExpiringSoon)
	}
}

// TestCollectExportRecords（阶段 3 A19）：导出清单含全部记录的元数据
// 与结果图相对路径，不含图片内容。
func TestCollectExportRecords(t *testing.T) {
	st, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UnixMilli()
	for _, rec := range []*store.Generation{
		{ID: "ex-1", CreatedAt: now, Principal: "site-user", Model: "gemini", Status: "success", ResultPath: "2026-12/ex-1.jpg"},
		{ID: "ex-2", CreatedAt: now, Principal: "site-user", Model: "doubao", Status: "failed", ErrorCode: "50001"},
		{ID: "ex-3", CreatedAt: now, Principal: "site-user", Model: "gemini", Status: "cancelled"},
	} {
		if err := st.InsertGeneration(rec); err != nil {
			t.Fatal(err)
		}
	}
	recs, err := collectExportRecords(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("got %d records, want 3", len(recs))
	}
	byID := map[string]bool{}
	for _, r := range recs {
		byID[r.ID] = true
		if r.ExpiresAt <= r.CreatedAt {
			t.Fatalf("record %s has no expires_at", r.ID)
		}
	}
	if !byID["ex-1"] || !byID["ex-2"] || !byID["ex-3"] {
		t.Fatalf("missing records: %+v", byID)
	}
	// 空库返回 0 条。
	empty, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer empty.Close()
	recs, err = collectExportRecords(empty)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 0 {
		t.Fatalf("empty store: got %d records", len(recs))
	}
}
