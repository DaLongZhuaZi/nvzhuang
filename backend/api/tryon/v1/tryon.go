package v1

import "github.com/gogf/gf/v2/frame/g"

// TryonReq 换装请求
type TryonReq struct {
	g.Meta `path:"/tryon" method:"post" tags:"换装" summary:"AI换装图生成"`
	// 人像照片（全身/半身站立照，base64 或 上传文件）
	PersonImage string `json:"person_image" v:"required" dc:"人像照片，base64编码"`
	// 服装图（base64）
	GarmentImage string `json:"garment_image" v:"required" dc:"服装图，base64编码"`
	// 模型选择：gemini / gpt-image / doubao（可在后端 config.yaml 的 llm.models 中扩展），默认 gemini
	Model string `json:"model" d:"gemini" dc:"模型别名：gemini / gpt-image / doubao（可在 config.yaml 扩展）"`
	// 生成尺寸：1024x1024 / 1024x1536 / 1536x1024
	Size string `json:"size" d:"1024x1536" dc:"输出尺寸"`
	// 是否保留人物面部（保持同一个人）
	KeepFace bool `json:"keep_face" d:"true" dc:"是否保持人物面部一致"`
	// 阶段 2（A8）：补充说明拼进 prompt/note（后端暂未实现 prompt 字段，见 buildTryonNotePrompt 注释）。
	// 阶段 3（A8 后端）：以下两字段已实现——prompt 是前端把开关选项与自由文本
	// 拼成的补充说明（追加到服务端模板提示词后作纯文本拼接），note 是用户自由文本原文。
	// prompt 追加进生成提示词；note 只用于历史记录（原文或哈希，见 A4）。
	Prompt string `json:"prompt,omitempty" dc:"补充说明：开关选项+自由文本拼成，追加到模板提示词后"`
	Note   string `json:"note,omitempty" dc:"用户补充说明原文（≤200 字）"`
	// 语言：zh / en
	Lang string `json:"lang" d:"zh" dc:"提示词语言"`
	// 未指定时保留普通换装流程；指定时仅接受固定的写真姿势 ID。
	PoseID *string `json:"pose_id,omitempty" dc:"写真姿势：natural / wave / heart / peace / sitting / profile"`
	// 浏览器端自定义模型配置。仅用于当前请求，后端不得持久化或记录其中的 Key/Base URL。
	ClientConfig *ClientModelConfig `json:"client_config,omitempty" dc:"当前请求临时使用的用户模型配置"`
	// 云端模型可能产生费用；客户端必须对每次云端生成显式确认。本地 ComfyUI 不要求。
	CostAcknowledged bool `json:"cost_acknowledged" dc:"已确认本次云端生成可能消耗模型额度"`
	// 以下三个字段仅供服务端历史记录展示用（本地分叉新增；不参与生成）：
	// 服装在图库里的 ID（上传服装时为空），服装来源 gallery/upload，
	// 人像来源 portrait:<模特ID>/upload。缺失时服务端按 upload 处理。
	GarmentID     string `json:"garment_id,omitempty" dc:"服装图库 ID（上传时为空）"`
	GarmentSource string `json:"garment_source,omitempty" dc:"服装来源：gallery/upload"`
	PersonSource  string `json:"person_source,omitempty" dc:"人像来源：portrait:<模特ID>/upload"`
}

// ClientModelConfig 用户在浏览器设置中心保存的模型配置。
// 该结构只在一次请求的内存中使用，不写入配置文件、数据库或日志。
type ClientModelConfig struct {
	Provider string `json:"provider" v:"in:openai,doubao,gemini" dc:"协议类型：openai / doubao / gemini"`
	BaseURL  string `json:"base_url" dc:"模型服务 Base URL"`
	APIKey   string `json:"api_key" dc:"模型服务 API Key（敏感，仅本次请求使用）"`
	Model    string `json:"model" dc:"模型服务侧真实模型名"`
}

