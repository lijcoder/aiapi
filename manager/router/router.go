package router

import (
	"github.com/labstack/echo/v4"
	"github.com/lijcoder/aiapi/manager/base"
	"github.com/lijcoder/aiapi/manager/handler"
	"github.com/lijcoder/aiapi/manager/middleware"
)

// Register 在已建好的 /manager group 上注册后台管理子路由。
// 所有接口均为 POST，参数走 JSON body。
//   - login / refresh 不挂中间件（login 无需登录态；refresh 靠 refresh cookie，不走 access JWT）
//   - logout 挂 Auth（需登录态），不挂 Require（无需接口授权）
//   - 其余挂 Auth + Require（需登录态 + 接口授权）
func Register(g *echo.Group) {
	g.POST("/login", handler.Login)
	g.POST("/login/2fa", handler.Login2FA) // 登录第二步：凭 pending 票据 + TOTP 码，不挂 Auth
	g.POST("/refresh", handler.Refresh)

	g.Use(middleware.Auth)
	g.POST("/logout", handler.Logout)

	g.Use(middleware.Require)
	g.POST("/self", base.Wrap(handler.Self))
	g.POST("/recharge", base.Wrap(handler.Recharge))
	g.POST("/recharge/records", base.Wrap(handler.RechargeRecords))
	g.POST("/recharge/records/self", base.Wrap(handler.RechargeRecordsSelf))

	g.POST("/models", base.Wrap(handler.ListModels))

	g.POST("/apikeys/list/self", base.Wrap(handler.ListApiKeySelf))
	g.POST("/apikeys/create/self", base.Wrap(handler.CreateApiKeySelf))
	g.POST("/apikeys/toggle/self", base.Wrap(handler.ToggleApiKeySelf))
	g.POST("/apikeys/delete/self", base.Wrap(handler.DeleteApiKeySelf))
	g.POST("/apikeys/rename/self", base.Wrap(handler.RenameApiKeySelf))
	g.POST("/apikeys/budget/self", base.Wrap(handler.UpdateBudgetApiKeySelf))
	g.POST("/apikeys/reveal/self", base.Wrap(handler.RevealApiKeySelf))
	g.POST("/apikeys/models/get/self", base.Wrap(handler.GetApiKeyModelAccessSelf))
	g.POST("/apikeys/models/set/self", base.Wrap(handler.SetApiKeyModelAccessSelf))

	g.POST("/usage/stats/self", base.Wrap(handler.UsageStatsSelf))
	g.POST("/usage/filters/self", base.Wrap(handler.UsageFiltersSelf))

	// 图床（临时文件托管）：上传为 multipart，其余为 JSON
	g.POST("/files/upload/self", handler.UploadFileSelf)
	g.POST("/files/list/self", base.Wrap(handler.ListFilesSelf))
	g.POST("/files/delete/self", base.Wrap(handler.DeleteFileSelf))
	g.POST("/files/list", base.Wrap(handler.ListFilesAdmin))
	g.POST("/files/delete", base.Wrap(handler.DeleteFileAdmin))

	// 个人设置
	g.POST("/profile/update/self", base.Wrap(handler.UpdateProfileSelf))
	g.POST("/profile/password/self", base.Wrap(handler.UpdatePasswordSelf))

	// 两步验证（2FA）自助绑定 / 确认 / 关闭
	g.POST("/2fa/setup/self", base.Wrap(handler.Setup2FASelf))
	g.POST("/2fa/confirm/self", base.Wrap(handler.Confirm2FASelf))
	g.POST("/2fa/disable/self", base.Wrap(handler.Disable2FASelf))

	// 超管：用户管理
	g.POST("/users/list", base.Wrap(handler.ListUsers))
	g.POST("/users/get", base.Wrap(handler.GetUserAdmin))
	g.POST("/users/create", base.Wrap(handler.CreateUser))
	g.POST("/users/update", base.Wrap(handler.UpdateUser))
	g.POST("/users/toggle", base.Wrap(handler.ToggleUser))
	g.POST("/users/reset-password", base.Wrap(handler.ResetPassword))
	g.POST("/users/assign-roles", base.Wrap(handler.AssignRoles))
	g.POST("/roles/list", base.Wrap(handler.ListRoles))

	// 超管：Provider 管理
	g.POST("/providers/list", base.Wrap(handler.ListProviders))
	g.POST("/providers/create", base.Wrap(handler.CreateProvider))
	g.POST("/providers/update", base.Wrap(handler.UpdateProvider))
	g.POST("/providers/toggle", base.Wrap(handler.ToggleProvider))

	// 超管：模型管理
	g.POST("/models/list", base.Wrap(handler.ListModelsAdmin))
	g.POST("/models/create", base.Wrap(handler.CreateModel))
	g.POST("/models/update", base.Wrap(handler.UpdateModel))
	g.POST("/models/delete", base.Wrap(handler.DeleteModel))

	// 超管：管理指定用户的 API Key
	g.POST("/apikeys/list", base.Wrap(handler.ListApiKeyAdmin))
	g.POST("/apikeys/toggle", base.Wrap(handler.ToggleApiKeyAdmin))
	g.POST("/apikeys/delete", base.Wrap(handler.DeleteApiKeyAdmin))
	g.POST("/apikeys/rename", base.Wrap(handler.RenameApiKeyAdmin))
	g.POST("/apikeys/budget", base.Wrap(handler.UpdateBudgetApiKeyAdmin))
	g.POST("/apikeys/reveal", base.Wrap(handler.RevealApiKeyAdmin))
	g.POST("/apikeys/models/get", base.Wrap(handler.GetApiKeyModelAccessAdmin))
	g.POST("/apikeys/models/set", base.Wrap(handler.SetApiKeyModelAccessAdmin))

	// 超管：全平台充值流水
	g.POST("/recharge/records/list", base.Wrap(handler.ListRechargeRecords))

	// 超管：全局统计
	g.POST("/usage/stats", base.Wrap(handler.UsageStatsAdmin))
	g.POST("/usage/filters", base.Wrap(handler.UsageFiltersAdmin))

	// 超管：仪表盘
	g.POST("/dashboard", base.Wrap(handler.Dashboard))

	// 超管：系统配置
	g.POST("/settings/list", base.Wrap(handler.ListSettings))
	g.POST("/settings/update", base.Wrap(handler.UpdateSetting))

	// 超管：日志查询
	g.POST("/logs", base.Wrap(handler.Logs))
}
