package tryon

import (
	"fmt"

	"backend/internal/security"
)

// UpstreamError 表示一次上游模型调用失败。
// Detail 在构造时已截断到 200 字符并经过密钥脱敏；Error() 只返回稳定文本，
// 不含任何上游响应原文——控制器把它映射成统一的 50001，细节只进日志。
type UpstreamError struct {
	Provider   string
	StatusCode int
	Detail     string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("模型服务调用失败 (provider=%s status=%d)", e.Provider, e.StatusCode)
}

// NewUpstreamError 构造一个上游错误：detail 先截断再脱敏，永不原样保留。
func NewUpstreamError(provider string, statusCode int, detail string) *UpstreamError {
	return &UpstreamError{
		Provider:   provider,
		StatusCode: statusCode,
		Detail:     security.ScrubSecrets(truncate(detail, 200)),
	}
}
