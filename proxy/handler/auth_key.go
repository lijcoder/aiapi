package handler

import (
	"errors"

	"github.com/lijcoder/aiapi/log"
	"github.com/lijcoder/aiapi/proxy/types"
	"github.com/lijcoder/aiapi/service"
)

// AuthKey 校验 API Key 与关联用户状态，设置 ctx.UserID / ctx.ApiKeyID
func AuthKey(ctx *types.Context) {
	key, user, err := service.NewApiKeyService().Authenticate(ctx.ApiKey)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAPIKeyMissing):
			ctx.Err = log.WithStack(err)
			ctx.ErrorMessage = "missing api key"
			ctx.Code = types.CodeUnauthorized
		case errors.Is(err, service.ErrAPIKeyInvalid):
			ctx.Err = log.WithStack(err)
			ctx.ErrorMessage = "invalid api key"
			ctx.Code = types.CodeUnauthorized
		case errors.Is(err, service.ErrUserDisabled):
			ctx.Err = log.WithStack(err)
			ctx.ErrorMessage = "user is disabled"
			ctx.Code = types.CodeUnauthorized
		default:
			ctx.Err = log.WithStack(err)
			ctx.ErrorMessage = types.InternalServerError
			ctx.Code = types.CodeUnknown
		}
		return
	}
	ctx.UserID = user.ID
	ctx.ApiKeyID = key.ID
}
