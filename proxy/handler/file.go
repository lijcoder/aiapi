package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/lijcoder/aiapi/parser"
	"github.com/lijcoder/aiapi/proxy/types"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store/model"
)

// ParseFileRequest 提取 API Key 并按当前协议解析文件端点与操作。
func ParseFileRequest(ctx *types.FileContext) {
	if ctx.ParseErr != nil {
		setFileErrorCause(ctx, types.CodeBadRequest, "invalid multipart form", ctx.ParseErr)
		return
	}
	if ctx.P == nil {
		setFileError(ctx, types.CodeNotFound, "unsupported file api format")
		return
	}
	ctx.ApiKey = ctx.P.ParseAPIKey(ctx.Headers)
	op, fileID, ok := ctx.P.ParseFileRequest(ctx.Method, ctx.Path)
	if !ok {
		setFileError(ctx, types.CodeNotFound, "not found")
		return
	}
	ctx.Op = op
	ctx.FileID = fileID
}

// AuthKeyFile 校验 API Key 与关联用户状态，设置 ctx.UserID / ctx.ApiKeyID。
// 与代理链路的 AuthKey 共用 service.ApiKeyService.Authenticate 的判定与文案。
func AuthKeyFile(ctx *types.FileContext) {
	key, user, err := service.NewApiKeyService().Authenticate(ctx.ApiKey)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAPIKeyMissing):
			setFileError(ctx, types.CodeUnauthorized, "missing api key")
		case errors.Is(err, service.ErrAPIKeyInvalid):
			setFileError(ctx, types.CodeUnauthorized, "invalid api key")
		case errors.Is(err, service.ErrUserDisabled):
			setFileError(ctx, types.CodeUnauthorized, "user is disabled")
		default:
			slog.Error("[FileAPI] authenticate failed", "err", err)
			setFileError(ctx, types.CodeUnknown, types.InternalServerError)
		}
		return
	}
	ctx.UserID = user.ID
	ctx.ApiKeyID = key.ID
}

