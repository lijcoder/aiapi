package scheduler

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Job 定义一个周期性或每日固定时刻执行的后台任务。
// Interval 与 DailyAt 二选一：
//   - Interval > 0：按固定周期执行，RunOnStart 可让它在启动时先跑一次
//   - DailyAt 非空：每天该时刻（本地时区，HH:MM）执行，不支持 RunOnStart
type Job struct {
	Name       string        // 任务唯一名称，用于日志与清单展示
	Interval   time.Duration // 执行周期（与 DailyAt 二选一）
	DailyAt    string        // 每日执行时刻，格式 HH:MM（与 Interval 二选一）
	RunOnStart bool          // 启动时是否先立即执行一次（仅 Interval 任务生效）
	Fn         func() error  // 任务执行函数
}

// JobInfo 描述已注册定时任务的基本信息。
type JobInfo struct {
	Name       string
	Interval   time.Duration
	DailyAt    string
	RunOnStart bool
}

// Scheduler 统一管理后台周期性定时任务的注册、启动与优雅停止。
type Scheduler struct {
	mu   sync.RWMutex
	jobs []Job
}

// New 创建定时任务调度器。
func New() *Scheduler {
	return &Scheduler{}
}

// Register 注册一个定时任务；无效任务（Fn 为空、Interval/DailyAt 缺失或同时设置、
// DailyAt 格式错误）会被忽略并打印告警。
func (s *Scheduler) Register(job Job) {
	if job.Fn == nil || (job.Interval <= 0 && strings.TrimSpace(job.DailyAt) == "") ||
		(job.Interval > 0 && strings.TrimSpace(job.DailyAt) != "") {
		slog.Warn("[Scheduler] skip invalid job", "name", job.Name, "interval", job.Interval)
		return
	}
	if job.DailyAt != "" {
		if _, _, err := parseDailyAt(job.DailyAt); err != nil {
			slog.Warn("[Scheduler] skip invalid job", "name", job.Name, "daily_at", job.DailyAt, "err", err)
			return
		}
		if job.RunOnStart {
			slog.Warn("[Scheduler] RunOnStart ignored for daily job", "name", job.Name, "daily_at", job.DailyAt)
			job.RunOnStart = false
		}
	}
	s.mu.Lock()
	s.jobs = append(s.jobs, job)
	s.mu.Unlock()
}

// Jobs 返回当前已注册的全部定时任务清单。
func (s *Scheduler) Jobs() []JobInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]JobInfo, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, JobInfo{
			Name:       j.Name,
			Interval:   j.Interval,
			DailyAt:    j.DailyAt,
			RunOnStart: j.RunOnStart,
		})
	}
	return out
}

// Start 启动所有已注册的定时任务，返回幂等的停止函数。
func (s *Scheduler) Start() func() {
	s.mu.RLock()
	jobs := append([]Job(nil), s.jobs...)
	s.mu.RUnlock()

	stop := make(chan struct{})
	var wg sync.WaitGroup

	for _, job := range jobs {
		job := job
		if job.RunOnStart && job.Interval > 0 {
			runJobSafely(job)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if job.DailyAt != "" {
				runDaily(job, stop)
				return
			}
			runInterval(job, stop)
		}()
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			wg.Wait()
		})
	}
}

func runInterval(job Job, stop <-chan struct{}) {
	ticker := time.NewTicker(job.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			runJobSafely(job)
		case <-stop:
			return
		}
	}
}

// runDaily 每天在 DailyAt 指定时刻执行一次。定时器按本地时区计算，
// 执行完后重新计算下一次触发点，因此执行耗时不会累积成漂移。
func runDaily(job Job, stop <-chan struct{}) {
	hour, minute, err := parseDailyAt(job.DailyAt)
	if err != nil {
		return
	}
	timer := time.NewTimer(time.Until(nextDaily(time.Now(), hour, minute)))
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			runJobSafely(job)
			timer.Reset(time.Until(nextDaily(time.Now(), hour, minute)))
		case <-stop:
			return
		}
	}
}

func parseDailyAt(v string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", strings.TrimSpace(v))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid daily time %q, want HH:MM", v)
	}
	return t.Hour(), t.Minute(), nil
}

// nextDaily 返回 now 之后（严格大于）最近的下一个 hour:minute 时刻。
func nextDaily(now time.Time, hour, minute int) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func runJobSafely(job Job) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("[Scheduler] job panicked", "job", job.Name, "panic", r)
		}
	}()
	if err := job.Fn(); err != nil {
		slog.Error("[Scheduler] job failed", "job", job.Name, "err", err)
	}
}
