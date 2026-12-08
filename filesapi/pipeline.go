package filesapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lijcoder/aiapi/proxy"
	proxyhandler "github.com/lijcoder/aiapi/proxy/handler"
	"github.com/lijcoder/aiapi/proxy/types"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store/model"
)

// handle 执行文件 API 的链式处理：解析 → API Key 鉴权 → 按方法分发。
// 与代理链路共用 Pipeline 骨架与 AuthKey handler，仅错误输出换成 Anthropic 形态。
func handle(req types.ProxyRequest) {
	ctx := types.NewContext(req, nil)
	proxy.NewPipeline().
		AddLast(ParseFileRequest).
		AddLast(proxyhandler.AuthKey).
		AddLast(Dispatch).
		WithErrorWriter(writeAnthropicError).
		Execute(ctx)
	if ctx.Err != nil {
		slog.Error("[FilesAPI] request failed",
			"method", ctx.Method,
			"path", ctx.Path,
			"status", ctx.Code.HTTPStatus(),
			"err", ctx.ErrorMessage,
		)
	}
}

// ParseFileRequest 提取 API Key 与 file_id。file_id 可能是完整外链、/i/<token>、
// 裸 token 或 file_<token>；/content 后缀在这里剥掉，内容分发由 Dispatch 判断原始路径。
func ParseFileRequest(ctx *types.Context) {
	ctx.ApiKey = extractAPIKey(ctx.OrigHeaders)
	path := strings.TrimPrefix(ctx.Path, "/")
	path = strings.TrimSuffix(path, "/content")
	ctx.FileID = path
}

func extractAPIKey(h map[string][]string) string {
	header := http.Header(h)
	if v := strings.TrimSpace(header.Get("X-Api-Key")); v != "" {
		return v
	}
	auth := strings.TrimSpace(header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[len("bearer "):])
	}
	return ""
}

// Dispatch 按请求方法分发：POST 上传、GET 元数据或内容、DELETE 删除。
func Dispatch(ctx *types.Context) {
	svc := service.NewFileHostService()
	switch ctx.Method {
	case http.MethodPost:
		uploadFile(ctx, svc)
	case http.MethodGet:
		if isContentPath(ctx.Path) {
			contentFile(ctx, svc)
			return
		}
		metadataFile(ctx, svc)
	case http.MethodDelete:
		deleteFile(ctx, svc)
	default:
		setError(ctx, types.CodeBadRequest, "method not allowed")
	}
}

func isContentPath(path string) bool {
	return strings.HasSuffix(strings.TrimRight(strings.TrimPrefix(path, "/"), "/"), "/content")
}

