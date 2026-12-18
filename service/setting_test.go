package service

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

func setupSettingServiceDB(t *testing.T) {
	t.Helper()
	ddl, err := os.ReadFile("../sql/sqlite.sql")
	if err != nil {
		t.Fatalf("read ddl: %v", err)
	}
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		NewLocalCacheSettingService().Clear()
		db.Close()
	})
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("apply ddl: %v", err)
	}
	if err := store.Init(db); err != nil {
		t.Fatalf("store init: %v", err)
	}
	NewLocalCacheSettingService().Clear()

	seeds := []*model.SystemSetting{
		{Key: constant.SettingKeyRequestLogEnabled, Value: "true", ValueType: constant.SettingValueTypeBool, Description: "日志开关"},
		// 存量库可能残留代码未定义的 Key，列表应自动隐藏。
		{Key: "legacy_json", Value: `["request_log_enabled"]`, ValueType: constant.SettingValueTypeJSON, Description: "历史遗留列表"},
		{Key: constant.SettingKeyFileHostTTLHours, Value: "48", ValueType: constant.SettingValueTypeInt, Description: "图床有效期"},
		{Key: "other_flag", Value: "hello", ValueType: constant.SettingValueTypeString, Description: "非缓存项"},
		{Key: "max_retry", Value: "3", ValueType: constant.SettingValueTypeInt, Description: "整数项"},
	}
	for _, s := range seeds {
		if err := store.C().Setting().Create(s); err != nil {
			t.Fatalf("seed %s: %v", s.Key, err)
		}
	}
}

func TestLocalCacheSettingServiceOnDemandSync(t *testing.T) {
	setupSettingServiceDB(t)
	svc := NewSettingService()
	cacheSvc := NewLocalCacheSettingService()

	// 未同步前缺省返回默认值
	if !cacheSvc.GetBool(constant.SettingKeyRequestLogEnabled, true) {
		t.Fatal("default request_log_enabled = false, want true")
	}

	// 通过 SettingService 修改库里值但不刷新缓存，SettingService 不耦合本地缓存
	if _, err := svc.Update(constant.SettingKeyRequestLogEnabled, "false"); err != nil {
		t.Fatalf("update db: %v", err)
	}
	if !cacheSvc.GetBool(constant.SettingKeyRequestLogEnabled, true) {
		t.Fatal("cache should not change before Refresh")
	}

	// 调用 LocalCacheSettingService.Refresh 后同步到缓存
	if err := cacheSvc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if cacheSvc.GetBool(constant.SettingKeyRequestLogEnabled, true) {
		t.Fatal("request_log_enabled = true after refresh, want false")
	}
	// 内置配置始终进入缓存：file_host_ttl_hours 未显式配置同步列表也能读到
	if got := cacheSvc.GetInt(constant.SettingKeyFileHostTTLHours, 24); got != 48 {
		t.Fatalf("file_host_ttl_hours cached = %d, want 48", got)
	}
	// 非内置配置不在代码内置同步范围内，不应进入缓存
	if got := cacheSvc.GetString("other_flag", "fallback"); got != "fallback" {
		t.Fatalf("other_flag cached = %q, want fallback", got)
	}

	// 再次刷新也保持同样的固定范围（同步列表已不可编辑）
	if err := cacheSvc.Refresh(); err != nil {
		t.Fatalf("Refresh again: %v", err)
	}
	if got := cacheSvc.GetString("other_flag", "fallback"); got != "fallback" {
		t.Fatalf("other_flag cached = %q after refresh, want fallback", got)
	}
}

