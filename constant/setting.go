package constant

// 系统配置 Key 常量（对应 system_settings.skey）。
const (
	SettingKeyRequestLogEnabled = "request_log_enabled"
	SettingKeyCacheSyncKeys     = "cache_sync_keys"
	// 图床（临时文件托管）配置
	SettingKeyFileHostEnabled       = "file_host_enabled"
	SettingKeyFileHostTTLHours      = "file_host_ttl_hours"
	SettingKeyFileHostMaxSizeMB     = "file_host_max_size_mb"
	SettingKeyFileHostUserQuotaMB   = "file_host_user_quota_mb"
	SettingKeyFileHostPublicBaseURL = "file_host_public_base_url"
	SettingKeyFileHostAllowedMimes  = "file_host_allowed_mimes"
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

// SettingInfo 定义系统配置的元数据，用于支持自动注册与页面展示。
type SettingInfo struct {
	Key         string
	Name        string
	Default     string
	ValueType   string
	Description string
}

// BuiltinSettings 注册所有内置系统配置。
var BuiltinSettings = []SettingInfo{
	{
		Key:         SettingKeyRequestLogEnabled,
		Name:        "代理请求日志记录",
		Default:     "false",
		ValueType:   SettingValueTypeBool,
		Description: "是否记录代理请求日志（request_logs 表）",
	},
	{
		Key:         SettingKeyCacheSyncKeys,
		Name:        "本地缓存按需同步项",
		Default:     `["request_log_enabled","file_host_enabled","file_host_ttl_hours","file_host_max_size_mb","file_host_user_quota_mb","file_host_public_base_url","file_host_allowed_mimes","proxy_file_enabled"]`,
		ValueType:   SettingValueTypeJSON,
		Description: "需要按需定时同步到本地缓存的系统配置 Key 列表",
	},
	{
		Key:         SettingKeyFileHostEnabled,
		Name:        "图床启用",
		Default:     "true",
		ValueType:   SettingValueTypeBool,
		Description: "是否允许登录用户上传图片到临时图床",
	},
	{
		Key:         SettingKeyFileHostTTLHours,
		Name:        "图床图片有效期（小时）",
		Default:     "24",
		ValueType:   SettingValueTypeInt,
		Description: "上传后经过该小时数过期，过期后公开链接立即 404；修改只影响之后的上传",
	},
	{
		Key:         SettingKeyFileHostMaxSizeMB,
		Name:        "图床单图上限（MB）",
		Default:     "10",
		ValueType:   SettingValueTypeInt,
		Description: "单张图片允许的最大字节数（MB），超过上传失败",
	},
	{
		Key:         SettingKeyFileHostUserQuotaMB,
		Name:        "图床每用户配额（MB）",
		Default:     "1024",
		ValueType:   SettingValueTypeInt,
		Description: "每个用户未过期图片的总容量上限（MB），0 表示不限制",
	},
	{
		Key:         SettingKeyFileHostPublicBaseURL,
		Name:        "图床外链前缀",
		Default:     "",
		ValueType:   SettingValueTypeString,
		Description: "生成绝对链接的前缀（如 https://img.example.com）；留空返回相对路径 /i/<token>",
	},
	{
		Key:         SettingKeyFileHostAllowedMimes,
		Name:        "图床允许的图片类型",
		Default:     `["image/png","image/jpeg","image/gif"]`,
		ValueType:   SettingValueTypeJSON,
		Description: "允许上传的 MIME 列表；只支持 png / jpeg / gif（SVG 与 webp 不支持）",
	},
	{
		Key:         SettingKeyProxyFileEnabled,
		Name:        "代理文件接口",
		Default:     "false",
		ValueType:   SettingValueTypeBool,
		Description: "是否启用 /proxy 文件接口（上传、查询、下载、删除）；关闭后全部返回 404",
	},
}
