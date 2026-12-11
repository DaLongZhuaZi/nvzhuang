package store

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// makeTestJPEG 生成一张最小的纯色 JPEG（供落盘与缩略图测试用）。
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

func TestNewGenerationIDOrdered(t *testing.T) {
	a := NewGenerationID()
	time.Sleep(2 * time.Millisecond)
	b := NewGenerationID()
	if len(a) != 28 || len(b) != 28 {
		t.Fatalf("id 长度应为 28，得到 %q / %q", a, b)
	}
	if a >= b {
		t.Fatalf("后生成的 id 应字典序更大：%q >= %q", a, b)
	}
}

func TestGenerationRoundTrip(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer s.Close()
	g := &Generation{
		ID:            NewGenerationID(),
		RequestID:     "req-1",
		CreatedAt:     time.Now().UnixMilli(),
		Principal:     "site-user",
		Model:         "gemini",
		Provider:      "gemini",
		GarmentID:     "SPR-0001",
		GarmentSource: "gallery",
		PersonSource:  "portrait:f000a1c4200",
		Size:          "1024x1536",
		Status:        "success",
		Prompt:        "test prompt",
	}
	if err := s.InsertGeneration(g); err != nil {
		t.Fatalf("InsertGeneration: %v", err)
	}
	got, err := s.GetGeneration(g.ID)
	if err != nil || got == nil {
		t.Fatalf("GetGeneration: %v / nil", err)
	}
	if got.GarmentID != "SPR-0001" || got.PersonSource != "portrait:f000a1c4200" || got.Model != "gemini" {
		t.Fatalf("字段回读不一致: %+v", got)
	}
	if n, _ := s.CountGenerations(); n != 1 {
		t.Fatalf("CountGenerations 应为 1，得到 %d", n)
	}
}

func TestGenerationListPagination(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	defer s.Close()
	ids := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		id := NewGenerationID()
		if err := s.InsertGeneration(&Generation{
			ID: id, CreatedAt: int64(1000 + i), Status: "success",
		}); err != nil {
			t.Fatalf("InsertGeneration: %v", err)
		}
		ids = append(ids, id)
		time.Sleep(2 * time.Millisecond)
	}
	page1, err := s.ListGenerations(2, "")
	if err != nil || len(page1) != 2 {
		t.Fatalf("第一页应为 2 条: %v / %d", err, len(page1))
	}
	if page1[0].CreatedAt != 1004 || page1[1].CreatedAt != 1003 {
		t.Fatalf("倒序不对: %d, %d", page1[0].CreatedAt, page1[1].CreatedAt)
	}
	page2, err := s.ListGenerations(2, page1[1].ID)
	if err != nil || len(page2) != 2 {
		t.Fatalf("第二页应为 2 条: %v / %d", err, len(page2))
	}
	if page2[0].CreatedAt != 1002 {
		t.Fatalf("第二页首条应为 1002，得到 %d", page2[0].CreatedAt)
	}
}

func TestWriteResultImageAndThumbnail(t *testing.T) {
	dir := t.TempDir()
	historyDir := filepath.Join(dir, "history")
	img := makeTestJPEG(t, 960, 1440)
	resultPath, thumbPath, err := WriteResultImage(historyDir, "test-id-1", img, "image/jpeg")
	if err != nil {
		t.Fatalf("WriteResultImage: %v", err)
	}
	if !strings.HasPrefix(resultPath, time.Now().Format("2006-01")) {
		t.Fatalf("结果路径应在当月目录下: %s", resultPath)
	}
	if _, err := os.Stat(filepath.Join(historyDir, resultPath)); err != nil {
		t.Fatalf("结果文件不存在: %v", err)
	}
	thumbBytes, err := os.ReadFile(filepath.Join(historyDir, thumbPath))
	if err != nil {
		t.Fatalf("缩略图不存在: %v", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(thumbBytes))
	if err != nil {
		t.Fatalf("缩略图解码失败: %v", err)
	}
	if cfg.Width != 480 {
		t.Fatalf("缩略图宽应为 480，得到 %d", cfg.Width)
	}
}

func TestPruneHistoryByMaxItems(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	historyDir := s.HistoryDir(dir)
	for i := 0; i < 5; i++ {
		id := NewGenerationID()
		img := makeTestJPEG(t, 100, 150)
		rp, tp, err := WriteResultImage(historyDir, id, img, "image/jpeg")
		if err != nil {
			t.Fatalf("WriteResultImage: %v", err)
		}
		if err := s.InsertGeneration(&Generation{
			ID: id, CreatedAt: int64(1000 + i), Status: "success",
			ResultPath: rp, ThumbPath: tp,
		}); err != nil {
			t.Fatalf("InsertGeneration: %v", err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if err := s.PruneHistory(historyDir, HistorySettings{MaxItems: 3, RetentionDays: 0, MaxDiskBytes: 0}); err != nil {
		t.Fatalf("PruneHistory: %v", err)
	}
	n, _ := s.CountGenerations()
	if n != 3 {
		t.Fatalf("清理后应剩 3 条，得到 %d", n)
	}
	// 最旧的两条记录对应的文件也应被删掉。
	entries, _ := filepath.Glob(filepath.Join(historyDir, "*", "*.jpg"))
	// 每条记录 2 个文件（结果 + 缩略图），3 条 = 6 个文件（同月目录）。
	if len(entries) != 6 {
		t.Fatalf("清理后应剩 6 个文件，得到 %d", len(entries))
	}
}

func TestDeleteGenerationRemovesFiles(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()
	historyDir := s.HistoryDir(dir)
	id := NewGenerationID()
	img := makeTestJPEG(t, 100, 150)
	rp, tp, err := WriteResultImage(historyDir, id, img, "image/jpeg")
	if err != nil {
		t.Fatalf("WriteResultImage: %v", err)
	}
	if err := s.InsertGeneration(&Generation{
		ID: id, CreatedAt: time.Now().UnixMilli(), Status: "success",
		ResultPath: rp, ThumbPath: tp,
	}); err != nil {
		t.Fatalf("InsertGeneration: %v", err)
	}
	if err := s.DeleteGeneration(id); err != nil {
		t.Fatalf("DeleteGeneration: %v", err)
	}
	if got, _ := s.GetGeneration(id); got != nil {
		t.Fatalf("删除后记录应不存在")
	}
	if _, err := os.Stat(filepath.Join(historyDir, rp)); !os.IsNotExist(err) {
		t.Fatalf("删除后结果文件应不存在")
	}
	if _, err := os.Stat(filepath.Join(historyDir, tp)); !os.IsNotExist(err) {
		t.Fatalf("删除后缩略图应不存在")
	}
}
