// Package router 注册反向代理的 HTTP 路由，是代理链路的 echo 框架适配层
// （与 manager/router 同构：路由在业务自己的包下配置，framework 只建路由组）。
//
// 入口使用显式全路径白名单（见 routes.go）：只有登记过的 method + path 才会
// 进入代理链路，未识别地址统一返回 404，不再把任意路径透传到上游。
package router

import (
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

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
// format 是 parser.Format* 常量（选解析器、写日志）；urlPrefix 是 URL 中的协议段，
// 用于从请求 URL 截出真正要发往上游的路径。
func buildProxyRequest(c echo.Context, format, urlPrefix string) (types.ProxyRequest, error) {
	bodyBytes, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return types.ProxyRequest{}, err
	}
	return types.ProxyRequest{
		Format:    format,
		Provider:  c.Param("provider"),
		Method:    c.Request().Method,
		Path:      upstreamPath(c, urlPrefix),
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
// format / urlPrefix 由路由表给出；上传时统一解析一次 multipart。
func buildFileRequest(c echo.Context, format, urlPrefix string) (types.ProxyFileRequest, error) {
	req := types.ProxyFileRequest{
		Format:    format,
		Provider:  c.Param("provider"),
		Method:    c.Request().Method,
		Path:      upstreamPath(c, urlPrefix),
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

// upstreamPath 返回 /proxy/:provider/<urlPrefix>/ 之后的部分，作为上游路径。
// 显式路由没有通配参数，所以从请求 URL 截取；这里用解码后的 URL.Path，
// 使 URL 编码的完整外链文件 ID 解码后能直接交给文件解析器。
func upstreamPath(c echo.Context, urlPrefix string) string {
	root := "/proxy/" + c.Param("provider") + "/" + urlPrefix + "/"
	return strings.TrimPrefix(c.Request().URL.Path, root)
}
