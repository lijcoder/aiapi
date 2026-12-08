package types

import (
	"context"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/lijcoder/aiapi/parser"
	"github.com/lijcoder/aiapi/store/model"
)

// ProxyResponseWrite 响应写入接口
type ProxyResponseWrite interface {
	Header() http.Header
	WriteStatusCode(statusCode int)
	Write(body []byte) (int, error)
}

// ProxyRequest 代理请求参数
type ProxyRequest struct {
	Format    string
	Provider  string
	Method    string
	Path      string
	Body      []byte
	Query     map[string][]string
	Writer    ProxyResponseWrite
	Headers   map[string][]string
	StartTime time.Time

	// File 是 multipart 上传的文件（仅文件 API 链路使用；转发链路为 nil）。
	File *multipart.FileHeader

	// Ctx 请求生命周期 context（标准库类型，与具体 HTTP 框架无关）。
	// 由框架适配层注入（如 echo 适配层传 c.Request().Context()），
	// 客户端断开时框架会取消它，proxy 用它取消发往上游的请求。
	// 允许为 nil（如单元测试），NewContext 会兜底为 context.Background()。
	Ctx context.Context
}

// Context 管道上下文，承载所有请求/响应状态
type Context struct {
	P      parser.Parser
	Writer ProxyResponseWrite

	Ctx                                context.Context // 请求生命周期 context（见 ProxyRequest.Ctx）
	Method, Path, Format, ProviderType string
	ApiKey                             string
	Body                               []byte
	Query                              map[string][]string
	OrigHeaders                        map[string][]string
	StartTime                          time.Time
	File                               *multipart.FileHeader
	FileID                             string
	UserID                             int64
	ApiKeyID                           int64
	UserUnlimited                      bool
	KeyUnlimited                       bool

	URL        string
	ReqHeaders map[string][]string
	Model      string       // 从请求体解析的模型名（始终有值）
	ModelInfo  *model.Model // 模型价格配置（Auth 校验后设置）
	HttpResp   *http.Response
	RespBody   []byte
	// ResponseStatusCode 是实际写给客户端的状态码；上游未建立连接时也可用于日志。
	ResponseStatusCode int
	Usage              *parser.Usage // 从响应解析的用量（仅在成功请求时有值）
	Stream             bool          // 上游是否返回 SSE
	// ResponseComplete 表示上游响应体已完整读到 EOF。只有完整响应才允许
	// 后续 ParseUsage/Record 消费，避免对半截流计费。
	ResponseComplete bool
	// ResponseCommitted 表示已向客户端写出响应状态。提交后发生传输错误时，
	// Pipeline 不能再补写错误 JSON。
	ResponseCommitted bool
	// FirstTokenMs 是流式请求从开始到上游响应体首次读到字节的耗时（毫秒）；非流式请求为 0。
	// LatencyMs 是从请求开始到响应转发完成的端到端耗时（毫秒）。
	FirstTokenMs       int64
	LatencyMs          int64
	firstTokenRecorded bool
	latencyRecorded    bool

	Err          error   // 系统错误（管道中断 + 内部日志）
	Code         BizCode // HTTP 状态码
	ErrorMessage string  // 返回给客户端的错误描述，为空时使用固定提示
	OtherErrs    []error // 非中断性错误（finally 阶段收集，仅用于日志）
}

// MarkFirstToken 记录首次收到上游响应字节的时间。
func (c *Context) MarkFirstToken(now time.Time) {
	if c.firstTokenRecorded {
		return
	}
	c.firstTokenRecorded = true
	if c.StartTime.IsZero() {
		return
	}
	c.FirstTokenMs = now.Sub(c.StartTime).Milliseconds()
	if c.FirstTokenMs < 0 {
		c.FirstTokenMs = 0
	}
}

// MarkLatency 记录请求端到端耗时；重复调用只保留首次收尾时间。
func (c *Context) MarkLatency(now time.Time) {
	if c.latencyRecorded {
		return
	}
	c.latencyRecorded = true
	if c.StartTime.IsZero() {
		return
	}
	c.LatencyMs = now.Sub(c.StartTime).Milliseconds()
	if c.LatencyMs < 0 {
		c.LatencyMs = 0
	}
}

// NewContext 创建管道上下文
func NewContext(req ProxyRequest, p parser.Parser) *Context {
	c := req.Ctx
	if c == nil {
		c = context.Background()
	}
	return &Context{
		P:            p,
		Ctx:          c,
		Writer:       req.Writer,
		Method:       req.Method,
		Path:         req.Path,
		Body:         req.Body,
		Query:        req.Query,
		Format:       req.Format,
		OrigHeaders:  req.Headers,
		StartTime:    req.StartTime,
		ProviderType: req.Provider,
		File:         req.File,
	}
}
