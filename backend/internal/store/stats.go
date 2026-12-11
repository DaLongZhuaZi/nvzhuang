package store

// GenerationStats 是一段时间内生成记录的聚合（阶段 3 A18：GET /api/v1/stats 用）。
type GenerationStats struct {
	Total         int
	Success       int
	Failed        int
	Cancelled     int
	AvgDurationMs int64 // 成功记录的平均耗时（毫秒）；无成功记录时为 0
	ByModel       []ModelStat
}

// ModelStat 是单个模型的成功/失败/取消分布。
type ModelStat struct {
	Model     string
	Success   int
	Failed    int
	Cancelled int
}

// GenerationStats 按 created_at 毫秒范围聚合生成记录：
// [startMs, endMs)。调用方按 UTC 自然日传范围，与 quotas 表的日期口径一致。
func (s *Store) GenerationStats(startMs, endMs int64) (GenerationStats, error) {
	var st GenerationStats
	rows, err := s.db.Query(
		`SELECT status, COUNT(*) FROM generations
		 WHERE created_at >= ? AND created_at < ?
		 GROUP BY status`,
		startMs, endMs,
	)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			rows.Close()
			return st, err
		}
		st.Total += n
		switch status {
		case "success":
			st.Success = n
		case "failed":
			st.Failed = n
		case "cancelled":
			st.Cancelled = n
		default:
			// 未知状态只计总数，不进三类分项。
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}

	// 成功平均耗时：失败/取消行的耗时多为快速失败，不应拉低生成耗时均值。
	var avg float64
	err = s.db.QueryRow(
		`SELECT COALESCE(AVG(duration_ms), 0) FROM generations
		 WHERE created_at >= ? AND created_at < ? AND status = 'success'`,
		startMs, endMs,
	).Scan(&avg)
	if err != nil {
		return st, err
	}
	st.AvgDurationMs = int64(avg)

	mrows, err := s.db.Query(
		`SELECT model, status, COUNT(*) FROM generations
		 WHERE created_at >= ? AND created_at < ?
		 GROUP BY model, status ORDER BY model ASC`,
		startMs, endMs,
	)
	if err != nil {
		return st, err
	}
	defer mrows.Close()
	byModel := make(map[string]*ModelStat)
	var order []string
	for mrows.Next() {
		var model, status string
		var n int
		if err := mrows.Scan(&model, &status, &n); err != nil {
			return st, err
		}
		ms, ok := byModel[model]
		if !ok {
			ms = &ModelStat{Model: model}
			byModel[model] = ms
			order = append(order, model)
		}
		switch status {
		case "success":
			ms.Success = n
		case "failed":
			ms.Failed = n
		case "cancelled":
			ms.Cancelled = n
		}
	}
	if err := mrows.Err(); err != nil {
		return st, err
	}
	for _, model := range order {
		st.ByModel = append(st.ByModel, *byModel[model])
	}
	return st, nil
}
