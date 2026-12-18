package constant

// 系统配置 Key 常量（对应 system_settings.skey）。
const (
	SettingKeyRequestLogEnabled = "request_log_enabled"
	// 图床（临时文件托管）配置
	SettingKeyFileHostEnabled       = "file_host_enabled"
	SettingKeyFileHostTTLHours      = "file_host_ttl_hours"
	SettingKeyFileHostMaxSizeMB     = "file_host_max_size_mb"
	SettingKeyFileHostUserQuotaMB   = "file_host_user_quota_mb"
	SettingKeyFileHostPublicBaseURL = "file_host_public_base_url"
	SettingKeyFileHostAllowedMimes  = "file_host_allowed_mimes"
	// SettingKeyFileHostAllowedVideoMimes 是视频上传的独立白名单，缺省时默认放行 MP4 / WebM / MOV。
	SettingKeyFileHostAllowedVideoMimes = "file_host_allowed_video_mimes"
	// SettingKeyProxyFileEnabled 控制 /proxy 文件接口整体是否启用。
	SettingKeyProxyFileEnabled = "proxy_file_enabled"
)

// 系统配置值类型常量（对应 system_settings.value_type）。
const (
	SettingValueTypeString = "string"
	SettingValueTypeBool   = "bool"
	SettingValueTypeInt    = "int"
	SettingValueTypeJSON   = "json"
)

// 系统配置分类：前端按分类折叠展示；留空即无分类，作为一级配置平铺。
const (
	// SettingCategoryFileHost 图床（临时文件托管）相关配置。
	SettingCategoryFileHost = "图床"
)

// SettingOption 是可枚举配置的候选值：Value 为入库值，Label 为展示文案。
type SettingOption struct {
	Value string
	Label string
}

// SettingInfo 定义系统配置的元数据，用于支持自动注册与页面展示。
type SettingInfo struct {
	Key         string
	Name        string
	Category    string
	Cached      bool // 是否需要定时同步到本地内存缓存（代理热路径读取）。
	Default     string
	ValueType   string
	Description string
	Options     []SettingOption
}

// BuiltinSettings 注册所有内置系统配置。
var BuiltinSettings = []SettingInfo{
	{
		Key:         SettingKeyRequestLogEnabled,
		Name:        "代理请求日志记录",
		Cached:      true,
		Default:     "false",
		ValueType:   SettingValueTypeBool,
		Description: "是否记录代理请求日志（request_logs 表）",
	},
	{
		Key:         SettingKeyFileHostEnabled,
		Name:        "图床启用",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     "true",
		ValueType:   SettingValueTypeBool,
		Description: "是否允许登录用户上传图片或视频到临时图床",
	},
	{
		Key:         SettingKeyFileHostTTLHours,
		Name:        "图床文件有效期（小时）",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     "24",
		ValueType:   SettingValueTypeInt,
		Description: "上传后经过该小时数过期，过期后公开链接立即 404；修改只影响之后的上传",
	},
	{
		Key:         SettingKeyFileHostMaxSizeMB,
		Name:        "图床单文件上限（MB）",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     "100",
		ValueType:   SettingValueTypeInt,
		Description: "单个图片或视频文件允许的最大字节数（MB），超过上传失败；最大可设为 100，且仍受全局请求体上限约束",
	},
	{
		Key:         SettingKeyFileHostUserQuotaMB,
		Name:        "图床每用户配额（MB）",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     "1024",
		ValueType:   SettingValueTypeInt,
		Description: "每个用户未过期图片与视频的总容量上限（MB），0 表示不限制",
	},
	{
		Key:         SettingKeyFileHostPublicBaseURL,
		Name:        "图床外链前缀",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     "",
		ValueType:   SettingValueTypeString,
		Description: "生成绝对链接的前缀（如 https://img.example.com）；留空返回相对路径 /i/<token>",
	},
	{
		Key:         SettingKeyFileHostAllowedMimes,
		Name:        "图床允许的图片类型",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     `["image/png","image/jpeg","image/gif"]`,
		ValueType:   SettingValueTypeJSON,
		Description: "允许上传的 MIME 列表；只支持 png / jpeg / gif（SVG 与 webp 不支持）",
		Options: []SettingOption{
			{Value: "image/png", Label: "PNG"},
			{Value: "image/jpeg", Label: "JPEG"},
			{Value: "image/gif", Label: "GIF"},
		},
	},
	{
		Key:         SettingKeyFileHostAllowedVideoMimes,
		Name:        "图床允许的视频类型",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     `["video/mp4","video/webm","video/quicktime"]`,
		ValueType:   SettingValueTypeJSON,
		Description: "允许上传的视频 MIME 列表；只支持 mp4 / webm / mov（按文件头识别，不信任扩展名）",
		Options: []SettingOption{
			{Value: "video/mp4", Label: "MP4"},
			{Value: "video/webm", Label: "WebM"},
			{Value: "video/quicktime", Label: "MOV"},
		},
	},
	{
		Key:         SettingKeyProxyFileEnabled,
		Name:        "代理文件接口",
		Category:    SettingCategoryFileHost,
		Cached:      true,
		Default:     "false",
		ValueType:   SettingValueTypeBool,
		Description: "是否启用 /proxy 文件接口（上传、查询、下载、删除）；关闭后全部返回 404",
	},
}

// CachedSettingKeys 返回定时同步到本地内存缓存的系统配置 Key 列表。
// 只包含 SettingInfo.Cached 为 true 的配置；该范围属于代码内不可变配置，
// 避免管理台误删同步项后代理链路静默回退到默认值。
func CachedSettingKeys() []string {
	keys := make([]string, 0, len(BuiltinSettings))
	for _, info := range BuiltinSettings {
		if info.Cached {
			keys = append(keys, info.Key)
		}
	}
	return keys
}
