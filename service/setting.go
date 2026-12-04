package service

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

// ErrSettingNotFound 表示指定的系统配置项不存在。
var ErrSettingNotFound = errors.New("system setting not found")

type settingValidationError struct{ msg string }

func (e *settingValidationError) Error() string { return e.msg }

// IsSettingValidationError 判断错误是否为配置参数校验错误。
func IsSettingValidationError(err error) bool {
	var target *settingValidationError
	return errors.As(err, &target)
}

// SettingService 负责系统配置的持久化增删改查与值校验。
type SettingService struct{}

// NewSettingService 创建 SettingService。
func NewSettingService() *SettingService {
	return &SettingService{}
}

// Get 按 key 查询单条系统配置。
func (s *SettingService) Get(key string) (*model.SystemSetting, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, &settingValidationError{msg: "配置键不能为空"}
	}
	return store.C().Setting().Get(key)
}

// GetByKeys 按 key 列表批量查询系统配置。
func (s *SettingService) GetByKeys(keys []string) ([]model.SystemSetting, error) {
	return store.C().Setting().GetByKeys(keys)
}

// List 查询全部系统配置，并自动合并代码定义的内置默认值。
func (s *SettingService) List() ([]model.SystemSetting, error) {
	dbItems, err := store.C().Setting().List()
	if err != nil {
		return nil, err
	}

	result := make([]model.SystemSetting, 0, len(constant.BuiltinSettings))
	dbMap := make(map[string]model.SystemSetting, len(dbItems))
	for _, item := range dbItems {
		dbMap[item.Key] = item
	}

	for _, info := range constant.BuiltinSettings {
		if item, ok := dbMap[info.Key]; ok {
			if item.Description == "" {
				item.Description = info.Description
			}
			result = append(result, item)
			delete(dbMap, info.Key)
		} else {
			result = append(result, model.SystemSetting{
				Key:         info.Key,
				Value:       info.Default,
				ValueType:   info.ValueType,
				Description: info.Description,
			})
		}
	}

	for _, item := range dbMap {
		result = append(result, item)
	}

	return result, nil
}

// Create 新增一条系统配置。
func (s *SettingService) Create(item *model.SystemSetting) error {
	if item == nil {
		return &settingValidationError{msg: "配置项不能为空"}
	}
	item.Key = strings.TrimSpace(item.Key)
	if item.Key == "" {
		return &settingValidationError{msg: "配置键不能为空"}
	}
	if strings.TrimSpace(item.ValueType) == "" {
		item.ValueType = constant.SettingValueTypeString
	}
	normalized, err := validateSettingValue(item.Key, item.ValueType, item.Value)
	if err != nil {
		return err
	}
	item.Value = normalized
	return store.C().Setting().Create(item)
}

// Update 校验并更新指定系统配置的值。若配置不存在且在内置清单中，则执行 Create。
func (s *SettingService) Update(key, value string) (*model.SystemSetting, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, &settingValidationError{msg: "配置键不能为空"}
	}

	existing, err := store.C().Setting().Get(key)
	if err != nil {
		return nil, err
	}

	var vType, desc string
	if existing != nil {
		vType = existing.ValueType
	} else {
		found := false
		for _, info := range constant.BuiltinSettings {
			if info.Key == key {
				vType = info.ValueType
				desc = info.Description
				found = true
				break
			}
		}
		if !found {
			return nil, ErrSettingNotFound
		}
	}

	normalized, err := validateSettingValue(key, vType, value)
	if err != nil {
		return nil, err
	}

	if existing != nil {
		if err := store.C().Setting().UpdateValue(key, normalized); err != nil {
			return nil, err
		}
	} else {
		if err := store.C().Setting().Create(&model.SystemSetting{
			Key:         key,
			Value:       normalized,
			ValueType:   vType,
			Description: desc,
		}); err != nil {
			return nil, err
		}
	}

	return store.C().Setting().Get(key)
}

// Delete 删除指定 key 的系统配置。
func (s *SettingService) Delete(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return &settingValidationError{msg: "配置键不能为空"}
	}
	existing, err := store.C().Setting().Get(key)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrSettingNotFound
	}
	return store.C().Setting().Delete(existing.Key)
}

func validateSettingValue(key, valueType, raw string) (string, error) {
	if key == constant.SettingKeyCacheSyncKeys {
		var keys []string
		if err := json.Unmarshal([]byte(raw), &keys); err != nil {
			return "", &settingValidationError{msg: "缓存同步 Key 列表必须是合法的 JSON 字符串数组"}
		}
		cleaned := make([]string, 0, len(keys))
		seen := make(map[string]struct{}, len(keys))
		for _, k := range keys {
			k = strings.TrimSpace(k)
			if k == "" {
				return "", &settingValidationError{msg: "缓存同步 Key 列表不能包含空字符串"}
			}
			if k == constant.SettingKeyCacheSyncKeys {
				return "", &settingValidationError{msg: "缓存同步 Key 列表不能包含 cache_sync_keys 自身"}
			}
			if _, dup := seen[k]; dup {
				continue
			}
			seen[k] = struct{}{}
			cleaned = append(cleaned, k)
		}
		buf, err := json.Marshal(cleaned)
		if err != nil {
			return "", &settingValidationError{msg: "缓存同步 Key 列表序列化失败"}
		}
		return string(buf), nil
	}

	switch strings.ToLower(strings.TrimSpace(valueType)) {
	case constant.SettingValueTypeBool:
		v := strings.ToLower(strings.TrimSpace(raw))
		if v != "true" && v != "false" {
			return "", &settingValidationError{msg: "布尔类型配置值只能为 true 或 false"}
		}
		return v, nil
	case constant.SettingValueTypeInt:
		v := strings.TrimSpace(raw)
		if _, err := strconv.ParseInt(v, 10, 64); err != nil {
			return "", &settingValidationError{msg: "整数类型配置值格式非法"}
		}
		return v, nil
	case constant.SettingValueTypeJSON:
		v := strings.TrimSpace(raw)
		if !json.Valid([]byte(v)) {
			return "", &settingValidationError{msg: "JSON 类型配置值格式非法"}
		}
		return v, nil
	default:
		return raw, nil
	}
}
