package router

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/lijcoder/aiapi/parser"
	"github.com/lijcoder/aiapi/proxy"
)

// routeKind 决定一条路由进入哪条 Pipeline。
type routeKind int

const (
	kindForward routeKind = iota
	kindModels
	kindFile
	kindImage
	kindVideoGeneration
	kindVideoStatus
)

// proxyRoute 是一条代理入口的全路径定义。
//   - method：显式 HTTP 方法，不提供“任意方法”；
//   - format：parser.Format* 常量，用于选择解析器与写日志；
//   - path：发往上游的完整路径，可含单段 :param；
//   - kind：目标链路；URL 前缀由 urlPrefix() 按 kind 派生。
type proxyRoute struct {
	method string
	format string
	path   string
	kind   routeKind
}

// proxyRoutes 是代理入口的唯一清单：新增/调整端点只改这里，并同步测试与文档。
// 未登记的任何 method + path 都会被 /proxy/* 兜底成 404，不会透传到上游。
var proxyRoutes = []proxyRoute{
	// OpenAI Chat Completions
	{method: http.MethodPost, format: parser.FormatOpenAI, path: "v1/chat/completions", kind: kindForward},
	{method: http.MethodGet, format: parser.FormatOpenAI, path: "v1/models", kind: kindModels},

	// OpenAI Responses
	{method: http.MethodPost, format: parser.FormatResponses, path: "v1/responses", kind: kindForward},
	{method: http.MethodGet, format: parser.FormatResponses, path: "v1/models", kind: kindModels},

	// Anthropic Messages
	{method: http.MethodPost, format: parser.FormatAnthropic, path: "v1/messages", kind: kindForward},
	{method: http.MethodGet, format: parser.FormatAnthropic, path: "v1/models", kind: kindModels},

	// Anthropic Files API（本地处理，不转发上游）
	{method: http.MethodPost, format: parser.FormatAnthropic, path: "v1/files", kind: kindFile},
	{method: http.MethodGet, format: parser.FormatAnthropic, path: "v1/files", kind: kindFile}, // 列表显式 404
	{method: http.MethodGet, format: parser.FormatAnthropic, path: "v1/files/:fileID", kind: kindFile},
	{method: http.MethodDelete, format: parser.FormatAnthropic, path: "v1/files/:fileID", kind: kindFile},
	{method: http.MethodGet, format: parser.FormatAnthropic, path: "v1/files/:fileID/content", kind: kindFile},

	// 图片生成/编辑
	{method: http.MethodPost, format: parser.FormatImageGeneration, path: "v1/images/generations", kind: kindImage},
	{method: http.MethodPost, format: parser.FormatImageGeneration, path: "v1/images/edits", kind: kindImage},

	// 视频生成任务与状态查询
	{method: http.MethodPost, format: parser.FormatVideoGeneration, path: "v1/videos", kind: kindVideoGeneration},
	{method: http.MethodGet, format: parser.FormatVideoGeneration, path: "v1/video/generations/:taskID", kind: kindVideoStatus},
}

// catchAllMethods 是 /proxy/* 404 兜底注册的方法集合。
// 兜底必须覆盖所有方法：GET 不能被 SPA fallback 接住，其它方法也要统一返回 JSON 404。
// 这里逐项列出而不用 g.Any，保持“方法显式登记”的约定。
var catchAllMethods = []string{
	http.MethodConnect,
	http.MethodDelete,
	http.MethodGet,
	http.MethodHead,
	http.MethodOptions,
	http.MethodPatch,
	http.MethodPost,
	http.MethodPut,
	http.MethodTrace,
}

// Register 在已建好的 /proxy group 上注册全路径路由与 404 兜底。
// 兜底必须注册在 group 上：frontend 的 SPA fallback（GET /*）最后注册，
// 没有它时未匹配的 GET 会返回 index.html 200。
func Register(g *echo.Group) {
	for _, r := range proxyRoutes {
		g.Add(r.method, "/:provider/"+r.urlPrefix()+"/"+r.path, handlerFor(r))
	}
	for _, method := range catchAllMethods {
		g.Add(method, "/*", notFoundProcess)
	}
}

// urlPrefix 返回 /proxy/:provider/ 之后的 URL 前缀。
// LLM 与文件协议直接使用 format；图片/视频的 URL 段（image、video/...）
// 与 parser 常量（image-generation、video-generation）不同，按 kind 派生。
func (r proxyRoute) urlPrefix() string {
	switch r.kind {
	case kindImage:
		return "image"
	case kindVideoGeneration:
		return "video/generation"
	case kindVideoStatus:
		return "video/status"
	default:
		return r.format
	}
}

// handlerFor 把路由条目适配成 echo handler：只做框架参数提取与入口选择，
// 具体业务仍交给 proxy 的 Pipeline。
func handlerFor(r proxyRoute) echo.HandlerFunc {
	return func(c echo.Context) error {
		if r.kind == kindFile {
			req, err := buildFileRequest(c, r.format, r.urlPrefix())
			if err != nil {
				req.ParseErr = err
			}
			return proxy.HandleFile(req)
		}

		req, err := buildProxyRequest(c, r.format, r.urlPrefix())
		if err != nil {
			return err
		}
		switch r.kind {
		case kindModels:
			return proxy.HandleModels(req)
		case kindVideoGeneration:
			return proxy.HandleVideoGeneration(req)
		case kindVideoStatus:
			return proxy.HandleVideoStatus(req)
		default: // kindForward / kindImage
			return proxy.Handle(req)
		}
	}
}

// notFoundProcess 是 /proxy 的终止兜底：未登记路径返回 404，
// 不鉴权、不访问上游、不写 request_logs。
func notFoundProcess(c echo.Context) error {
	return c.JSON(http.StatusNotFound, map[string]any{
		"error": map[string]any{"message": "not found"},
	})
}
