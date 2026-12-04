package store

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/store/model"
)

func setupSettingTestDB(t *testing.T) {
	t.Helper()
	ddl, err := os.ReadFile("../sql/sqlite.sql")
	if err != nil {
		t.Fatalf("read ddl: %v", err)
	}
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("apply ddl: %v", err)
	}
	if err := Init(db); err != nil {
		t.Fatalf("store init: %v", err)
	}
}

func TestSettingStoreCRUD(t *testing.T) {
	setupSettingTestDB(t)
	ss := C().Setting()

	// 空表查询不存在的 key 返回 nil, nil
	item, err := ss.Get("missing")
	if err != nil || item != nil {
		t.Fatalf("Get missing = (%+v, %v), want (nil, nil)", item, err)
	}

	// Create 新增
	if err := ss.Create(&model.SystemSetting{
		Key:         constant.SettingKeyRequestLogEnabled,
		Value:       "true",
		ValueType:   "bool",
		Description: "日志开关",
	}); err != nil {
		t.Fatalf("Create 1: %v", err)
	}
	if err := ss.Create(&model.SystemSetting{
		Key:         constant.SettingKeyCacheSyncKeys,
		Value:       `["request_log_enabled"]`,
		ValueType:   "json",
		Description: "缓存同步列表",
	}); err != nil {
		t.Fatalf("Create 2: %v", err)
	}

	// Get
	got, err := ss.Get(constant.SettingKeyRequestLogEnabled)
	if err != nil || got == nil || got.Value != "true" || got.ValueType != "bool" {
		t.Fatalf("Get = (%+v, %v)", got, err)
	}

	// UpdateValue
	if err := ss.UpdateValue(constant.SettingKeyRequestLogEnabled, "false"); err != nil {
		t.Fatalf("UpdateValue: %v", err)
	}
	got, err = ss.Get(constant.SettingKeyRequestLogEnabled)
	if err != nil || got == nil || got.Value != "false" {
		t.Fatalf("Get after UpdateValue = (%+v, %v)", got, err)
	}

	// GetByKeys
	byKeys, err := ss.GetByKeys([]string{constant.SettingKeyRequestLogEnabled, "not_exist"})
	if err != nil || len(byKeys) != 1 || byKeys[0].Key != constant.SettingKeyRequestLogEnabled {
		t.Fatalf("GetByKeys = (%+v, %v)", byKeys, err)
	}
	emptyKeys, err := ss.GetByKeys(nil)
	if err != nil || len(emptyKeys) != 0 {
		t.Fatalf("GetByKeys(nil) = (%+v, %v)", emptyKeys, err)
	}

	// List
	all, err := ss.List()
	if err != nil || len(all) != 2 {
		t.Fatalf("List = (%+v, %v), want 2 items", all, err)
	}

	// Update 覆盖更新
	if err := ss.Update(&model.SystemSetting{
		Key:         constant.SettingKeyRequestLogEnabled,
		Value:       "true",
		ValueType:   "bool",
		Description: "更新说明",
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err = ss.Get(constant.SettingKeyRequestLogEnabled)
	if err != nil || got == nil || got.Value != "true" || got.Description != "更新说明" {
		t.Fatalf("Get after Update = (%+v, %v)", got, err)
	}

	// Delete
	if err := ss.Delete(constant.SettingKeyRequestLogEnabled); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err = ss.Get(constant.SettingKeyRequestLogEnabled)
	if err != nil || got != nil {
		t.Fatalf("Get after Delete = (%+v, %v), want (nil, nil)", got, err)
	}
}