func uploadFile(ctx *types.Context, svc *service.FileHostService) {
	if ctx.File == nil {
		setError(ctx, types.CodeBadRequest, "file is required")
		return
	}
	base, err := svc.PublicBase()
	if err != nil {
		slog.Error("[FilesAPI] load config failed", "err", err)
		setError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	if base == "" {
		setError(ctx, types.CodeBadRequest, "service unavailable")
		return
	}

	f, err := ctx.File.Open()
	if err != nil {
		setError(ctx, types.CodeBadRequest, "read upload failed")
		return
	}
	defer f.Close()

	item, err := svc.UploadNamed(ctx.UserID, ctx.File.Filename, f)
	if err != nil {
		mapUploadError(ctx, err)
		return
	}
	url, err := svc.RequirePublicURL(item.Token)
	if err != nil {
		setError(ctx, types.CodeBadRequest, "service unavailable")
		return
	}
	writeJSON(ctx, http.StatusOK, toObject(item, url))
}

func metadataFile(ctx *types.Context, svc *service.FileHostService) {
	item, err := svc.GetByFileID(ctx.FileID, ctx.UserID)
	if err != nil {
		mapFileError(ctx, err)
		return
	}
	url, err := svc.RequirePublicURL(item.Token)
	if err != nil {
		setError(ctx, types.CodeBadRequest, "service unavailable")
		return
	}
	writeJSON(ctx, http.StatusOK, toObject(item, url))
}

func contentFile(ctx *types.Context, svc *service.FileHostService) {
	item, f, err := svc.OpenByFileID(ctx.FileID, ctx.UserID)
	if err != nil {
		mapFileError(ctx, err)
		return
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		slog.Error("[FilesAPI] read content failed", "err", err)
		setError(ctx, types.CodeUnknown, types.InternalServerError)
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

func deleteFile(ctx *types.Context, svc *service.FileHostService) {
	item, err := svc.GetByFileID(ctx.FileID, ctx.UserID)
	if err != nil {
		mapFileError(ctx, err)
		return
	}
	url, err := svc.RequirePublicURL(item.Token)
	if err != nil {
		setError(ctx, types.CodeBadRequest, "service unavailable")
		return
	}
	if err := svc.Delete(item.ID, ctx.UserID); err != nil {
		mapFileError(ctx, err)
		return
	}
	writeJSON(ctx, http.StatusOK, fileDeletedObject{ID: url, Type: "file_deleted", Deleted: true})
}

func mapUploadError(ctx *types.Context, err error) {
	switch {
	case errors.Is(err, service.ErrFileHostDisabled):
		setError(ctx, types.CodeBadRequest, "file host disabled")
	case errors.Is(err, service.ErrFileTooLarge):
		setError(ctx, types.CodeBadRequest, "file too large")
	case errors.Is(err, service.ErrFileUnsupported):
		setError(ctx, types.CodeBadRequest, "unsupported image type")
	case errors.Is(err, service.ErrFileQuotaExceeded):
		setError(ctx, types.CodeBadRequest, "storage quota exceeded")
	default:
		slog.Error("[FilesAPI] upload failed", "err", err)
		setError(ctx, types.CodeUnknown, types.InternalServerError)
	}
}

func mapFileError(ctx *types.Context, err error) {
	if errors.Is(err, service.ErrFileNotFound) {
		setError(ctx, types.CodeNotFound, "file not found")
		return
	}
	slog.Error("[FilesAPI] file operation failed", "err", err)
	setError(ctx, types.CodeUnknown, types.InternalServerError)
}

func setError(ctx *types.Context, code types.BizCode, msg string) {
	ctx.Err = errors.New(msg)
	ctx.Code = code
	ctx.ErrorMessage = msg
}

func writeJSON(ctx *types.Context, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		setError(ctx, types.CodeUnknown, types.InternalServerError)
		return
	}
	ctx.Writer.Header().Set("Content-Type", "application/json")
	ctx.Writer.WriteStatusCode(status)
	_, _ = ctx.Writer.Write(body)
	ctx.ResponseStatusCode = status
	ctx.ResponseCommitted = true
}

// ===== Anthropic 响应结构 =====

type fileObject struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Filename     string `json:"filename"`
	MimeType     string `json:"mime_type"`
	SizeBytes    int64  `json:"size_bytes"`
	CreatedAt    string `json:"created_at"`
	Downloadable bool   `json:"downloadable"`
}

func toObject(item *model.File, url string) fileObject {
	return fileObject{
		ID:           url,
		Type:         "file",
		Filename:     item.Filename,
		MimeType:     item.Mime,
		SizeBytes:    item.Size,
		CreatedAt:    item.CreatedAt.UTC().Format(time.RFC3339),
		Downloadable: true,
	}
}

type fileDeletedObject struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Deleted bool   `json:"deleted"`
}

type anthropicErrorBody struct {
	Type  string              `json:"type"`
	Error anthropicErrorInner `json:"error"`
}

type anthropicErrorInner struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

func newAnthropicError(status int, message string) anthropicErrorBody {
	typ := "api_error"
	switch status {
	case http.StatusBadRequest:
		typ = "invalid_request_error"
	case http.StatusUnauthorized:
		typ = "authentication_error"
	case http.StatusNotFound:
		typ = "not_found_error"
	case http.StatusTooManyRequests:
		typ = "rate_limit_error"
	}
	if message == "" {
		message = types.InternalServerError
	}
	return anthropicErrorBody{Type: "error", Error: anthropicErrorInner{Type: typ, Message: message}}
}

func writeAnthropicError(ctx *types.Context) {
	if ctx.Err == nil || ctx.ResponseCommitted {
		return
	}
	status := ctx.Code.HTTPStatus()
	body, err := json.Marshal(newAnthropicError(status, ctx.ErrorMessage))
	if err != nil {
		body = []byte(`{"type":"error","error":{"type":"api_error","message":"internal server error"}}`)
	}
	ctx.Writer.Header().Set("Content-Type", "application/json")
	ctx.Writer.WriteStatusCode(status)
	_, _ = ctx.Writer.Write(body)
	ctx.ResponseStatusCode = status
	ctx.ResponseCommitted = true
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
