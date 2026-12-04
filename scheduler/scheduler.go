package scheduler

import (
	"log/slog"
	"sync"
	"time"
)

// Job 定义一个周期性后台任务。
type Job struct {
	Name       string        // 任务唯一名称，用于日志与清单展示
	Interval   time.Duration // 执行周期（必须大于 0）
	RunOnStart bool          // 启动时是否先立即执行一次
	Fn         func() error  // 任务执行函数
}

// JobInfo 描述已注册定时任务的基本信息。
type JobInfo struct {
	Name       string
	Interval   time.Duration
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

// Register 注册一个定时任务；无效任务（Interval <= 0 或 Fn 为空）会被忽略。
func (s *Scheduler) Register(job Job) {
	if job.Interval <= 0 || job.Fn == nil {
		slog.Warn("[Scheduler] skip invalid job", "name", job.Name, "interval", job.Interval)
		return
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
		if job.RunOnStart {
			runJobSafely(job)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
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
