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

// SettingVO 是面向前端的系统配置视图：数据库记录 + 代码内置的展示元数据。
// 展示元数据不落库，避免污染面向数据库的 model.SystemSetting。
type SettingVO struct {
	model.SystemSetting
	Name     string            `json:"name,omitempty"`
	Category string            `json:"category,omitempty"`
	Options  []SettingOptionVO `json:"options,omitempty"`
}

// SettingOptionVO 是可枚举配置的候选值展示结构。
type SettingOptionVO struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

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
func (s *SettingService) Get(key string) (*SettingVO, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, &settingValidationError{msg: "配置键不能为空"}
	}
	item, err := store.C().Setting().Get(key)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, nil
	}
	vo := newSettingVO(*item)
	return &vo, nil
}

// GetByKeys 按 key 列表批量查询系统配置。
func (s *SettingService) GetByKeys(keys []string) ([]model.SystemSetting, error) {
	return store.C().Setting().GetByKeys(keys)
}

// List 查询全部系统配置，并自动合并代码定义的内置默认值。
func (s *SettingService) List() ([]SettingVO, error) {
	dbItems, err := store.C().Setting().List()
	if err != nil {
		return nil, err
	}

	result := make([]SettingVO, 0, len(constant.BuiltinSettings))
	dbMap := make(map[string]model.SystemSetting, len(dbItems))
	for _, item := range dbItems {
		dbMap[item.Key] = item
	}

	for _, info := range constant.BuiltinSettings {
		if item, ok := dbMap[info.Key]; ok {
			result = append(result, newSettingVO(item))
		} else {
			result = append(result, newSettingVO(model.SystemSetting{
				Key:         info.Key,
				Value:       info.Default,
				ValueType:   info.ValueType,
				Description: info.Description,
			}))
		}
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
	normalized, err := validateSettingValue(item.ValueType, item.Value)
	if err != nil {
		return err
	}
	item.Value = normalized
	return store.C().Setting().Create(item)
}

// Update 校验并更新指定系统配置的值。若配置不存在且在内置清单中，则执行 Create。
func (s *SettingService) Update(key, value string) (*SettingVO, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, &settingValidationError{msg: "配置键不能为空"}
	}
	info := builtinSettingInfo(key)
	if info == nil {
		return nil, ErrSettingNotFound
	}

	existing, err := store.C().Setting().Get(key)
	if err != nil {
		return nil, err
	}

	var vType, desc string
	if existing != nil {
		vType = existing.ValueType
	} else {
		vType = info.ValueType
		desc = info.Description
	}

	normalized, err := validateSettingValue(vType, value)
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

	return s.Get(key)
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

func validateSettingValue(valueType, raw string) (string, error) {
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

// newSettingVO 构造面向前端的配置视图，并补上内置配置的名称、分类与缺省说明。
func newSettingVO(item model.SystemSetting) SettingVO {
	vo := SettingVO{SystemSetting: item}
	info := builtinSettingInfo(item.Key)
	if info == nil {
		return vo
	}
	vo.Name = info.Name
	vo.Category = info.Category
	if vo.Description == "" {
		vo.Description = info.Description
	}
	if len(info.Options) > 0 {
		vo.Options = make([]SettingOptionVO, 0, len(info.Options))
		for _, opt := range info.Options {
			vo.Options = append(vo.Options, SettingOptionVO{Value: opt.Value, Label: opt.Label})
		}
	}
	return vo
}

// builtinSettingInfo 返回 key 对应的内置配置元数据；代码未定义的 key 返回 nil。
func builtinSettingInfo(key string) *constant.SettingInfo {
	for i := range constant.BuiltinSettings {
		if constant.BuiltinSettings[i].Key == key {
			return &constant.BuiltinSettings[i]
		}
	}
	return nil
}
