package scheduler

import (
	"time"

	"github.com/lijcoder/aiapi/service"
)

const (
	// JobSyncSystemSettings 定时按需同步系统配置到本地缓存的任务名。
	JobSyncSystemSettings = "sync_system_settings"
	// SystemSettingSyncInterval 系统配置同步周期。
	SystemSettingSyncInterval = time.Minute

	// JobCleanupExpiredFiles 每日清理过期图床文件的任务名。
	JobCleanupExpiredFiles = "cleanup_expired_files"
	// FileCleanupDailyAt 图床过期文件清理时刻（本地时区）。
	FileCleanupDailyAt = "02:00"
)

// NewDefault 创建并注册系统默认的所有后台定时任务。
// 后续新增后台定时任务统一在此处集中登记。
func NewDefault() *Scheduler {
	s := New()
	s.Register(Job{
		Name:       JobSyncSystemSettings,
		Interval:   SystemSettingSyncInterval,
		RunOnStart: true,
		Fn: func() error {
			return service.NewLocalCacheSettingService().Refresh()
		},
	})
	s.Register(Job{
		Name:    JobCleanupExpiredFiles,
		DailyAt: FileCleanupDailyAt,
		Fn: func() error {
			_, err := service.NewFileHostService().CleanupExpired()
			return err
		},
	})
	return s
}

// StartDefault 启动系统默认定时任务集合，返回停止函数。
func StartDefault() func() {
	return NewDefault().Start()
}
