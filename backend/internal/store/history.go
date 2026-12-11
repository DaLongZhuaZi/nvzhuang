package store

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

// NewGenerationID 生成一条历史记录的 id：12 位十六进制毫秒时间戳 +
// 16 位随机十六进制。字典序即时间序，便于 created_at 相同时排序。
func NewGenerationID() string {
	var rb [8]byte
	_, _ = rand.Read(rb[:])
	return fmt.Sprintf("%012x%s", time.Now().UnixMilli(), hex.EncodeToString(rb[:]))
}

// Generation 是一条换装历史记录（元数据进 SQLite，结果图存文件）。
type Generation struct {
	ID            string `json:"id"`
	RequestID     string `json:"request_id"`
	CreatedAt     int64  `json:"created_at"`
	Principal     string `json:"principal"`
	Model         string `json:"model"`
	Provider      string `json:"provider"`
	GarmentID     string `json:"garment_id"`
	GarmentSource string `json:"garment_source"`
	PersonSource  string `json:"person_source"`
	Size          string `json:"size"`
	Status        string `json:"status"` // success / failed / cancelled
	ErrorCode     string `json:"error_code"`
	DurationMs    int64  `json:"duration_ms"`
	ResultPath    string `json:"result_path"`
	ThumbPath     string `json:"thumb_path"`
	Prompt        string `json:"prompt"`
}

// HistorySettings 是保留策略（读 config.yaml 的 history: 一节，带默认值）。
type HistorySettings struct {
	MaxItems     int
	RetentionDays int
	MaxDiskBytes int64
}

// DefaultHistorySettings 是设计稿里的默认值：200 条 / 90 天 / 2GB。
func DefaultHistorySettings() HistorySettings {
	return HistorySettings{MaxItems: 200, RetentionDays: 90, MaxDiskBytes: 2147483648}
}

// HistoryDir 返回历史图片根目录（dataDir/history）。
func (s *Store) HistoryDir(dataDir string) string {
	return filepath.Join(dataDir, "history")
}

// InsertGeneration 写一条历史记录（调用方先把图片写好文件再调）。
func (s *Store) InsertGeneration(g *Generation) error {
	_, err := s.db.Exec(
		`INSERT INTO generations(id, request_id, created_at, principal, model, provider,
			garment_id, garment_source, person_source, size, status, error_code,
			duration_ms, result_path, thumb_path, prompt)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.RequestID, g.CreatedAt, g.Principal, g.Model, g.Provider,
		g.GarmentID, g.GarmentSource, g.PersonSource, g.Size, g.Status, g.ErrorCode,
		g.DurationMs, g.ResultPath, g.ThumbPath, g.Prompt,
	)
	return err
}

// UpdateGenerationResult 补写成功记录的图片路径（先插占位行、生成完图再补）。
func (s *Store) UpdateGenerationResult(id, resultPath, thumbPath string) error {
	_, err := s.db.Exec(
		"UPDATE generations SET result_path = ?, thumb_path = ? WHERE id = ?",
		resultPath, thumbPath, id,
	)
	return err
}

// GetGeneration 按 id 取一条记录；不存在返回 nil, nil。
func (s *Store) GetGeneration(id string) (*Generation, error) {
	var g Generation
	err := s.db.QueryRow(
		`SELECT id, request_id, created_at, principal, model, provider,
			garment_id, garment_source, person_source, size, status, error_code,
			duration_ms, result_path, thumb_path, prompt
		 FROM generations WHERE id = ?`,
		id,
	).Scan(&g.ID, &g.RequestID, &g.CreatedAt, &g.Principal, &g.Model, &g.Provider,
		&g.GarmentID, &g.GarmentSource, &g.PersonSource, &g.Size, &g.Status, &g.ErrorCode,
		&g.DurationMs, &g.ResultPath, &g.ThumbPath, &g.Prompt)
	if err != nil {
		if err.Error() == "sql: no rows in result set" {
			return nil, nil
		}
		return nil, err
	}
	return &g, nil
}

// ListGenerations 倒序分页：before 是上一页最后一条的 id（"" 表示第一页）。
func (s *Store) ListGenerations(limit int, before string) ([]*Generation, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if before == "" {
		rows, err = s.db.Query(
			`SELECT id, request_id, created_at, principal, model, provider,
				garment_id, garment_source, person_source, size, status, error_code,
				duration_ms, result_path, thumb_path, prompt
			 FROM generations ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	} else {
		var beforeCreated int64
		err = s.db.QueryRow("SELECT created_at FROM generations WHERE id = ?", before).Scan(&beforeCreated)
		if err != nil {
			return nil, err
		}
		rows, err = s.db.Query(
			`SELECT id, request_id, created_at, principal, model, provider,
				garment_id, garment_source, person_source, size, status, error_code,
				duration_ms, result_path, thumb_path, prompt
			 FROM generations WHERE created_at < ? OR (created_at = ? AND id < ?)
			 ORDER BY created_at DESC, id DESC LIMIT ?`,
			beforeCreated, beforeCreated, before, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Generation
	for rows.Next() {
		var g Generation
		if err := rows.Scan(&g.ID, &g.RequestID, &g.CreatedAt, &g.Principal, &g.Model, &g.Provider,
			&g.GarmentID, &g.GarmentSource, &g.PersonSource, &g.Size, &g.Status, &g.ErrorCode,
			&g.DurationMs, &g.ResultPath, &g.ThumbPath, &g.Prompt); err != nil {
			return nil, err
		}
		out = append(out, &g)
	}
	return out, rows.Err()
}

// DeleteGeneration 删一条记录并删掉它的图片文件（文件删失败不报错，只记）。
// 库里存的是相对 historyDir 的路径，删文件时要拼上 historyDir。
func (s *Store) DeleteGeneration(id string) error {
	g, err := s.GetGeneration(id)
	if err != nil {
		return err
	}
	if g == nil {
		return nil
	}
	if _, err := s.db.Exec("DELETE FROM generations WHERE id = ?", id); err != nil {
		return err
	}
	s.removeHistoryFiles(g.ResultPath, g.ThumbPath)
	return nil
}

// ClearGenerations 清空全部历史（含文件）。
func (s *Store) ClearGenerations() error {
	rows, err := s.db.Query("SELECT result_path, thumb_path FROM generations")
	if err != nil {
		return err
	}
	var paths []string
	for rows.Next() {
		var rp, tp string
		if err := rows.Scan(&rp, &tp); err != nil {
			rows.Close()
			return err
		}
		paths = append(paths, rp, tp)
	}
	rows.Close()
	if _, err := s.db.Exec("DELETE FROM generations"); err != nil {
		return err
	}
	s.removeHistoryFiles(paths...)
	return nil
}

// CountGenerations 返回当前总条数。
func (s *Store) CountGenerations() (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM generations").Scan(&n)
	return n, err
}

// HistoryDiskUsage 统计 history 目录已用字节数。
func (s *Store) HistoryDiskUsage(historyDir string) (int64, error) {
	var total int64
	err := filepath.Walk(historyDir, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return total, err
	}
	return total, nil
}

// PruneHistory 按保留策略清理最旧记录（每次成功写入后调一次）。
// 顺序：先按条数、再按天数、最后按磁盘上限；删记录的同时删文件。
func (s *Store) PruneHistory(historyDir string, hs HistorySettings) error {
	// 按条数：超出 maxItems 的最旧记录。
	if hs.MaxItems > 0 {
		var count int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM generations").Scan(&count); err != nil {
			return err
		}
		if count > hs.MaxItems {
			over := count - hs.MaxItems
			rows, err := s.db.Query(
				"SELECT id FROM generations ORDER BY created_at ASC, id ASC LIMIT ?", over)
			if err != nil {
				return err
			}
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			rows.Close()
			for _, id := range ids {
				if err := s.DeleteGeneration(id); err != nil {
					return err
				}
			}
		}
	}
	// 按天数。
	if hs.RetentionDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -hs.RetentionDays).UnixMilli()
		rows, err := s.db.Query("SELECT id FROM generations WHERE created_at < ?", cutoff)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			if err := s.DeleteGeneration(id); err != nil {
				return err
			}
		}
	}
	// 按磁盘上限：从最旧开始删，直到低于上限。
	if hs.MaxDiskBytes > 0 {
		for {
			used, err := s.HistoryDiskUsage(historyDir)
			if err != nil {
				return err
			}
			if used <= hs.MaxDiskBytes {
				break
			}
			var oldest string
			err = s.db.QueryRow(
				"SELECT id FROM generations ORDER BY created_at ASC, id ASC LIMIT 1").Scan(&oldest)
			if err != nil {
				break
			}
			if err := s.DeleteGeneration(oldest); err != nil {
				return err
			}
		}
	}
	return nil
}

