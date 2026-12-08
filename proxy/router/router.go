// Package router 注册反向代理的 HTTP 路由，是代理链路的 echo 框架适配层
// （与 manager/router 同构：路由在业务自己的包下配置，framework 只建路由组）。
//
// 入口使用显式全路径白名单（见下方 proxyRoutes）：只有登记过的 method + path
// 才会进入代理链路，未识别地址统一返回 404，不再把任意路径透传到上游。
package router

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/lijcoder/aiapi/parser"
	"github.com/lijcoder/aiapi/proxy"
	"github.com/lijcoder/aiapi/proxy/types"
)

// EchoResponseWrite 把 echo 响应适配到 proxy 的 ProxyResponseWrite 接口。
// 导出给其它本地处理链路复用（如 Anthropic Files API）。
type EchoResponseWrite struct {
	e echo.Context
}

// NewEchoResponseWrite 创建 echo 响应适配器。
func NewEchoResponseWrite(e echo.Context) *EchoResponseWrite {
	return &EchoResponseWrite{e: e}
}

func (w *EchoResponseWrite) Header() http.Header {
	return w.e.Response().Header()
}

func (w *EchoResponseWrite) WriteStatusCode(statusCode int) {
	w.e.Response().WriteHeader(statusCode)
}

func (w *EchoResponseWrite) Write(body []byte) (int, error) {
	n, err := w.e.Response().Writer.Write(body)
	if err != nil {
		return n, err
	}
	if flusher, ok := w.e.Response().Writer.(http.Flusher); ok {
		flusher.Flush()
	}
	return n, nil
}

// buildProxyRequest 从 echo 上下文提取代理请求参数。
// format 是 parser.Format* 常量，同时是 URL 中的协议段；上游路径取它之后的部分。
func buildProxyRequest(c echo.Context, format string) (types.ProxyRequest, error) {
	bodyBytes, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return types.ProxyRequest{}, err
	}
	return types.ProxyRequest{
		Format:    format,
		Provider:  c.Param("provider"),
		Method:    c.Request().Method,
		Path:      upstreamPath(c, format),
		Body:      bodyBytes,
		Query:     c.QueryParams(),
		Writer:    NewEchoResponseWrite(c),
		Headers:   c.Request().Header,
		StartTime: time.Now(),
		// 框架适配：从 echo 提取标准库 context 注入 proxy 层。
		// 客户端断开时 echo/http.Server 会取消它，proxy 据此取消上游请求。
		// 对接其他框架时，在对应适配层提供同样的 context 即可。
		Ctx: c.Request().Context(),
	}, nil
}

// buildFileRequest 把 echo 请求翻译为文件接口请求。
// format 由路由表给出，同时是 URL 中的协议段；上传时统一解析一次 multipart。
func buildFileRequest(c echo.Context, format string) (types.ProxyFileRequest, error) {
	req := types.ProxyFileRequest{
		Format:    format,
		Provider:  c.Param("provider"),
		Method:    c.Request().Method,
		Path:      upstreamPath(c, format),
		Query:     c.QueryParams(),
		Headers:   c.Request().Header,
		Writer:    NewEchoResponseWrite(c),
		StartTime: time.Now(),
		Ctx:       c.Request().Context(),
	}
	if c.Request().Method == http.MethodPost {
		if err := c.Request().ParseMultipartForm(32 << 20); err != nil {
			return req, err
		}
		req.Form = c.Request().MultipartForm.Value
		req.Files = c.Request().MultipartForm.File
	}
	return req, nil
}

// upstreamPath 返回 /proxy/:provider/<format>/ 之后的部分，作为上游路径。
// 显式路由没有通配参数，所以从请求 URL 截取；这里用解码后的 URL.Path，
// 使 URL 编码的完整外链文件 ID 解码后能直接交给文件解析器。
func upstreamPath(c echo.Context, format string) string {
	root := "/proxy/" + c.Param("provider") + "/" + format + "/"
	return strings.TrimPrefix(c.Request().URL.Path, root)
}

// routeHandler 是确定性入口的处理函数；format 是该入口的 parser.Format* 常量。
type routeHandler func(c echo.Context, format string) error

// proxyRoute 是一条代理入口的全路径定义。
//   - method：显式 HTTP 方法，不提供“任意方法”；
//   - format：parser.Format* 常量，同时作为 /proxy/:provider/ 之后的 URL 前缀；
//   - path：发往上游的完整路径，可含单段 :param；
//   - handler：该入口自己的处理函数，新增类型只需新增 handler 与路由条目。
type proxyRoute struct {
	method  string
	format  string
	path    string
	handler routeHandler
}

