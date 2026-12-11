package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/security"
)

const CtxRequestID = "request_id"
const CtxPrincipalID = "principal_id"

// CtxSessionAuth 为 true 表示本次请求通过站点密码会话鉴权
//（而非 Bearer Token）；登出/改密码等操作要求该值为 true。
const CtxSessionAuth = "session_authenticated"

// 以下 ctx 键只供请求日志中间件读取（不参与业务逻辑）。
const CtxErrorCode = "log_error_code"             // 业务错误码字符串，如 AUTH_REQUIRED
const CtxUpstreamStatus = "log_upstream_status"   // 上游模型 HTTP 状态码（仅 /tryon 模型调用失败时）
const CtxUpstreamDetail = "log_upstream_detail"   // 上游错误短文本（已截断 200 字符 + 脱敏）
const CtxLogModel = "log_model"                   // /tryon 解析后的模型别名

func GetRequestID(r *ghttp.Request) string {
	if val := r.GetCtxVar(CtxRequestID); !val.IsEmpty() {
		return val.String()
	}
	if id := r.Header.Get("X-Request-ID"); id != "" {
		return id
	}
	return ""
}

func GenerateRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x%s", time.Now().UnixNano(), hex.EncodeToString(b))
}

func WriteAPIError(r *ghttp.Request, err *security.APIError) {
	WriteAPIErrorWithExtra(r, err, nil)
}

// WriteAPIErrorWithExtra 与 WriteAPIError 同信封，extra 里的键合并进 data
//（阶段 3：A16 的 suggested_models、A17 的 remaining_daily/remaining_global
// 都经此通道带出；extra 键不得覆盖 error_code/request_id）。
func WriteAPIErrorWithExtra(r *ghttp.Request, err *security.APIError, extra map[string]any) {
	reqID := GetRequestID(r)
	// 记下业务错误码，供请求日志中间件读取（响应里本身也带 error_code）。
	r.SetCtxVar(CtxErrorCode, err.ErrorCode)
	r.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
	if reqID != "" {
		r.Response.Header().Set("X-Request-ID", reqID)
	}
	data := g.Map{
		"error_code": err.ErrorCode,
		"request_id": reqID,
	}
	for k, v := range extra {
		if k == "error_code" || k == "request_id" {
			continue
		}
		data[k] = v
	}
	r.Response.WriteHeader(err.HTTPStatus)
	r.Response.WriteJson(g.Map{
		"code":    err.BizCode,
		"message": err.Message,
		"data":    data,
	})
	r.ExitAll()
}
