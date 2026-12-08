// Package filesapi 提供 Anthropic Files API 形态的本地文件托管端点。
//
// 文件仍存入图床（files 表 + 本地磁盘），与 /i/<token> 共用同一份数据与 TTL；
// 响应里的 id 是外链 URL，客户端/LLM 可直接 GET 该 URL 取内容。
// 鉴权复用代理链路的 API Key 校验（x-api-key 优先，Authorization: Bearer 兜底）。
package filesapi

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/lijcoder/aiapi/proxy/router"
	"github.com/lijcoder/aiapi/proxy/types"
)

// Register 注册 Anthropic Files API 兼容端点。
// 必须在 ServeFrontend 注册 GET /* 之前调用，否则会被 SPA fallback 接管。
func Register(e *echo.Echo) {
	g := e.Group("/anthropic/v1/files")
	g.POST("", upload)
	g.GET("", listNotSupported)
	g.GET("/*", getFile)
	g.DELETE("/*", deleteFileHandler)
}

func upload(c echo.Context) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return writeAnthropicErrorResponse(c, http.StatusBadRequest, "file is required")
	}
	req := newProxyRequest(c)
	req.File = fh
	handle(req)
	return nil
}

func getFile(c echo.Context) error {
	handle(newProxyRequest(c))
	return nil
}

func deleteFileHandler(c echo.Context) error {
	handle(newProxyRequest(c))
	return nil
}

// listNotSupported 显式拒绝列表端点：不注册会被 GET /* 返回 200 的 HTML。
func listNotSupported(c echo.Context) error {
	return writeAnthropicErrorResponse(c, http.StatusNotFound, "list files is not supported")
}

func writeAnthropicErrorResponse(c echo.Context, status int, message string) error {
	return c.JSON(status, newAnthropicError(status, message))
}

func newProxyRequest(c echo.Context) types.ProxyRequest {
	return types.ProxyRequest{
		Method:    c.Request().Method,
		Path:      c.Param("*"),
		Headers:   c.Request().Header,
		Query:     c.QueryParams(),
		Writer:    router.NewEchoResponseWrite(c),
		StartTime: time.Now(),
		Ctx:       c.Request().Context(),
	}
}
