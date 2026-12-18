// Package filehost 提供图床的公开访问路由。
//
// 公开读不经过 /manager 鉴权：访问凭据就是不可枚举的随机 token。
// 路由必须在 ServeFrontend 注册 GET /* 之前注册，否则会被 SPA fallback 接管。
package filehost

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/lijcoder/aiapi/service"
)

// Register 注册图床公开访问路由。
func Register(e *echo.Echo) {
	e.GET("/i/:token", publicFile)
}

// publicFile 公开读取图片或视频。token 非法、记录不存在、已过期、物理文件缺失一律 404。
func publicFile(c echo.Context) error {
	item, f, err := service.NewFileHostService().Open(c.Param("token"))
	if err != nil {
		if errors.Is(err, service.ErrFileNotFound) {
			return c.NoContent(http.StatusNotFound)
		}
		slog.Error("[FileHost] public read failed", "token", c.Param("token"), "err", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	defer f.Close()

	h := c.Response().Header()
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", `inline; filename="`+item.Token+"."+item.Ext+`"`)
	h.Set("Content-Type", item.Mime)

	http.ServeContent(c.Response(), c.Request(), item.Token+"."+item.Ext, item.CreatedAt, f)
	return nil
}
