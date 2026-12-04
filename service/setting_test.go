package service

import (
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
		{Key: constant.SettingKeyCacheSyncKeys, Value: `["request_log_enabled"]`, ValueType: constant.SettingValueTypeJSON, Description: "同步列表"},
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
	// 未加入 cache_sync_keys 的 key 不应进入缓存
	if got := cacheSvc.GetString("other_flag", "fallback"); got != "fallback" {
		t.Fatalf("other_flag cached = %q, want fallback", got)
	}

	// 将 other_flag、max_retry 加入 cache_sync_keys 后刷新，应进入缓存并支持通用类型读取
	if _, err := svc.Update(constant.SettingKeyCacheSyncKeys, `["request_log_enabled", "other_flag", "max_retry"]`); err != nil {
		t.Fatalf("update sync keys: %v", err)
	}
	if err := cacheSvc.Refresh(); err != nil {
		t.Fatalf("Refresh after sync keys update: %v", err)
	}
	if got := cacheSvc.GetString("other_flag", "fallback"); got != "hello" {
		t.Fatalf("other_flag cached = %q, want hello", got)
	}
	if got := cacheSvc.GetInt("max_retry", 0); got != 3 {
		t.Fatalf("max_retry GetInt = %d, want 3", got)
	}
	if got := cacheSvc.GetInt64("max_retry", 0); got != 3 {
		t.Fatalf("max_retry GetInt64 = %d, want 3", got)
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
	if _, err := svc.Update("max_retry", "abc"); !IsSettingValidationError(err) {
		t.Fatalf("invalid int err = %v, want validation error", err)
	}

	// cache_sync_keys 包含自身应被拒绝
	if _, err := svc.Update(constant.SettingKeyCacheSyncKeys, `["cache_sync_keys"]`); !IsSettingValidationError(err) {
		t.Fatalf("self sync key err = %v, want validation error", err)
	}

	// 不存在的 key 返回 ErrSettingNotFound
	if _, err := svc.Update("not_exists", "1"); !errors.Is(err, ErrSettingNotFound) {
		t.Fatalf("missing key err = %v, want ErrSettingNotFound", err)
	}
}
