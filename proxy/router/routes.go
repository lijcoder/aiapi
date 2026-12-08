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
//   - prefix：/proxy/:provider/ 之后的固定段（可含多段，如 video/generation），
//     同时用于从请求 URL 截出要发往上游的路径；
//   - path：prefix 之后的完整路径，可含单段 :param；
//   - format：写入日志、选择协议解析器的 format 常量；
//   - method：空字符串表示任意方法（保持“方法交给上游/协议判断”的原行为）。
type proxyRoute struct {
	method string
	prefix string
	path   string
	format string
	kind   routeKind
}

// proxyRoutes 是代理入口的唯一清单：新增/调整端点只改这里，并同步测试与文档。
// 未登记的任何 method + path 都会被 /proxy/* 兜底成 404，不会透传到上游。
var proxyRoutes = []proxyRoute{
	// OpenAI Chat Completions
	{prefix: "openai", path: "v1/chat/completions", format: parser.FormatOpenAI, kind: kindForward},
	{method: http.MethodGet, prefix: "openai", path: "v1/models", format: parser.FormatOpenAI, kind: kindModels},

	// OpenAI Responses
	{prefix: "openai-responses", path: "v1/responses", format: parser.FormatResponses, kind: kindForward},
	{method: http.MethodGet, prefix: "openai-responses", path: "v1/models", format: parser.FormatResponses, kind: kindModels},

	// Anthropic Messages
	{prefix: "anthropic", path: "v1/messages", format: parser.FormatAnthropic, kind: kindForward},
	{method: http.MethodGet, prefix: "anthropic", path: "v1/models", format: parser.FormatAnthropic, kind: kindModels},

	// Anthropic Files API（本地处理，不转发上游）
	{prefix: "anthropic", path: "v1/files", format: parser.FormatAnthropic, kind: kindFile},
	{prefix: "anthropic", path: "v1/files/:fileID", format: parser.FormatAnthropic, kind: kindFile},
	{prefix: "anthropic", path: "v1/files/:fileID/content", format: parser.FormatAnthropic, kind: kindFile},

	// 图片生成/编辑
	{prefix: "image", path: "v1/images/generations", format: parser.FormatImageGeneration, kind: kindImage},
	{prefix: "image", path: "v1/images/edits", format: parser.FormatImageGeneration, kind: kindImage},

	// 视频生成任务与状态查询
	{prefix: "video/generation", path: "v1/videos", format: parser.FormatVideoGeneration, kind: kindVideoGeneration},
	{prefix: "video/status", path: "v1/video/generations/:taskID", format: parser.FormatVideoGeneration, kind: kindVideoStatus},
}

// Register 在已建好的 /proxy group 上注册全路径路由与 404 兜底。
// 兜底必须注册在 group 上：frontend 的 SPA fallback（GET /*）最后注册，
// 没有它时未匹配的 GET 会返回 index.html 200。
func Register(g *echo.Group) {
	for _, r := range proxyRoutes {
		full := "/:provider/" + r.prefix + "/" + r.path
		h := handlerFor(r)
		if r.method == "" {
			g.Any(full, h)
			continue
		}
		g.Add(r.method, full, h)
	}
	g.Any("/*", notFoundProcess)
}

// handlerFor 把路由条目适配成 echo handler：只做框架参数提取与入口选择，
// 具体业务仍交给 proxy 的 Pipeline。
func handlerFor(r proxyRoute) echo.HandlerFunc {
	return func(c echo.Context) error {
		switch r.kind {
		case kindModels:
			req, err := buildProxyRequest(c, r.prefix, r.format)
			if err != nil {
				return err
			}
			return proxy.HandleModels(req)
		case kindFile:
			req, err := buildFileRequest(c, r.prefix, r.format)
			if err != nil {
				req.ParseErr = err
			}
			return proxy.HandleFile(req)
		case kindVideoGeneration:
			req, err := buildProxyRequest(c, r.prefix, r.format)
			if err != nil {
				return err
			}
			return proxy.HandleVideoGeneration(req)
		case kindVideoStatus:
			req, err := buildProxyRequest(c, r.prefix, r.format)
			if err != nil {
				return err
			}
			return proxy.HandleVideoStatus(req)
		default: // kindForward / kindImage
			req, err := buildProxyRequest(c, r.prefix, r.format)
			if err != nil {
				return err
			}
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