// proxyRoutes 是代理入口的唯一清单：新增/调整端点只改这里，并同步测试与文档。
// 未登记的任何 method + path 都会被 /proxy/* 兜底成 404，不会透传到上游。
var proxyRoutes = []proxyRoute{
	// OpenAI Chat Completions
	{method: http.MethodPost, format: parser.FormatOpenAI, path: "v1/chat/completions", handler: forwardProcess},
	{method: http.MethodGet, format: parser.FormatOpenAI, path: "v1/models", handler: modelsProcess},

	// OpenAI Responses
	{method: http.MethodPost, format: parser.FormatResponses, path: "v1/responses", handler: forwardProcess},
	{method: http.MethodGet, format: parser.FormatResponses, path: "v1/models", handler: modelsProcess},

	// Anthropic Messages
	{method: http.MethodPost, format: parser.FormatAnthropic, path: "v1/messages", handler: forwardProcess},
	{method: http.MethodGet, format: parser.FormatAnthropic, path: "v1/models", handler: modelsProcess},

	// Anthropic Files API（本地处理，不转发上游）
	{method: http.MethodPost, format: parser.FormatAnthropic, path: "v1/files", handler: fileProcess},
	{method: http.MethodGet, format: parser.FormatAnthropic, path: "v1/files", handler: fileProcess}, // 列表显式 404
	// fileID 可能是完整外链（含 /），只能用尾部 * 捕获；解析器仍会校验 ID，未知 ID 返回 404。
	{method: http.MethodGet, format: parser.FormatAnthropic, path: "v1/files/*", handler: fileProcess},
	{method: http.MethodDelete, format: parser.FormatAnthropic, path: "v1/files/*", handler: fileProcess},

	// 图片生成/编辑（与普通转发共用完整链路）
	{method: http.MethodPost, format: parser.FormatImageGeneration, path: "v1/images/generations", handler: forwardProcess},
	{method: http.MethodPost, format: parser.FormatImageGeneration, path: "v1/images/edits", handler: forwardProcess},

	// 视频生成任务与状态查询（各自独立链路）
	{method: http.MethodPost, format: parser.FormatVideoGeneration, path: "v1/videos", handler: videoGenerationProcess},
	{method: http.MethodGet, format: parser.FormatVideoGeneration, path: "v1/video/generations/:taskID", handler: videoStatusProcess},
}

// Register 在已建好的 /proxy group 上注册全路径路由与 404 兜底。
// 兜底必须注册在 group 上：frontend 的 SPA fallback（GET /*）最后注册，
// 没有它时未匹配的 GET 会返回 index.html 200。
func Register(g *echo.Group) {
	for _, r := range proxyRoutes {
		route := r
		g.Add(route.method, "/:provider/"+route.format+"/"+route.path, func(c echo.Context) error {
			return route.handler(c, route.format)
		})
	}
	// 兜底不是确定性入口，用 Any 覆盖所有方法即可；确定性路由仍在上面逐条声明 method。
	g.Any("/*", notFoundProcess)
}

// forwardProcess 普通转发入口：完整转发链路（含用量、计费、日志）。
func forwardProcess(c echo.Context, format string) error {
	req, err := buildProxyRequest(c, format)
	if err != nil {
		return err
	}
	return proxy.Handle(req)
}

// modelsProcess 模型列表元数据入口：本地响应，不访问上游、不计费、不写请求日志。
func modelsProcess(c echo.Context, format string) error {
	req, err := buildProxyRequest(c, format)
	if err != nil {
		return err
	}
	return proxy.HandleModels(req)
}

// videoGenerationProcess 视频生成入口：校验模型/余额、改写模型后透传，不解析 token 用量。
func videoGenerationProcess(c echo.Context, format string) error {
	req, err := buildProxyRequest(c, format)
	if err != nil {
		return err
	}
	return proxy.HandleVideoGeneration(req)
}

// videoStatusProcess 视频状态查询入口：只校验 Key 并透传，不校验模型/余额。
func videoStatusProcess(c echo.Context, format string) error {
	req, err := buildProxyRequest(c, format)
	if err != nil {
		return err
	}
	return proxy.HandleVideoStatus(req)
}

// fileProcess 本地文件接口入口：只做框架适配，协议与文件校验在 FilePipeline 里完成。
func fileProcess(c echo.Context, format string) error {
	req, err := buildFileRequest(c, format)
	if err != nil {
		req.ParseErr = err
	}
	return proxy.HandleFile(req)
}

// notFoundProcess 是 /proxy 的终止兜底：未登记路径返回 404，
// 不鉴权、不访问上游、不写 request_logs。
func notFoundProcess(c echo.Context) error {
	return c.JSON(http.StatusNotFound, map[string]any{
		"error": map[string]any{"message": "not found"},
	})
}