// WriteResultImage 把结果图写到 /app/data/history/<YYYY-MM>/<id>.jpg，
// 并生成 480px 宽缩略图 <id>_thumb.jpg；解不出的图片缩略图直接复用原图。
// 返回 (resultPath, thumbPath, error)，路径以 historyDir 为根的相对路径形式存库。
func WriteResultImage(historyDir string, id string, imgBytes []byte, mime string) (string, string, error) {
	monthDir := filepath.Join(historyDir, time.Now().Format("2006-01"))
	if err := os.MkdirAll(monthDir, 0o700); err != nil {
		return "", "", fmt.Errorf("创建历史目录失败: %w", err)
	}
	ext := ".jpg"
	switch strings.ToLower(mime) {
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	}
	relResult := filepath.Join(time.Now().Format("2006-01"), id+ext)
	absResult := filepath.Join(historyDir, relResult)
	if err := os.WriteFile(absResult, imgBytes, 0o600); err != nil {
		return "", "", fmt.Errorf("写结果图失败: %w", err)
	}
	relThumb := filepath.Join(time.Now().Format("2006-01"), id+"_thumb.jpg")
	absThumb := filepath.Join(historyDir, relThumb)
	if err := writeThumbnail(imgBytes, absThumb); err != nil {
		// 缩略图失败不致命：复用原图。
		if err := os.WriteFile(absThumb, imgBytes, 0o600); err != nil {
			return relResult, relResult, nil
		}
	}
	return relResult, relThumb, nil
}

// writeThumbnail 用标准库把图片缩到 480px 宽（JPEG 输出）。
func writeThumbnail(imgBytes []byte, dst string) error {
	src, _, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return err
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	if w <= 480 {
		return jpeg.Encode(f, src, &jpeg.Options{Quality: 82})
	}
	nh := h * 480 / w
	dstImg := image.NewRGBA(image.Rect(0, 0, 480, nh))
	draw.CatmullRom.Scale(dstImg, dstImg.Bounds(), src, bounds, draw.Over, nil)
	return jpeg.Encode(f, dstImg, &jpeg.Options{Quality: 82})
}

// removeHistoryFiles 按相对路径删历史图片文件（拼上 historyDir 才删）。
// 内存库（dataDir 为空）没有文件可删，直接跳过。
func (s *Store) removeHistoryFiles(paths ...string) {
	if s.dataDir == "" {
		return
	}
	dir := s.HistoryDir(s.dataDir)
	for _, p := range paths {
		if p == "" {
			continue
		}
		_ = os.Remove(filepath.Join(dir, p))
	}
}
