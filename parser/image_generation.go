package parser

import (
	"encoding/json"
	"strings"

	"github.com/lijcoder/aiapi/parser/util"
)

// ImageGenerationParser 图片生成/编辑协议解析器。
//
// 面向 MiniMax H3 图片接口（/v1/images/generations 与 /v1/images/edits）：
//   - 鉴权：标准 Authorization Bearer 头
//   - 模型：请求体顶层 model 字段（生成与编辑接口一致）
//   - 用量：响应自带 usage（input/output/total tokens），流式在 *.completed 事件里；
//     响应没有 usage 时返回 nil（不记用量、不计费）
//
// 本解析器不解析 data[].error / base_resp 等上游业务错误：响应原样透传给客户端。
type ImageGenerationParser struct{}

// 编译期断言：ImageGenerationParser 实现 Parser
var _ Parser = (*ImageGenerationParser)(nil)

// imageGenerationRequest 请求体结构（仅用于提取顶层 model）
type imageGenerationRequest struct {
	Model string `json:"model"`
}

// imageGenerationUsage 图片接口 usage 子集（不含 generated_images，
// 计费只认 token；成功张数已体现在 usage 的口径里）。
type imageGenerationUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

type imageGenerationResponse struct {
	RequestID string                `json:"request_id"`
	Usage     *imageGenerationUsage `json:"usage"`
}

// imageGenerationEvent SSE 事件的公共子集：只关心类型、用量与请求 ID。
type imageGenerationEvent struct {
	Type      string                `json:"type"`
	RequestID string                `json:"request_id"`
	Usage     *imageGenerationUsage `json:"usage"`
}

func (p *ImageGenerationParser) ParseModel(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var req imageGenerationRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return ""
	}
	return req.Model
}

// ReplaceModel 替换请求体顶层 model；无需改写时原样返回入参 body。
// 请求体里的 base64 参考图以 json.RawMessage 原样保留，不重新解析内容。
func (p *ImageGenerationParser) ReplaceModel(body []byte, name string) ([]byte, error) {
	return util.ReplaceTopLevelModel(body, name)
}

// ParseApiKey 从 Authorization 头提取 Bearer token
func (p *ImageGenerationParser) ParseApiKey(headers map[string][]string) string {
	return util.ExtractBearerToken(headers, HeaderAuthorization)
}

// ParseUsage 解析非流式响应顶层的 usage。
// 响应没有 usage（错误体、非用量响应）时返回 (nil, nil)：既不记 usage_records 也不计费。
func (p *ImageGenerationParser) ParseUsage(body []byte) (*Usage, error) {
	if len(body) == 0 {
		return nil, nil
	}
	var resp imageGenerationResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	if resp.Usage == nil {
		return nil, nil
	}
	return imageUsageToParserUsage(resp.Usage, resp.RequestID), nil
}

// ParseStreamUsage 从完整 SSE 响应中提取用量：
// 只在 type 以 ".completed" 结尾的事件取值（image_generation.completed /
// image_edit.completed），"error" 事件与 partial 事件不参与计费。
func (p *ImageGenerationParser) ParseStreamUsage(body []byte) (*Usage, error) {
	var usage *Usage
	util.EachSSEData(body, func(data []byte) {
		var ev imageGenerationEvent
		if err := json.Unmarshal(data, &ev); err != nil {
			return // keepalive 注释以外的非 JSON data 直接跳过
		}
		if !strings.HasSuffix(ev.Type, ".completed") || ev.Usage == nil {
			return
		}
		// 上游若重复给出 completed（异常行为），后到者覆盖前值
		usage = imageUsageToParserUsage(ev.Usage, ev.RequestID)
	})
	// 全部失败（只有 partial_failed + error 事件）或上游未给用量时不计费
	if usage == nil || (usage.InputTokens == 0 && usage.OutputTokens == 0 && usage.TotalTokens == 0) {
		return nil, nil
	}
	return usage, nil
}

// imageUsageToParserUsage 把图片接口 usage 映射为统一用量。
// total_tokens 优先用上游值，缺省回退 input + output。
func imageUsageToParserUsage(u *imageGenerationUsage, requestID string) *Usage {
	total := u.TotalTokens
	if total <= 0 {
		total = u.InputTokens + u.OutputTokens
	}
	return &Usage{
		Provider:     FormatImageGeneration,
		RequestID:    requestID,
		InputTokens:  u.InputTokens,
		OutputTokens: u.OutputTokens,
		TotalTokens:  total,
	}
}
