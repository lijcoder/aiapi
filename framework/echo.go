package framework

import (
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	filehostRouter "github.com/lijcoder/aiapi/filehost"
	managerRouter "github.com/lijcoder/aiapi/manager/router"
	proxyRouter "github.com/lijcoder/aiapi/proxy/router"
)

func EchoInit(e *echo.Echo) {
	e.Use(middleware.Recover())
	e.Use(middleware.BodyLimit("100M"))

	// 反向代理 API
	proxyGroup := e.Group("/proxy")
	proxyRouter.Register(proxyGroup)

	// 图床公开访问（无鉴权）。必须在 main.go 的 ServeFrontend 之前注册，
	// 否则 /i/:token 会被 SPA fallback 的 GET /* 接管。
	filehostRouter.Register(e)

	// 后台管理 API
	managerGroup := e.Group("/manager")
	managerRouter.Register(managerGroup)
}
