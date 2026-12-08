package handler

import (
	"context"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/manager/base"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

func setupSettingHandlerDB(t *testing.T) {
	t.Helper()
	ddl, err := os.ReadFile("../../sql/sqlite.sql")
	if err != nil {
		t.Fatalf("read ddl: %v", err)
	}
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		service.NewLocalCacheSettingService().Clear()
		db.Close()
	})
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("apply ddl: %v", err)
	}
	if err := store.Init(db); err != nil {
		t.Fatalf("store init: %v", err)
	}
	service.NewLocalCacheSettingService().Clear()

	if err := store.C().Setting().Create(&model.SystemSetting{
		Key:         constant.SettingKeyRequestLogEnabled,
		Value:       "true",
		ValueType:   constant.SettingValueTypeBool,
		Description: "是否记录代理请求日志",
	}); err != nil {
		t.Fatalf("seed request_log_enabled: %v", err)
	}
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key:         constant.SettingKeyCacheSyncKeys,
		Value:       `["request_log_enabled"]`,
		ValueType:   constant.SettingValueTypeJSON,
		Description: "缓存同步列表",
	}); err != nil {
		t.Fatalf("seed cache_sync_keys: %v", err)
	}
}

func TestSettingHandlers(t *testing.T) {
	setupSettingHandlerDB(t)

	items, bizErr := ListSettings(context.Background())
	if bizErr != nil {
		t.Fatalf("ListSettings: %+v", bizErr)
	}
	if len(items) != len(constant.BuiltinSettings) {
		t.Fatalf("len(items) = %d, want %d (all builtin settings)", len(items), len(constant.BuiltinSettings))
	}

	// 正常更新
	updated, bizErr := UpdateSetting(context.Background(), &UpdateSettingReq{
		Key:   constant.SettingKeyRequestLogEnabled,
		Value: "false",
	})
	if bizErr != nil {
		t.Fatalf("UpdateSetting: %+v", bizErr)
	}
	if updated.Value != "false" {
		t.Fatalf("updated.Value = %q, want false", updated.Value)
	}
	// 更新配置不立即刷新本地缓存，需由定时任务按周期同步
	if !service.NewLocalCacheSettingService().GetBool(constant.SettingKeyRequestLogEnabled, true) {
		t.Fatal("UpdateSetting should not refresh local cache immediately")
	}

	// 参数校验失败返回 400
	if _, bizErr := UpdateSetting(context.Background(), &UpdateSettingReq{
		Key:   constant.SettingKeyRequestLogEnabled,
		Value: "invalid",
	}); bizErr == nil || bizErr.Code != base.CodeBadRequest {
		t.Fatalf("invalid bool bizErr = %+v, want CodeBadRequest", bizErr)
	}

	// 配置项不存在返回 404
	if _, bizErr := UpdateSetting(context.Background(), &UpdateSettingReq{
		Key:   "non_existent",
		Value: "1",
	}); bizErr == nil || bizErr.Code != base.CodeNotFound {
		t.Fatalf("missing key bizErr = %+v, want CodeNotFound", bizErr)
	}
}
