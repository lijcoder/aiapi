package parser

import (
	"encoding/json"

	"github.com/lijcoder/aiapi/parser/util"
)

// VideoGenerationParser 通用视频生成任务协议解析器。
//
// 面向异步任务型视频生成接口（创建任务 / 查询状态）：
//   - 鉴权：标准 Authorization Bearer 头
//   - 模型：请求体顶层 model 字段（状态查询等空体请求返回空串）
//   - 用量：视频生成链路不经 ParseUsage/Record，用量方法返回 nil, nil
type VideoGenerationParser struct{}

// 编译期断言：VideoGenerationParser 实现 Parser
var _ Parser = (*VideoGenerationParser)(nil)

// videoGenerationRequest 请求体结构（仅用于提取顶层 model）
type videoGenerationRequest struct {
	Model string `json:"model"`
}

func (p *VideoGenerationParser) ParseModel(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var req videoGenerationRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return ""
	}
	return req.Model
}

// ReplaceModel 替换请求体顶层 model；无需改写时原样返回入参 body
func (p *VideoGenerationParser) ReplaceModel(body []byte, name string) ([]byte, error) {
	return util.ReplaceTopLevelModel(body, name)
}

// ParseApiKey 从 Authorization 头提取 Bearer token
func (p *VideoGenerationParser) ParseApiKey(headers map[string][]string) string {
	return util.ExtractBearerToken(headers, HeaderAuthorization)
}

// ParseUsage 视频生成任务无同步 token 用量
func (p *VideoGenerationParser) ParseUsage(body []byte) (*Usage, error) {
	return nil, nil
}

// ParseStreamUsage 视频生成任务无流式 token 用量
func (p *VideoGenerationParser) ParseStreamUsage(body []byte) (*Usage, error) {
	return nil, nil
}
