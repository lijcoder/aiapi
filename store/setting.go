package store

import (
	"database/sql"
	"errors"
	"time"

	"github.com/lijcoder/aiapi/store/model"
)

// Setting 返回系统配置相关操作的命名空间。
func (s *Session) Setting() *SettingStore {
	return &SettingStore{s: s}
}

// SettingStore 是系统配置相关操作的命名空间。
type SettingStore struct {
	s *Session
}

// Get 按 key 查询单条系统配置
func (ss *SettingStore) Get(key string) (*model.SystemSetting, error) {
	var item model.SystemSetting
	err := ss.s.Query(
		`SELECT * FROM system_settings WHERE skey = :key`,
		map[string]any{"key": key},
	).Get(&item)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// GetByKeys 按 key 列表批量查询系统配置
func (ss *SettingStore) GetByKeys(keys []string) ([]model.SystemSetting, error) {
	if len(keys) == 0 {
		return []model.SystemSetting{}, nil
	}
	var items []model.SystemSetting
	err := ss.s.Query(
		`SELECT * FROM system_settings WHERE skey IN (:keys) ORDER BY id ASC`,
		map[string]any{"keys": keys},
	).Select(&items)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []model.SystemSetting{}, nil
	}
	return items, nil
}

// List 查询全部系统配置（按 id 升序）
func (ss *SettingStore) List() ([]model.SystemSetting, error) {
	var items []model.SystemSetting
	err := ss.s.Query(
		`SELECT * FROM system_settings ORDER BY id ASC`,
		nil,
	).Select(&items)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []model.SystemSetting{}, nil
	}
	return items, nil
}

// Create 新增一条系统配置，回填 ID
func (ss *SettingStore) Create(item *model.SystemSetting) error {
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}
	res, err := ss.s.Query(
		`INSERT INTO system_settings (skey, svalue, value_type, description, updated_at)
		 VALUES (:key, :value, :value_type, :description, :updated_at)`,
		map[string]any{
			"key":         item.Key,
			"value":       item.Value,
			"value_type":  item.ValueType,
			"description": item.Description,
			"updated_at":  updatedAt,
		},
	).Exec()
	if err != nil {
		return err
	}
	if id, err := res.LastInsertId(); err == nil {
		item.ID = id
	}
	item.UpdatedAt = updatedAt
	return nil
}

// Update 更新指定 key 的系统配置全部可变字段
func (ss *SettingStore) Update(item *model.SystemSetting) error {
	updatedAt := item.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}
	_, err := ss.s.Query(
		`UPDATE system_settings
		 SET svalue = :value, value_type = :value_type, description = :description, updated_at = :updated_at
		 WHERE skey = :key`,
		map[string]any{
			"key":         item.Key,
			"value":       item.Value,
			"value_type":  item.ValueType,
			"description": item.Description,
			"updated_at":  updatedAt,
		},
	).Exec()
	if err != nil {
		return err
	}
	item.UpdatedAt = updatedAt
	return nil
}

// UpdateValue 更新指定 key 的配置值
func (ss *SettingStore) UpdateValue(key, value string) error {
	_, err := ss.s.Query(
		`UPDATE system_settings SET svalue = :value, updated_at = :updated_at WHERE skey = :key`,
		map[string]any{
			"key":        key,
			"value":      value,
			"updated_at": time.Now(),
		},
	).Exec()
	return err
}

// Delete 按 key 删除一条系统配置
func (ss *SettingStore) Delete(key string) error {
	_, err := ss.s.Query(
		`DELETE FROM system_settings WHERE skey = :key`,
		map[string]any{"key": key},
	).Exec()
	return err
}
