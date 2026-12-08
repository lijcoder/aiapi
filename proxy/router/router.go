// Package router 注册反向代理的 HTTP 路由，是代理链路的 echo 框架适配层
// （与 manager/router 同构：路由在业务自己的包下配置，framework 只建路由组）。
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

// Register 在已建好的 /proxy group 上注册代理路由。
//   - GET /:provider/:format/v1/models：模型列表元数据端点（具体路由，静态段优先于通配符 *），
//     非 GET 的同路径请求不匹配此路由，落回通配路由按转发请求处理
//   - ANY /:provider/video/generation/*：视频生成（鉴权 + 模型/余额校验 + 改写 + 转发 + 日志）
//   - ANY /:provider/video/status/*：视频任务状态查询（鉴权 + 转发 + 日志，不校验模型与余额）
//   - ANY /:provider/:format/v1/files*：本地文件接口（按 format 选协议实现，不转发上游）
//   - ANY /:provider/:format/*：转发请求，透传到上游 Provider
func Register(g *echo.Group) {
	g.GET("/:provider/:format/v1/models", modelsProcess)
	g.Any("/:provider/video/generation/*", videoGenerationProcess)
	g.Any("/:provider/video/status/*", videoStatusProcess)
	// 文件接口：按协议前缀注册，具体路径优先于下面的 directProcess 通配路由。
	for _, prefix := range parser.FileRoutePrefixes() {
		g.Any("/:provider/:format/"+prefix, fileProcess)
		g.Any("/:provider/:format/"+prefix+"/*", fileProcess)
	}
	g.Any("/:provider/:format/*", directProcess)
}

func directProcess(c echo.Context) error {
	req, err := buildProxyRequest(c)
	if err != nil {
		return err
	}
	return proxy.Handle(req)
}

func modelsProcess(c echo.Context) error {
	req, err := buildProxyRequest(c)
	if err != nil {
		return err
	}
	// 具体路由无通配参数，路径即 v1/models（供日志记录）
	req.Path = "v1/models"
	return proxy.HandleModels(req)
}

func videoGenerationProcess(c echo.Context) error {
	req, err := buildProxyRequest(c)
	if err != nil {
		return err
	}
	req.Format = parser.FormatVideoGeneration
	return proxy.HandleVideoGeneration(req)
}

func videoStatusProcess(c echo.Context) error {
	req, err := buildProxyRequest(c)
	if err != nil {
		return err
	}
	req.Format = parser.FormatVideoGeneration
	return proxy.HandleVideoStatus(req)
}

// fileProcess 本地文件接口入口：format 决定协议实现，不转发上游。
func fileProcess(c echo.Context) error {
	fp := parser.GetFileParser(c.Param("format"))
	if fp == nil {
		return c.JSON(http.StatusNotFound, map[string]any{
			"type":  "error",
			"error": map[string]any{"type": "not_found_error", "message": "unsupported file api format"},
		})
	}
	req, err := buildFileRequest(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]any{
			"type":  "error",
			"error": map[string]any{"type": "invalid_request_error", "message": "invalid multipart form"},
		})
	}
	return proxy.HandleFile(req, fp)
}

// buildFileRequest 把 echo 请求翻译为文件接口请求：
// 路径取 /proxy/:provider/:format 之后的部分；上传时统一解析一次 multipart。
func buildFileRequest(c echo.Context) (types.ProxyFileRequest, error) {
	provider := c.Param("provider")
	format := c.Param("format")
	prefix := "/proxy/" + provider + "/" + format + "/"

	req := types.ProxyFileRequest{
		Format:    format,
		Provider:  provider,
		Method:    c.Request().Method,
		Path:      strings.TrimPrefix(c.Request().URL.Path, prefix),
		Query:     c.QueryParams(),
		Headers:   c.Request().Header,
		Writer:    NewEchoResponseWrite(c),
		StartTime: time.Now(),
		Ctx:       c.Request().Context(),
	}
	if c.Request().Method == http.MethodPost {
		if err := c.Request().ParseMultipartForm(32 << 20); err != nil {
			return types.ProxyFileRequest{}, err
		}
		req.Form = c.Request().MultipartForm.Value
		if files := c.Request().MultipartForm.File["file"]; len(files) > 0 {
			req.File = files[0]
		}
	}
	return req, nil
}

// buildProxyRequest 从 echo 上下文提取代理请求参数
func buildProxyRequest(c echo.Context) (types.ProxyRequest, error) {
	bodyBytes, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return types.ProxyRequest{}, err
	}
	return types.ProxyRequest{
		Format:    c.Param("format"),
		Provider:  c.Param("provider"),
		Method:    c.Request().Method,
		Path:      c.Param("*"),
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
