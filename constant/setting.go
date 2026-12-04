package constant

// 系统配置 Key 常量（对应 system_settings.skey）。
const (
	SettingKeyRequestLogEnabled = "request_log_enabled"
	SettingKeyCacheSyncKeys     = "cache_sync_keys"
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
		Default:     `["request_log_enabled"]`,
		ValueType:   SettingValueTypeJSON,
		Description: "需要按需定时同步到本地缓存的系统配置 Key 列表",
	},
}
