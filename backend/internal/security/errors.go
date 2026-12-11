package security

import "fmt"

type APIError struct {
	HTTPStatus int    `json:"-"`
	BizCode    int    `json:"code"`
	ErrorCode  string `json:"error_code"`
	Message    string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("[%d:%s] %s", e.BizCode, e.ErrorCode, e.Message)
}

func NewAPIError(httpStatus, bizCode int, errCode, message string) *APIError {
	return &APIError{
		HTTPStatus: httpStatus,
		BizCode:    bizCode,
		ErrorCode:  errCode,
		Message:    message,
	}
}

var (
	ErrAuthRequired = NewAPIError(401, 40101, "AUTH_REQUIRED", "请在设置中心填写后端访问 Token")
	ErrAuthInvalid  = NewAPIError(401, 40102, "AUTH_INVALID", "后端访问 Token 无效")
	// 40103/40104 是本地分叉新增：站点密码会话鉴权。
	ErrSessionRequired = NewAPIError(401, 40103, "SESSION_REQUIRED", "请先登录站点后重试")
	ErrSessionExpired  = NewAPIError(401, 40104, "SESSION_EXPIRED", "登录已过期，请重新登录")
	ErrLoginFailed     = NewAPIError(401, 40105, "LOGIN_FAILED", "站点密码错误，请重试")

	ErrOriginNotAllowed = NewAPIError(403, 40301, "ORIGIN_NOT_ALLOWED", "当前页面来源不允许访问后端")

	ErrRateLimited                 = NewAPIError(429, 42901, "RATE_LIMITED", "请求过于频繁，请稍后重试")
	ErrDailyQuotaExceeded          = NewAPIError(429, 42902, "DAILY_QUOTA_EXCEEDED", "今日生成额度已用完")
	ErrConcurrencyLimited          = NewAPIError(429, 42903, "CONCURRENCY_LIMITED", "当前生成任务较多，请稍后重试")
	ErrCloudBudgetExceeded         = NewAPIError(429, 42904, "CLOUD_BUDGET_EXCEEDED", "今日云端生成预算已用完，请改用本地模型或明日重试")
	ErrCostAcknowledgementRequired = NewAPIError(402, 40201, "COST_ACKNOWLEDGEMENT_REQUIRED", "云端生成可能消耗模型额度，请确认本次调用后重试")
	// 40202 是阶段 3（A17）新增：当日首次云端生成须先确认一次费用。
	// 前端收到后弹首次确认框（展示剩余次数），用户确认后调 POST /api/v1/cost-ack 再重发 /tryon。
	ErrCostFirstAckRequired = NewAPIError(402, 40202, "COST_FIRST_ACK_REQUIRED", "今日首次云端生成，请确认费用后重试")

	ErrRequestTooLarge         = NewAPIError(413, 41301, "REQUEST_TOO_LARGE", "上传内容过大，请压缩图片后重试")
	ErrInvalidImageBase64      = NewAPIError(422, 42201, "INVALID_IMAGE_BASE64", "图片数据损坏，请重新选择图片")
	ErrUnsupportedImageType    = NewAPIError(422, 42202, "UNSUPPORTED_IMAGE_TYPE", "仅支持 JPEG、PNG 和 WebP")
	ErrImageFileTooLarge       = NewAPIError(422, 42203, "IMAGE_FILE_TOO_LARGE", "图片文件过大，请压缩后重试")
	ErrImageDimensionsInvalid  = NewAPIError(422, 42204, "IMAGE_DIMENSIONS_INVALID", "图片尺寸不符合要求")
	ErrImagePixelLimitExceeded = NewAPIError(422, 42205, "IMAGE_PIXEL_LIMIT_EXCEEDED", "图片像素过高，请缩小后重试")
	// 42207/42208 是阶段 3（A8）新增：用户补充说明超长。
	ErrNoteTooLong   = NewAPIError(422, 42207, "INVALID_NOTE", "补充说明不能超过 200 字")
	ErrPromptTooLong = NewAPIError(422, 42208, "INVALID_PROMPT", "补充说明过长")
	// 49901 是本地分叉新增：生成被取消（前端 POST /tryon/cancel 或浏览器中断）。
	ErrGenerationCancelled = NewAPIError(499, 49901, "GENERATION_CANCELLED", "生成已取消")
	// 40401 是本地分叉新增：取消的任务不存在或已完成。
	ErrTaskNotFound = NewAPIError(404, 40401, "TASK_NOT_FOUND", "任务不存在或已完成")

	// 50001 是本地分叉新增：模型调用失败的统一出口（上游细节只进日志，不进响应）。
	ErrProviderError = NewAPIError(502, 50001, "PROVIDER_ERROR", "模型服务暂时不可用，请稍后重试")
)
