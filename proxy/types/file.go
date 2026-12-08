package types

import (
	"context"
	"mime/multipart"
	"time"

	"github.com/lijcoder/aiapi/parser"
)

// ProxyFileRequest 本地文件接口请求参数。
// 与 ProxyRequest 分开：文件接口不转发上游，请求里携带的是 multipart 文件而非完整 body。
type ProxyFileRequest struct {
	Format    string
	Provider  string
	Method    string
	Path      string                             // 去掉 /proxy/:provider/:format 后的部分，如 v1/files/xxx
	Files     map[string][]*multipart.FileHeader // multipart 文件字段原样保留，由协议选择
	Form      map[string][]string                // multipart 非文件字段
	Query     map[string][]string
	Headers   map[string][]string
	Writer    ProxyResponseWrite
	StartTime time.Time
	Ctx       context.Context
	// ParseErr 是框架适配层解析请求时的错误（如 multipart 非法），
	// 由 FilePipeline 的 ParseFileRequest 转成协议错误，不在路由层写响应。
	ParseErr error
}

// FileContext 文件接口管道上下文，承载鉴权、解析结果与响应状态。
type FileContext struct {
	P      parser.FileParser
	Writer ProxyResponseWrite

	Ctx                                context.Context
	Method, Path, Format, ProviderType string
	ApiKey                             string
	Files                              map[string][]*multipart.FileHeader
	Form                               map[string][]string
	Query                              map[string][]string
	Headers                            map[string][]string
	Op                                 parser.FileOp
	FileID                             string
	ParseErr                           error
	StartTime                          time.Time
	UserID                             int64
	ApiKeyID                           int64

	Err                error
	Code               BizCode
	ErrorMessage       string
	OtherErrs          []error
	ResponseStatusCode int
	ResponseCommitted  bool
}

// NewFileContext 创建文件接口管道上下文，协议解析器由编排层按 format 传入。
func NewFileContext(req ProxyFileRequest, p parser.FileParser) *FileContext {
	c := req.Ctx
	if c == nil {
		c = context.Background()
	}
	return &FileContext{
		P:            p,
		Writer:       req.Writer,
		Ctx:          c,
		Method:       req.Method,
		Path:         req.Path,
		Format:       req.Format,
		ProviderType: req.Provider,
		ApiKey:       "",
		Files:        req.Files,
		Form:         req.Form,
		Query:        req.Query,
		Headers:      req.Headers,
		ParseErr:     req.ParseErr,
		StartTime:    req.StartTime,
	}
}