// CheckFileProxyEnabled 是 /proxy 文件接口的总开关：关闭时所有文件操作统一返回 404。
func CheckFileProxyEnabled(ctx *types.FileContext) {
	enabled, err := service.NewFileHostService().ProxyFileEnabled()
	if err != nil {
		slog.Error("[FileAPI] load proxy file switch failed", "err", err)
		setFileError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	if !enabled {
		setFileError(ctx, types.CodeNotFound, "not found")
	}
}

// DispatchFile 按操作分发：上传、查询元数据、下载内容、删除；列表统一 404。
func DispatchFile(ctx *types.FileContext) {
	svc := service.NewFileHostService()
	switch ctx.Op {
	case parser.FileOpUpload:
		uploadFile(ctx, svc)
	case parser.FileOpRetrieve:
		retrieveFile(ctx, svc)
	case parser.FileOpDownload:
		downloadFile(ctx, svc)
	case parser.FileOpDelete:
		deleteFile(ctx, svc)
	case parser.FileOpList:
		setFileError(ctx, types.CodeNotFound, "list files is not supported")
	default:
		setFileError(ctx, types.CodeNotFound, "not found")
	}
}

func uploadFile(ctx *types.FileContext, svc *service.FileHostService) {
	fileHeader, err := ctx.P.ParseUpload(&parser.FileUpload{
		Form:  ctx.Form,
		Files: ctx.Files,
		Query: ctx.Query,
	})
	if err != nil {
		setFileError(ctx, types.CodeBadRequest, err.Error())
		return
	}
	base, err := svc.PublicBase()
	if err != nil {
		slog.Error("[FileAPI] load config failed", "err", err)
		setFileError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	if base == "" {
		setFileErrorCause(ctx, types.CodeBadRequest, "service unavailable", service.ErrFileHostBaseURLMissing)
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		setFileErrorCause(ctx, types.CodeBadRequest, "read upload failed", err)
		return
	}
	defer f.Close()

	item, err := svc.UploadNamed(ctx.UserID, fileHeader.Filename, f)
	if err != nil {
		mapFileUploadError(ctx, err)
		return
	}
	url, err := svc.RequirePublicURL(item.Token)
	if err != nil {
		setFileErrorCause(ctx, types.CodeBadRequest, "service unavailable", err)
		return
	}
	body, err := ctx.P.FormatFile(toFileItem(item, url))
	if err != nil {
		slog.Error("[FileAPI] format file failed", "err", err)
		setFileError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	writeFileJSON(ctx, http.StatusOK, body)
}

func retrieveFile(ctx *types.FileContext, svc *service.FileHostService) {
	item, err := svc.GetByFileID(ctx.FileID, ctx.UserID)
	if err != nil {
		mapFileOpError(ctx, err)
		return
	}
	url, err := svc.RequirePublicURL(item.Token)
	if err != nil {
		setFileErrorCause(ctx, types.CodeBadRequest, "service unavailable", err)
		return
	}
	body, err := ctx.P.FormatFile(toFileItem(item, url))
	if err != nil {
		slog.Error("[FileAPI] format file failed", "err", err)
		setFileError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	writeFileJSON(ctx, http.StatusOK, body)
}

func downloadFile(ctx *types.FileContext, svc *service.FileHostService) {
	item, f, err := svc.OpenByFileID(ctx.FileID, ctx.UserID)
	if err != nil {
		mapFileOpError(ctx, err)
		return
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		slog.Error("[FileAPI] read content failed", "err", err)
		setFileError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	h := ctx.Writer.Header()
	h.Set("Content-Type", item.Mime)
	h.Set("Content-Length", strconv.FormatInt(item.Size, 10))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Disposition", `inline; filename="`+headerSafeFilename(item.Filename)+`"`)
	ctx.Writer.WriteStatusCode(http.StatusOK)
	_, _ = ctx.Writer.Write(data)
	ctx.ResponseStatusCode = http.StatusOK
	ctx.ResponseCommitted = true
}

func deleteFile(ctx *types.FileContext, svc *service.FileHostService) {
	item, err := svc.GetByFileID(ctx.FileID, ctx.UserID)
	if err != nil {
		mapFileOpError(ctx, err)
		return
	}
	url, err := svc.RequirePublicURL(item.Token)
	if err != nil {
		setFileErrorCause(ctx, types.CodeBadRequest, "service unavailable", err)
		return
	}
	if err := svc.Delete(item.ID, ctx.UserID); err != nil {
		mapFileOpError(ctx, err)
		return
	}
	body, err := ctx.P.FormatDeleted(url)
	if err != nil {
		slog.Error("[FileAPI] format deleted failed", "err", err)
		setFileError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	writeFileJSON(ctx, http.StatusOK, body)
}

// WriteFileError 按协议错误形态输出（由 FilePipeline 在失败后调用）。
func WriteFileError(ctx *types.FileContext) {
	if ctx.Err == nil || ctx.ResponseCommitted {
		return
	}
	status := ctx.Code.HTTPStatus()
	body := genericFileError(status, ctx.ErrorMessage)
	if ctx.P != nil {
		body = ctx.P.FormatError(status, ctx.ErrorMessage)
	}
	ctx.Writer.Header().Set("Content-Type", "application/json")
	ctx.Writer.WriteStatusCode(status)
	_, _ = ctx.Writer.Write(body)
	ctx.ResponseStatusCode = status
	ctx.ResponseCommitted = true
}

// genericFileError 在协议解析器尚未确定（如 format 不支持）时兜底输出错误。
func genericFileError(status int, message string) []byte {
	if message == "" {
		message = types.InternalServerError
	}
	typ := "api_error"
	switch status {
	case http.StatusBadRequest:
		typ = "invalid_request_error"
	case http.StatusUnauthorized:
		typ = "authentication_error"
	case http.StatusNotFound:
		typ = "not_found_error"
	}
	body, err := json.Marshal(map[string]any{
		"type":  "error",
		"error": map[string]any{"type": typ, "message": message},
	})
	if err != nil {
		return []byte(`{"type":"error","error":{"type":"api_error","message":"internal server error"}}`)
	}
	return body
}

func mapFileUploadError(ctx *types.FileContext, err error) {
	switch {
	case errors.Is(err, service.ErrFileHostDisabled):
		setFileErrorCause(ctx, types.CodeBadRequest, "file host disabled", err)
	case errors.Is(err, service.ErrFileTooLarge):
		setFileErrorCause(ctx, types.CodeBadRequest, "file too large", err)
	case errors.Is(err, service.ErrFileUnsupported):
		setFileErrorCause(ctx, types.CodeBadRequest, "unsupported image type", err)
	case errors.Is(err, service.ErrFileQuotaExceeded):
		setFileErrorCause(ctx, types.CodeBadRequest, "storage quota exceeded", err)
	default:
		slog.Error("[FileAPI] upload failed", "err", err)
		setFileError(ctx, types.CodeUnknown, types.InternalServerError)
	}
}

func mapFileOpError(ctx *types.FileContext, err error) {
	if errors.Is(err, service.ErrFileNotFound) {
		setFileError(ctx, types.CodeNotFound, "file not found")
		return
	}
	slog.Error("[FileAPI] file operation failed", "err", err)
	setFileError(ctx, types.CodeUnknown, types.InternalServerError)
}

func setFileError(ctx *types.FileContext, code types.BizCode, msg string) {
	setFileErrorCause(ctx, code, msg, nil)
}

func setFileErrorCause(ctx *types.FileContext, code types.BizCode, msg string, cause error) {
	ctx.Err = errors.New(msg)
	ctx.Code = code
	ctx.ErrorMessage = msg
	if code == types.CodeBadRequest {
		args := []any{
			"format", ctx.Format,
			"provider", ctx.ProviderType,
			"method", ctx.Method,
			"path", ctx.Path,
			"message", msg,
		}
		if cause != nil {
			args = append(args, "err", cause)
		}
		slog.Warn("[FileAPI] bad request", args...)
	}
}

func writeFileJSON(ctx *types.FileContext, status int, body []byte) {
	ctx.Writer.Header().Set("Content-Type", "application/json")
	ctx.Writer.WriteStatusCode(status)
	_, _ = ctx.Writer.Write(body)
	ctx.ResponseStatusCode = status
	ctx.ResponseCommitted = true
}

func toFileItem(item *model.File, url string) parser.FileItem {
	return parser.FileItem{
		ID:        url,
		Filename:  item.Filename,
		MimeType:  item.Mime,
		SizeBytes: item.Size,
		CreatedAt: item.CreatedAt,
	}
}

func headerSafeFilename(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == '"' || r == '\\' {
			return -1
		}
		return r
	}, s)
	if s == "" {
		return "file"
	}
	return s
}
