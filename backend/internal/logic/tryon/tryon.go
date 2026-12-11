package tryon

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"backend/internal/imagevalidate"
)

// retryDelay 是服务端重试前的等待时长。
const retryDelay = 1500 * time.Millisecond

// IsProviderError 判断一次生成失败是否属于上游模型故障（超时/502 类）：
// 上游返回 502/503/504，或传输层超时。控制器据此决定是否联动健康检查
// 并给出换模型建议（阶段 3 A16）；与 isRetryableGenerateError 同集合。
func IsProviderError(err error) bool {
	if err == nil {
		return false
	}
	var upErr *UpstreamError
	if errors.As(err, &upErr) {
		return upErr.StatusCode == 502 || upErr.StatusCode == 503 || upErr.StatusCode == 504
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return false
}

// isRetryableGenerateError 判断一次生成失败是否值得重试 1 次：
// 上游返回 502/503/504，或传输层超时（含 http.Client 超时触发的
// context.DeadlineExceeded）。取消（context.Canceled）与 4xx 等错误不重试。
func isRetryableGenerateError(err error) bool {
	return IsProviderError(err)
}

// generateWithRetry 调一次生成；超时或 502 类错误时等待片刻后同一模型再试 1 次。
// ctx 已取消时不重试。ComfyUI 不重试：其 Generate 是“上传→排队→轮询”多步流程，
// 整体重跑可能重复排队。重试发生在同一次 /tryon 调用内，控制器只记一条
// generation 记录，不产生重复记录、不重复扣额度。
func generateWithRetry(ctx context.Context, gen ImageGenerator, personB64, garmentB64, prompt, size string) (string, error) {
	result, err := gen.Generate(ctx, personB64, garmentB64, prompt, size)
	if err == nil || ctx.Err() != nil {
		return result, err
	}
	if strings.HasPrefix(strings.ToLower(gen.Name()), "comfyui") || !isRetryableGenerateError(err) {
		return result, err
	}
	select {
	case <-ctx.Done():
		return result, err
	case <-time.After(retryDelay):
	}
	return gen.Generate(ctx, personB64, garmentB64, prompt, size)
}

// DoTryon 执行换装：选择模型 → 构建提示词 → 调用生成 → 返回结果
func DoTryon(ctx context.Context, personB64, garmentB64, model, size, lang string) (resultB64, usedModel, usedPrompt string, err error) {
	return DoTryonWithClientConfig(ctx, personB64, garmentB64, model, size, lang, nil)
}

// DoTryonWithClientConfig 支持请求级临时模型配置。
// clientConfig 不会进入全局配置、缓存、数据库或日志。
func DoTryonWithClientConfig(ctx context.Context, personB64, garmentB64, model, size, lang string, clientConfig *ModelConfig) (resultB64, usedModel, usedPrompt string, err error) {
	// 参数校验
	if personB64 == "" {
		return "", "", "", gerror.New("人像照片不能为空")
	}
	if garmentB64 == "" {
		return "", "", "", gerror.New("服装图不能为空")
	}
	if err := decodeB64(personB64); err != nil {
		return "", "", "", gerror.New("人像照片 base64 格式错误")
	}
	if err := decodeB64(garmentB64); err != nil {
		return "", "", "", gerror.New("服装图 base64 格式错误")
	}

	// 默认模型：Gemini（Nano Banana 2），因为 GPT Image 系列对真人换装场景
	// 会被官方安全审核拦截（moderation_blocked / sexual），Gemini 无此限制。
	if model == "" {
		model = "gemini"
	}

	var gen ImageGenerator
	if clientConfig != nil {
		gen, err = NewGeneratorFromClientConfig(clientConfig)
	} else {
		gen, err = NewGenerator(ctx, model)
	}
	if err != nil {
		return "", "", "", err
	}

	// 构建提示词：
	// 1. GPT-Image-2 专门使用防封控安全提示词；
	// 2. Gemini 保留原英文稳定提示词；
	// 3. 豆包等其他模型保留原提示词（按语言选择）。
	var promptStr string
	isGemini := (clientConfig != nil && strings.EqualFold(clientConfig.Provider, "gemini")) || gen.Name() == "gemini"
	if isGPTImageModel(model, clientConfig, gen.Name()) {
		promptStr = BuildGPTSafety(lang)
	} else if isGemini {
		promptStr = BuildGemini(lang)
	} else {
		promptStr = BuildDefault(lang)
	}

	// 调用生成（超时/502 类错误同一模型重试 1 次，见 generateWithRetry）
	result, err := generateWithRetry(ctx, gen, personB64, garmentB64, promptStr, size)
	if err != nil {
		// 不记录原始错误：网络错误可能包含用户自定义 Base URL，供应商响应也可能含敏感信息。
		return "", "", "", gerror.Wrap(err, "换装生成失败，请稍后重试")
	}

	return result, gen.Name(), promptStr, nil
}

// DoTryonWithValidatedImages 使用已完成安全校验的图片结构执行换装
func DoTryonWithValidatedImages(ctx context.Context, personImg, garmentImg *imagevalidate.ValidatedImage, model, size, lang string, clientConfig *ModelConfig) (resultB64, usedModel, usedPrompt string, err error) {
	return DoTryonWithValidatedPose(ctx, personImg, garmentImg, model, size, lang, "", clientConfig, "")
}

// DoTryonWithValidatedPose accepts only a server-owned pose ID, never an injected prompt or path.
// userNote 是前端拼好的用户补充说明（开关选项+自由文本，阶段 3 A8）：
// 只作纯文本追加到模板提示词之后（见 AppendUserNote），不解析其中任何结构化指令。
func DoTryonWithValidatedPose(ctx context.Context, personImg, garmentImg *imagevalidate.ValidatedImage, model, size, lang, poseID string, clientConfig *ModelConfig, userNote string) (resultB64, usedModel, usedPrompt string, err error) {
	if poseID != "" && !ValidPoseID(poseID) {
		return "", "", "", gerror.New("写真姿势无效")
	}
	if personImg == nil || len(personImg.Data) == 0 {
		return "", "", "", gerror.New("人像照片不能为空")
	}
	if garmentImg == nil || len(garmentImg.Data) == 0 {
		return "", "", "", gerror.New("服装图不能为空")
	}

	personB64 := "data:" + personImg.MIME + ";base64," + base64.StdEncoding.EncodeToString(personImg.Data)
	garmentB64 := "data:" + garmentImg.MIME + ";base64," + base64.StdEncoding.EncodeToString(garmentImg.Data)

	if model == "" {
		model = "gemini"
	}

	var gen ImageGenerator
	if clientConfig != nil {
		gen, err = NewGeneratorFromClientConfig(clientConfig)
	} else {
		gen, err = NewGenerator(ctx, model)
	}
	if err != nil {
		return "", "", "", err
	}

	var promptStr string
	isGemini := (clientConfig != nil && strings.EqualFold(clientConfig.Provider, "gemini")) || gen.Name() == "gemini"
	if isGPTImageModel(model, clientConfig, gen.Name()) {
		promptStr = BuildGPTSafety(lang)
	} else if isGemini {
		promptStr = BuildGemini(lang)
	} else {
		promptStr = BuildDefault(lang)
	}

	if poseID != "" {
		promptStr = buildPortraitPrompt(poseID)
	}

	// 阶段 3（A8）：用户补充说明只作纯文本追加，不接受结构化指令。
	promptStr = AppendUserNote(promptStr, userNote)

	result, err := generateWithRetry(ctx, gen, personB64, garmentB64, promptStr, size)
	if err != nil {
		return "", "", "", gerror.Wrap(err, "换装生成失败，请稍后重试")
	}

	return result, gen.Name(), promptStr, nil
}

// isGPTImageModel 判断当前请求是否使用 GPT-Image 系列模型
func isGPTImageModel(model string, clientConfig *ModelConfig, genName string) bool {
	check := func(s string) bool {
		lower := strings.ToLower(s)
		return strings.Contains(lower, "gpt-image") || strings.Contains(lower, "gpt_image")
	}
	if check(genName) || check(model) {
		return true
	}
	if clientConfig != nil && (check(clientConfig.Model) || check(clientConfig.Name)) {
		return true
	}
	return false
}
