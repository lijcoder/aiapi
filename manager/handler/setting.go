package handler

import (
	"context"
	"errors"
	"log/slog"

	"github.com/lijcoder/aiapi/manager/base"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store/model"
)

// UpdateSettingReq 更新系统配置请求
type UpdateSettingReq struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ListSettings 查询全部系统配置（超管）
func ListSettings(ctx context.Context) ([]model.SystemSetting, *base.BizError) {
	items, err := service.NewSettingService().List()
	if err != nil {
		slog.Error("[Setting] list failed", "err", err)
		return nil, base.ErrInternal
	}
	return items, nil
}

// UpdateSetting 更新指定系统配置（超管）
func UpdateSetting(ctx context.Context, req *UpdateSettingReq) (*model.SystemSetting, *base.BizError) {
	updated, err := service.NewSettingService().Update(req.Key, req.Value)
	if err != nil {
		if errors.Is(err, service.ErrSettingNotFound) {
			return nil, base.ErrNotFound("配置项不存在")
		}
		if service.IsSettingValidationError(err) {
			return nil, base.ErrBadReq(err.Error())
		}
		slog.Error("[Setting] update failed", "key", req.Key, "err", err)
		return nil, base.ErrInternal
	}
	return updated, nil
}