// TryonRes 换装响应
type TryonRes struct {
	// 生成的换装结果图（base64）
	Image string `json:"image" dc:"换装结果图，base64"`
	// 结果图片的真实 MIME 类型（根据文件签名字节检测）
	MIME string `json:"mime" dc:"结果图片 MIME 类型"`
	// 使用的模型
	Model string `json:"model" dc:"实际使用的模型"`
	// 提示词（调试用，可空）
	Prompt string `json:"prompt,omitempty" dc:"实际使用的提示词"`
	// 本次生成的任务 ID（即 request_id）：前端取消时用它调 POST /tryon/cancel。
	TaskID string `json:"task_id,omitempty" dc:"本次生成任务 ID，用于取消"`
	// 云端预算剩余（阶段 3 A17）：当日该 principal 剩余云端生成次数（上限 20），
	// RemainingGlobal 是全局剩余（上限 100）。本地模型生成不扣云端预算，
	// 此时两字段只反映当前云端预算状态。
	RemainingDaily  int `json:"remaining_daily,omitempty" dc:"当日该 principal 剩余云端生成次数"`
	RemainingGlobal int `json:"remaining_global,omitempty" dc:"当日全局剩余云端生成次数"`
}

type TryonCancelReq struct {
	g.Meta `path:"/tryon/cancel" method:"post" tags:"换装" summary:"取消进行中的换装生成"`
	// 待取消的任务 ID（/tryon 响应里的 task_id）
	TaskID string `json:"task_id" v:"required" dc:"待取消的任务 ID"`
}

type TryonCancelRes struct {
	// 是否已取消（任务不存在或已完成时接口直接返回 404，不会走到这里）
	Cancelled bool   `json:"cancelled" dc:"是否已取消"`
	TaskID    string `json:"task_id" dc:"被取消的任务 ID"`
}

// CostAckReq 确认当日首次云端生成费用（阶段 3 A17）。
// 同一 principal 每自然日首次云端生成前须调一次；确认后当天不再要求。
type CostAckReq struct {
	g.Meta `path:"/api/v1/cost-ack" method:"post" tags:"换装" summary:"确认今日首次云端生成费用"`
}

type CostAckRes struct {
	// 是否已确认（本次调用后当天首次确认已记下）
	Acknowledged bool `json:"acknowledged" dc:"当日首次费用确认是否已记录"`
	// 确认对应的日期（UTC，yyyy-mm-dd，与额度计数同一天界）
	Date string `json:"date" dc:"确认日期（UTC）"`
	// 确认后剩余的云端预算（与 TryonRes 同口径）
	RemainingDaily  int `json:"remaining_daily" dc:"当日该 principal 剩余云端生成次数"`
	RemainingGlobal int `json:"remaining_global" dc:"当日全局剩余云端生成次数"`
}

// SuggestedModel 是生成失败时后端给出的可切换模型建议（阶段 3 A16）：
// 仅当当前模型不通、而其他云端模型通时返回；服务端不自动换模型重跑。
type SuggestedModel struct {
	// 模型别名（前端重发 /tryon 时填 model 字段）
	Alias string `json:"alias" dc:"模型别名，如 doubao"`
	// 展示名（供应商侧真实模型名，缺失时与别名相同）
	DisplayName string `json:"display_name" dc:"展示名（供应商侧真实模型名）"`
}

type ComfyUIHealthReq struct {
	g.Meta `path:"/comfyui/health" method:"get" tags:"换装" summary:"检查本地 ComfyUI 固定工作流"`
}

type ComfyUIHealthRes struct {
	Available bool   `json:"available"`
	Model     string `json:"model,omitempty"`
	Message   string `json:"message"`
}

type ProviderHealthReq struct {
	g.Meta `path:"/providers/health" method:"get" tags:"换装" summary:"无生成检查图片模型配置与连通性"`
}

type ProviderHealthItem struct {
	Alias      string `json:"alias"`
	Provider   string `json:"provider"`
	Model      string `json:"model,omitempty"`
	Local      bool   `json:"local"`
	Configured bool   `json:"configured"`
	Reachable  bool   `json:"reachable"`
	Message    string `json:"message"`
}

type ProviderHealthRes struct {
	GenerationRequestMade bool                 `json:"generation_request_made"`
	Providers             []ProviderHealthItem `json:"providers"`
}
