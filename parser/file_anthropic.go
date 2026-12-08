package parser

import (
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/lijcoder/aiapi/parser/util"
)

// AnthropicFileParser 实现 Anthropic Files API 的路径与响应形态。
// 端点：POST v1/files、GET v1/files/<id>、GET v1/files/<id>/content、DELETE v1/files/<id>。
type AnthropicFileParser struct{}

var _ FileParser = (*AnthropicFileParser)(nil)

const anthropicFilesPrefix = "v1/files"

// ParseAPIKey 按 Anthropic 习惯优先读 x-api-key，其次 Authorization: Bearer。
func (p *AnthropicFileParser) ParseAPIKey(headers map[string][]string) string {
	return util.ExtractBearerToken(headers, "x-api-key", HeaderAuthorization)
}

// ParseFileRequest 解析 Anthropic Files API 路径。
// 注意 file_id 可能是外链 URL（含 /），所以只按前缀与固定后缀判断，不切分路径段。
func (p *AnthropicFileParser) ParseFileRequest(method, path string) (FileOp, string, bool) {
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, "/")

	if path == anthropicFilesPrefix {
		switch method {
		case http.MethodPost:
			return FileOpUpload, "", true
		case http.MethodGet:
			return FileOpList, "", true
		}
		return 0, "", false
	}
	if !strings.HasPrefix(path, anthropicFilesPrefix+"/") {
		return 0, "", false
	}

	rest := strings.TrimPrefix(path, anthropicFilesPrefix+"/")
	if rest == "" {
		return 0, "", false
	}
	if strings.HasSuffix(rest, "/content") {
		id := strings.TrimSuffix(rest, "/content")
		if id == "" || method != http.MethodGet {
			return 0, "", false
		}
		return FileOpDownload, id, true
	}
	switch method {
	case http.MethodGet:
		return FileOpRetrieve, rest, true
	case http.MethodDelete:
		return FileOpDelete, rest, true
	}
	return 0, "", false
}

// ParseUpload Anthropic 使用 multipart 的 file 字段，且只取第一个文件。
func (p *AnthropicFileParser) ParseUpload(req *FileUpload) (*multipart.FileHeader, error) {
	if req == nil {
		return nil, errors.New("file is required")
	}
	files := req.Files["file"]
	if len(files) == 0 || files[0] == nil {
		return nil, errors.New("file is required")
	}
	return files[0], nil
}

type anthropicFileObject struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Filename     string `json:"filename"`
	MimeType     string `json:"mime_type"`
	SizeBytes    int64  `json:"size_bytes"`
	CreatedAt    string `json:"created_at"`
	Downloadable bool   `json:"downloadable"`
}

// FormatFile 序列化上传/查询响应。
func (p *AnthropicFileParser) FormatFile(item FileItem) ([]byte, error) {
	return json.Marshal(anthropicFileObject{
		ID:           item.ID,
		Type:         "file",
		Filename:     item.Filename,
		MimeType:     item.MimeType,
		SizeBytes:    item.SizeBytes,
		CreatedAt:    item.CreatedAt.UTC().Format(time.RFC3339),
		Downloadable: true,
	})
}

type anthropicFileDeleted struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Deleted bool   `json:"deleted"`
}

// FormatDeleted 序列化删除响应。
func (p *AnthropicFileParser) FormatDeleted(id string) ([]byte, error) {
	return json.Marshal(anthropicFileDeleted{ID: id, Type: "file_deleted", Deleted: true})
}

type anthropicErrorBody struct {
	Type  string                 `json:"type"`
	Error anthropicErrorContents `json:"error"`
}

type anthropicErrorContents struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// FormatError 按 Anthropic 错误形态序列化。
func (p *AnthropicFileParser) FormatError(status int, message string) []byte {
	if message == "" {
		message = "internal server error"
	}
	body, err := json.Marshal(anthropicErrorBody{
		Type:  "error",
		Error: anthropicErrorContents{Type: anthropicErrorType(status), Message: message},
	})
	if err != nil {
		return []byte(`{"type":"error","error":{"type":"api_error","message":"internal server error"}}`)
	}
	return body
}

func anthropicErrorType(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "invalid_request_error"
	case http.StatusUnauthorized:
		return "authentication_error"
	case http.StatusNotFound:
		return "not_found_error"
	case http.StatusTooManyRequests:
		return "rate_limit_error"
	default:
		return "api_error"
	}
}
