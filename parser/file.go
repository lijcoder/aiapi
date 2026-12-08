package parser

import "time"

// FileOp 文件端点操作类型，由各协议的文件解析器根据 method + path 识别。
type FileOp int

const (
	FileOpUpload   FileOp = iota // 上传
	FileOpRetrieve               // 查询单个文件元数据
	FileOpDownload               // 下载文件内容
	FileOpDelete                 // 删除
	FileOpList                   // 列表（本期不实现，统一返回 404）
)

// FileItem 协议中立的文件信息，由业务层填充，协议实现只负责序列化。
// ID 是网关签发的对外标识（当前为绝对外链 URL）。
type FileItem struct {
	ID        string
	Filename  string
	MimeType  string
	SizeBytes int64
	CreatedAt time.Time
}

// FileUpload 上传时协议特有的附加信息。
//   - Filename：multipart 的文件名
//   - Form：multipart 的非文件字段（如 OpenAI 的 purpose）
//   - Query：查询参数
type FileUpload struct {
	Filename string
	Form     map[string][]string
	Query    map[string][]string
}

// FileParser 文件接口的协议解析器，与模型协议的 Parser 并列。
// 各协议只实现「解析端点、解析鉴权头、校验上传字段、序列化响应」，存储与链路共用。
type FileParser interface {
	// ParseAPIKey 按协议自己的鉴权头提取 API Key。
	ParseAPIKey(headers map[string][]string) string

	// ParseFileRequest 判断 method + path 是否属于本协议的文件端点。
	// path 是去掉 /proxy/:provider/:format 前缀后的部分，如 v1/files/<id>。
	ParseFileRequest(method, path string) (op FileOp, fileID string, ok bool)

	// ValidateUpload 校验协议特有的上传字段，返回可直接展示给客户端的错误。
	ValidateUpload(req *FileUpload) error

	// FormatFile 序列化上传/查询响应。
	FormatFile(item FileItem) ([]byte, error)

	// FormatDeleted 序列化删除响应。
	FormatDeleted(id string) ([]byte, error)

	// FormatError 按协议的错误形态序列化错误响应。
	FormatError(status int, message string) []byte
}

var (
	// AnthropicFile Anthropic Files API 协议实现。
	AnthropicFile FileParser = &AnthropicFileParser{}
)

// GetFileParser 根据协议格式获取文件解析器；未支持的文件协议返回 nil。
func GetFileParser(format string) FileParser {
	switch format {
	case FormatAnthropic:
		return AnthropicFile
	default:
		return nil
	}
}

// FileRoutePrefixes 返回各协议文件端点共用的路径前缀（相对 /proxy/:provider/:format）。
// 路由按这些前缀注册，新增协议若复用已有前缀则无需改路由。
func FileRoutePrefixes() []string {
	return []string{"v1/files", "v1beta/files"}
}
