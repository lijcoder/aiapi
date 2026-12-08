package proxy

import (
	"log/slog"

	"github.com/lijcoder/aiapi/parser"
	"github.com/lijcoder/aiapi/proxy/handler"
	"github.com/lijcoder/aiapi/proxy/types"
)

// FileHandlerFunc 文件接口管道处理函数。
type FileHandlerFunc func(ctx *types.FileContext)

// FilePipeline 文件接口的有序管道，与代理 Pipeline 同构：
// 遇错误中断，末尾统一写出协议错误，再执行 finally。
type FilePipeline struct {
	handlers  []FileHandlerFunc
	finally   []FileHandlerFunc
	errWriter func(*types.FileContext)
}

// NewFilePipeline 创建空管道。
func NewFilePipeline() *FilePipeline {
	return &FilePipeline{}
}

// AddLast 追加 handler 到管道末尾。
func (p *FilePipeline) AddLast(h FileHandlerFunc) *FilePipeline {
	p.handlers = append(p.handlers, h)
	return p
}

// AddFinally 追加始终执行的收尾 handler。
func (p *FilePipeline) AddFinally(h FileHandlerFunc) *FilePipeline {
	p.finally = append(p.finally, h)
	return p
}

// WithErrorWriter 替换错误响应写出函数（文件接口按协议形态输出）。
func (p *FilePipeline) WithErrorWriter(fn func(*types.FileContext)) *FilePipeline {
	p.errWriter = fn
	return p
}

// Execute 遍历执行 handler，遇错误终止后写出错误响应。
func (p *FilePipeline) Execute(ctx *types.FileContext) {
	for _, h := range p.handlers {
		h(ctx)
		if ctx.Err != nil {
			break
		}
	}
	if p.errWriter != nil {
		p.errWriter(ctx)
	}
	for _, f := range p.finally {
		f(ctx)
	}
}

// HandleFile 本地文件接口入口（由 /proxy/:provider/:format/v1/files* 路由进入）：
// 协议解析 → API Key 鉴权 → 上传/查询/下载/删除，全程本地处理，不转发上游。
func HandleFile(req types.ProxyFileRequest) error {
	ctx := types.NewFileContext(req, parser.GetFileParser(req.Format))

	NewFilePipeline().
		AddLast(handler.CheckFileProxyEnabled).
		AddLast(handler.ParseFileRequest).
		AddLast(handler.AuthKeyFile).
		AddLast(handler.DispatchFile).
		WithErrorWriter(handler.WriteFileError).
		Execute(ctx)

	logFileErrors(ctx)
	return nil
}

func logFileErrors(ctx *types.FileContext) {
	// 400 已在 setFileError 里带上下文记录，这里只汇总其余错误，避免重复。
	if ctx.Err != nil && ctx.Code != types.CodeBadRequest {
		slog.Error("file api request failed",
			"format", ctx.Format,
			"provider", ctx.ProviderType,
			"path", ctx.Path,
			"status", ctx.Code.HTTPStatus(),
			"err", ctx.ErrorMessage,
		)
	}
	for _, err := range ctx.OtherErrs {
		slog.Error("file api request error", "err", err)
	}
}
