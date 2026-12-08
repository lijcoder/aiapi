package parser

import "time"

// API 协议格式常量
const (
	FormatOpenAI    = "openai"
	FormatGemini    = "gemini"
	FormatAnthropic = "anthropic"
	// FormatResponses OpenAI Responses API 协议格式
	FormatResponses = "openai-responses"
	// FormatVideoGeneration 视频生成任务协议格式（异步创建/查询，无 token 用量）
	FormatVideoGeneration = "video-generation"
	// FormatImageGeneration 图片生成/编辑协议格式（同步接口，H3 返回 token 用量）
	FormatImageGeneration = "image-generation"
)

// HeaderAuthorization 标准鉴权头，多数协议用它传 Bearer token。
// 协议按自己的鉴权头优先级把它交给 util.ExtractBearerToken（如 OpenAI 只用它，
// Anthropic 为 x-api-key → 它）。
const HeaderAuthorization = "Authorization"

// Usage 统一的用量结构
type Usage struct {
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	InputTokens     int    `json:"input_tokens"`
	OutputTokens    int    `json:"output_tokens"`
	TotalTokens     int    `json:"total_tokens"`
	RequestID       string `json:"request_id"`
	CachedTokens    int    `json:"cached_tokens"`
	ReasoningTokens int    `json:"reasoning_tokens"`
}

// Parser 各 Provider 的请求/响应解析器接口
type Parser interface {
	// ParseModel 从请求 body 中提取模型名
	ParseModel(body []byte) string

	// ReplaceModel 返回把请求 body 中的模型名替换为 name 的新 body，供转发上游时使用
	// （对用户可见的模型名与上游模型名解耦）。无需改写时原样返回入参 body。
	ReplaceModel(body []byte, name string) ([]byte, error)

	// ParseApiKey 从请求头中提取 API Key
	ParseApiKey(headers map[string][]string) string

	// ParseUsage 从非流式响应 body 中提取用量
	ParseUsage(body []byte) (*Usage, error)

	// ParseStreamUsage 从完整 SSE 原始响应中提取用量。
	// SSE 事件结构、字段合并口径与 total_tokens 口径各协议不同，由各协议自行解析。
	ParseStreamUsage(body []byte) (*Usage, error)
}

// ModelItem 协议中立的模型条目，用于「列出模型」端点的响应序列化。
// 由业务层从 store 模型映射而来，parser 不反向依赖 store。
type ModelItem struct {
	ID        string    // 模型名
	CreatedAt time.Time // 创建时间
	OwnedBy   string    // 所属方（provider 标识）
}

// ModelsFormatter 可选接口：支持「列出模型」端点响应序列化的 Parser 实现它。
// 各协议响应形状不同（OpenAI 为 {object:"list",data:[...]}），通过类型断言使用，
// 不影响未实现的 Parser（如 Gemini TODO）。
type ModelsFormatter interface {
	FormatModels(items []ModelItem) ([]byte, error)
}

// FormatModelList 序列化模型列表响应：优先用给定 Parser 的 ModelsFormatter 实现，
// 未实现时回退 OpenAI 格式（调用方最常见的协议形态）。
func FormatModelList(p Parser, items []ModelItem) ([]byte, error) {
	if f, ok := p.(ModelsFormatter); ok {
		return f.FormatModels(items)
	}
	return OpenAI.(ModelsFormatter).FormatModels(items)
}

// 无状态 Parser，包级单例
var (
	OpenAI          Parser = &OpenAIParser{}
	Anthropic       Parser = &AnthropicParser{}
	Responses       Parser = &ResponsesParser{}
	VideoGeneration Parser = &VideoGenerationParser{}
	ImageGeneration Parser = &ImageGenerationParser{}
	// Gemini  Parser = &GeminiParser{}     // TODO
)

// GetParser 根据 API 协议格式获取对应的 Parser
func GetParser(format string) Parser {
	switch format {
	case FormatOpenAI:
		return OpenAI
	case FormatGemini:
		return nil // TODO
	case FormatAnthropic:
		return Anthropic
	case FormatResponses:
		return Responses
	case FormatVideoGeneration:
		return VideoGeneration
	case FormatImageGeneration:
		return ImageGeneration
	default:
		return nil
	}
}
