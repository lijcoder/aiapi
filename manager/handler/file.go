package handler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/lijcoder/aiapi/manager/base"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

// ===== 响应结构 =====

// fileItem 图床文件的对外字段。URL 由后端按配置的外链前缀拼好，前端直接复制。
type fileItem struct {
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	Token     string    `json:"token"`
	Mime      string    `json:"mime"`
	Size      int64     `json:"size"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	OwnerID   int64     `json:"owner_id,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

func toFileItem(item *model.File, publicBase string) fileItem {
	return fileItem{
		ID:        item.ID,
		URL:       publicBase + "/i/" + item.Token,
		Token:     item.Token,
		Mime:      item.Mime,
		Size:      item.Size,
		Width:     item.Width,
		Height:    item.Height,
		OwnerID:   item.OwnerID,
		ExpiresAt: item.ExpiresAt,
		CreatedAt: item.CreatedAt,
	}
}

type uploadFileResp struct {
	Item         fileItem `json:"item"`
	UsedBytes    int64    `json:"used_bytes"`
	QuotaBytes   int64    `json:"quota_bytes"`
	TTLHours     int      `json:"ttl_hours"`
	MaxSizeBytes int64    `json:"max_size_bytes"`
}

// ===== 上传（multipart，手写适配） =====

// UploadFileSelf 上传一张图片。字段名 file，multipart/form-data。
// 这是 /manager 下唯一的 multipart 接口：base.Wrap 用 JSON 绑定请求体，不能复用，
// 因此直接写成 echo.HandlerFunc，失败时用 base.Fail 输出统一 envelope。
func UploadFileSelf(c echo.Context) error {
	user := base.CurrentUser(c.Request().Context())
	if user == nil {
		return base.Fail(c, base.CodeUnauthorized, "未登录或登录已过期")
	}

	fh, err := c.FormFile("file")
	if err != nil {
		slog.Warn("[FileHost] upload rejected", "user_id", user.ID, "reason", "missing file", "err", err)
		return base.Fail(c, base.CodeBadRequest, "请选择要上传的图片文件")
	}
	f, err := fh.Open()
	if err != nil {
		slog.Warn("[FileHost] upload rejected", "user_id", user.ID, "filename", fh.Filename, "err", err)
		return base.Fail(c, base.CodeBadRequest, "读取上传文件失败")
	}
	defer f.Close()

	svc := service.NewFileHostService()
	item, err := svc.Upload(user.ID, f)
	if err != nil {
		if isFileUploadClientError(err) {
			slog.Warn("[FileHost] upload rejected", "user_id", user.ID, "filename", fh.Filename, "err", err)
		}
		switch {
		case errors.Is(err, service.ErrFileHostDisabled):
			return base.Fail(c, base.CodeBadRequest, "图床未启用")
		case errors.Is(err, service.ErrFileTooLarge):
			return base.Fail(c, base.CodeBadRequest, "图片超过大小上限")
		case errors.Is(err, service.ErrFileUnsupported):
			return base.Fail(c, base.CodeBadRequest, "仅支持 PNG / JPEG / GIF 图片")
		case errors.Is(err, service.ErrFileQuotaExceeded):
			return base.Fail(c, base.CodeBadRequest, "存储空间不足，请删除旧图片后重试")
		default:
			slog.Error("[FileHost] upload failed", "user_id", user.ID, "err", err)
			return base.Fail(c, base.CodeUnknown, "系统繁忙，请稍后重试")
		}
	}

	status, err := svc.Status(user.ID)
	if err != nil {
		slog.Error("[FileHost] status after upload failed", "user_id", user.ID, "err", err)
		return base.Fail(c, base.CodeUnknown, "系统繁忙，请稍后重试")
	}
	return base.Ok(c, &uploadFileResp{
		Item:         toFileItem(item, status.PublicBase),
		UsedBytes:    status.UsedBytes,
		QuotaBytes:   status.QuotaBytes,
		TTLHours:     status.TTLHours,
		MaxSizeBytes: status.MaxSizeBytes,
	})
}

// ===== 列表 =====

type listFilesReq struct {
	UserID int64 `json:"user_id"` // 仅超管接口使用：0=全部
	base.PageReq
}

type listFilesResp struct {
	Items        []fileItem `json:"items"`
	Total        int64      `json:"total"`
	Page         int        `json:"page"`
	PageSize     int        `json:"page_size"`
	UsedBytes    int64      `json:"used_bytes"`
	QuotaBytes   int64      `json:"quota_bytes"`
	TTLHours     int        `json:"ttl_hours"`
	MaxSizeBytes int64      `json:"max_size_bytes"`
}

// ListFilesSelf 查询自己的图床文件（分页，只含未过期记录）。
func ListFilesSelf(ctx context.Context, req *listFilesReq) (*listFilesResp, *base.BizError) {
	cur := base.CurrentUser(ctx)
	if cur == nil {
		return nil, base.NewBizError(base.CodeUnauthorized, "未登录或登录已过期")
	}
	return listFilesFor(cur.ID, req.Page, req.PageSize)
}

// ListFilesAdmin 查询全部用户的图床文件；user_id > 0 时只看指定用户。
func ListFilesAdmin(ctx context.Context, req *listFilesReq) (*listFilesResp, *base.BizError) {
	if req.UserID > 0 {
		return listFilesFor(req.UserID, req.Page, req.PageSize)
	}
	pc := &store.PageContext{Page: req.Page, PageSize: req.PageSize}
	items, err := store.C().SetPage(pc).File().ListAll()
	if err != nil {
		slog.Error("[FileHost] list all failed", "err", err)
		return nil, base.ErrInternal
	}
	status, err := service.NewFileHostService().Status(0)
	if err != nil {
		slog.Error("[FileHost] status failed", "err", err)
		return nil, base.ErrInternal
	}
	out := make([]fileItem, 0, len(items))
	for i := range items {
		out = append(out, toFileItem(&items[i], status.PublicBase))
	}
	return &listFilesResp{
		Items:        out,
		Total:        pc.Total,
		Page:         pc.Page,
		PageSize:     pc.PageSize,
		TTLHours:     status.TTLHours,
		MaxSizeBytes: status.MaxSizeBytes,
	}, nil
}

func listFilesFor(ownerID int64, page, pageSize int) (*listFilesResp, *base.BizError) {
	pc := &store.PageContext{Page: page, PageSize: pageSize}
	items, err := store.C().SetPage(pc).File().ListByOwner(ownerID)
	if err != nil {
		slog.Error("[FileHost] list failed", "user_id", ownerID, "err", err)
		return nil, base.ErrInternal
	}
	status, err := service.NewFileHostService().Status(ownerID)
	if err != nil {
		slog.Error("[FileHost] status failed", "user_id", ownerID, "err", err)
		return nil, base.ErrInternal
	}
	out := make([]fileItem, 0, len(items))
	for i := range items {
		out = append(out, toFileItem(&items[i], status.PublicBase))
	}
	return &listFilesResp{
		Items:        out,
		Total:        pc.Total,
		Page:         pc.Page,
		PageSize:     pc.PageSize,
		UsedBytes:    status.UsedBytes,
		QuotaBytes:   status.QuotaBytes,
		TTLHours:     status.TTLHours,
		MaxSizeBytes: status.MaxSizeBytes,
	}, nil
}

// ===== 删除 =====

type deleteFileReq struct {
	ID int64 `json:"id"`
}

// DeleteFileSelf 删除自己的图片。
func DeleteFileSelf(ctx context.Context, req *deleteFileReq) (*struct{}, *base.BizError) {
	cur := base.CurrentUser(ctx)
	if cur == nil {
		return nil, base.NewBizError(base.CodeUnauthorized, "未登录或登录已过期")
	}
	if err := service.NewFileHostService().Delete(req.ID, cur.ID); err != nil {
		return nil, fileHostBizError(err, "delete self", req.ID)
	}
	return &struct{}{}, nil
}

// DeleteFileAdmin 删除指定图片（超管，不限制归属）。
func DeleteFileAdmin(ctx context.Context, req *deleteFileReq) (*struct{}, *base.BizError) {
	if err := service.NewFileHostService().Delete(req.ID, 0); err != nil {
		return nil, fileHostBizError(err, "delete admin", req.ID)
	}
	return &struct{}{}, nil
}

func fileHostBizError(err error, action string, id int64) *base.BizError {
	switch {
	case errors.Is(err, service.ErrFileNotFound):
		return base.ErrNotFound("文件不存在")
	case errors.Is(err, service.ErrFileQuotaExceeded):
		slog.Warn("[FileHost] "+action+" rejected", "id", id, "err", err)
		return base.ErrBadReq("存储空间不足")
	default:
		slog.Error("[FileHost] "+action+" failed", "id", id, "err", err)
		return base.ErrInternal
	}
}

func isFileUploadClientError(err error) bool {
	return errors.Is(err, service.ErrFileHostDisabled) ||
		errors.Is(err, service.ErrFileTooLarge) ||
		errors.Is(err, service.ErrFileUnsupported) ||
		errors.Is(err, service.ErrFileQuotaExceeded)
}
