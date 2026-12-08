package proxy

import (
	"encoding/json"

	"github.com/lijcoder/aiapi/proxy/types"
)

// HandlerFunc 管道处理函数
type HandlerFunc func(ctx *types.Context)

// Pipeline 有序管道
type Pipeline struct {
	handlers  []HandlerFunc
	finally   []HandlerFunc
	errWriter func(*types.Context)
}

// NewPipeline 创建空管道
func NewPipeline() *Pipeline {
	return &Pipeline{}
}

// AddLast 追加 handler 到管道末尾
func (p *Pipeline) AddLast(h HandlerFunc) *Pipeline {
	p.handlers = append(p.handlers, h)
	return p
}

// AddFinally 追加始终执行的收尾 handler（不受中断影响）
func (p *Pipeline) AddFinally(h HandlerFunc) *Pipeline {
	p.finally = append(p.finally, h)
	return p
}

// WithErrorWriter 替换默认的错误响应写出函数。默认输出 {"error":{"message":"..."}}；
// 文件 API 等非代理链路用它输出各自协议的错误形态。
func (p *Pipeline) WithErrorWriter(fn func(*types.Context)) *Pipeline {
	p.errWriter = fn
	return p
}

// Execute 遍历执行所有 handler，遇错误终止
func (p *Pipeline) Execute(ctx *types.Context) {
	for _, h := range p.handlers {
		h(ctx)
		if ctx.Err != nil {
			break
		}
	}

	if p.errWriter != nil {
		p.errWriter(ctx)
	} else {
		p.writeError(ctx)
	}
	for _, f := range p.finally {
		f(ctx)
	}
}

// writeError 将错误转为 HTTP 响应
func (p *Pipeline) writeError(ctx *types.Context) {
	if ctx.Err == nil {
		return
	}

	// 兜底：Handler 只设了 Err 没设 Code 时给默认值
	if ctx.Code.IsZero() {
		ctx.Code = types.CodeUnknown
	}
	if ctx.ResponseCommitted {
		return
	}

	// 返回给客户端的消息：优先用 Message，没有则用固定提示
	msg := ctx.ErrorMessage
	if msg == "" {
		msg = types.InternalServerError
	}

	// 用 json.Marshal 而非 Sprintf 拼接：msg 含引号/反斜杠/控制字符时
	// 手写拼接会生成非法 JSON（如错误信息里带模型名、SQL 片段）
	body, err := json.Marshal(map[string]any{
		"error": map[string]any{"message": msg},
	})
	if err != nil {
		// 理论上 map 不会序列化失败，兜底给一个静态 body
		body = []byte(`{"error":{"message":"internal server error"}}`)
	}
	ctx.Writer.Header().Set("Content-Type", "application/json")
	ctx.Writer.WriteStatusCode(ctx.Code.HTTPStatus())
	ctx.ResponseStatusCode = ctx.Code.HTTPStatus()
	ctx.ResponseCommitted = true
	ctx.RespBody = body
	ctx.Writer.Write(body)
}