func TestSettingServiceCRUDAndValidation(t *testing.T) {
	setupSettingServiceDB(t)
	svc := NewSettingService()

	// Create + Get
	if err := svc.Create(&model.SystemSetting{
		Key:         "custom_limit",
		Value:       "100",
		ValueType:   constant.SettingValueTypeInt,
		Description: "自定义限额",
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := svc.Get("custom_limit")
	if err != nil || got == nil || got.Value != "100" {
		t.Fatalf("Get custom_limit = (%+v, %v)", got, err)
	}

	// 正常更新 bool
	updated, err := svc.Update(constant.SettingKeyRequestLogEnabled, "FALSE")
	if err != nil {
		t.Fatalf("Update bool: %v", err)
	}
	if updated.Value != "false" {
		t.Fatalf("updated.Value = %q, want false", updated.Value)
	}

	// Delete
	if err := svc.Delete("custom_limit"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err = svc.Get("custom_limit")
	if err != nil || got != nil {
		t.Fatalf("Get after Delete = (%+v, %v), want (nil, nil)", got, err)
	}

	// 非法 bool 值
	if _, err := svc.Update(constant.SettingKeyRequestLogEnabled, "not-a-bool"); !IsSettingValidationError(err) {
		t.Fatalf("invalid bool err = %v, want validation error", err)
	}

	// 非法 int 值
	if _, err := svc.Update(constant.SettingKeyFileHostTTLHours, "abc"); !IsSettingValidationError(err) {
		t.Fatalf("invalid int err = %v, want validation error", err)
	}

	// 数据库有、代码没有的 Key 视为脏数据，不允许更新
	for _, dirty := range []string{"legacy_json", "max_retry", "other_flag"} {
		if _, err := svc.Update(dirty, "1"); !errors.Is(err, ErrSettingNotFound) {
			t.Fatalf("dirty key %s update err = %v, want ErrSettingNotFound", dirty, err)
		}
	}

	// 不存在的 key 返回 ErrSettingNotFound
	if _, err := svc.Update("not_exists", "1"); !errors.Is(err, ErrSettingNotFound) {
		t.Fatalf("missing key err = %v, want ErrSettingNotFound", err)
	}
}

func TestSettingServiceListOnlyBuiltinKeys(t *testing.T) {
	setupSettingServiceDB(t)

	items, err := NewSettingService().List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != len(constant.BuiltinSettings) {
		t.Fatalf("len(items) = %d, want %d (only builtin settings)", len(items), len(constant.BuiltinSettings))
	}
	byKey := make(map[string]SettingVO, len(items))
	for _, item := range items {
		byKey[item.Key] = item
	}
	// 数据库里代码未定义的 Key 不属于系统配置，不应出现在列表里
	for _, dirty := range []string{"legacy_json", "other_flag", "max_retry"} {
		if _, ok := byKey[dirty]; ok {
			t.Fatalf("dirty key %s should not be listed", dirty)
		}
	}
	if got := byKey[constant.SettingKeyRequestLogEnabled]; got.Name == "" || got.Category != "" {
		t.Fatalf("request_log_enabled metadata = (%q, %q), want (非空, 无分类)", got.Name, got.Category)
	}
	if got := byKey[constant.SettingKeyFileHostEnabled]; got.Name == "" || got.Category != constant.SettingCategoryFileHost {
		t.Fatalf("file_host_enabled metadata = (%q, %q), want (非空, %q)", got.Name, got.Category, constant.SettingCategoryFileHost)
	}
	if got := byKey[constant.SettingKeyFileHostAllowedMimes]; len(got.Options) != 3 {
		t.Fatalf("file_host_allowed_mimes options = %+v, want 3 项", got.Options)
	}
	if got := byKey[constant.SettingKeyFileHostAllowedVideoMimes]; len(got.Options) != 3 {
		t.Fatalf("file_host_allowed_video_mimes options = %+v, want 3 项", got.Options)
	}

	// 更新后的返回值同样带展示元数据，避免前端保存后配置项掉出分类分组
	updated, err := NewSettingService().Update(constant.SettingKeyFileHostTTLHours, "36")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Name == "" || updated.Category != constant.SettingCategoryFileHost {
		t.Fatalf("updated metadata = (%q, %q), want (非空, %q)", updated.Name, updated.Category, constant.SettingCategoryFileHost)
	}
}

// SettingVO 内嵌数据库 model，必须确认 JSON 仍是扁平结构，前端才能直接读 key/name/category。
func TestSettingVOJSONShape(t *testing.T) {
	raw, err := json.Marshal(SettingVO{
		SystemSetting: model.SystemSetting{Key: "demo_key", Value: "1", ValueType: "int"},
		Name:          "演示配置",
		Category:      constant.SettingCategoryFileHost,
		Options:       []SettingOptionVO{{Value: "image/png", Label: "PNG"}},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["key"] != "demo_key" || got["name"] != "演示配置" || got["category"] != constant.SettingCategoryFileHost {
		t.Fatalf("unexpected JSON shape: %s", raw)
	}
	options, ok := got["options"].([]any)
	if !ok || len(options) != 1 {
		t.Fatalf("unexpected options JSON shape: %s", raw)
	}
}
