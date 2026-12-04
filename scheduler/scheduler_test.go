package scheduler

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestSchedulerRunsAndStopsCleanly(t *testing.T) {
	s := New()
	var count atomic.Int32

	// 无效任务应被忽略
	s.Register(Job{Name: "invalid_interval", Interval: 0, Fn: func() error { return nil }})
	s.Register(Job{Name: "invalid_fn", Interval: time.Second, Fn: nil})

	s.Register(Job{
		Name:       "counter",
		Interval:   10 * time.Millisecond,
		RunOnStart: true,
		Fn: func() error {
			count.Add(1)
			return nil
		},
	})

	jobs := s.Jobs()
	if len(jobs) != 1 || jobs[0].Name != "counter" {
		t.Fatalf("Jobs() = %+v, want 1 job named counter", jobs)
	}

	stop := s.Start()
	if count.Load() < 1 {
		stop()
		t.Fatalf("RunOnStart did not execute immediately, count = %d", count.Load())
	}

	time.Sleep(35 * time.Millisecond)
	stop()
	// 重复 stop 应幂等且不 panic
	stop()

	if count.Load() < 2 {
		t.Fatalf("count = %d, want >= 2", count.Load())
	}
}

func TestSchedulerRecoversPanic(t *testing.T) {
	s := New()
	var ran atomic.Int32
	s.Register(Job{
		Name:       "panic_job",
		Interval:   10 * time.Millisecond,
		RunOnStart: true,
		Fn: func() error {
			ran.Add(1)
			panic("boom")
		},
	})
	stop := s.Start()
	stop()
	if ran.Load() < 1 {
		t.Fatalf("panic job should have run at least once")
	}
}

func TestNewDefaultRegistersSystemSettingJob(t *testing.T) {
	jobs := NewDefault().Jobs()
	found := false
	for _, j := range jobs {
		if j.Name == JobSyncSystemSettings {
			found = true
			if j.Interval != SystemSettingSyncInterval || !j.RunOnStart {
				t.Fatalf("unexpected sync job config: %+v", j)
			}
		}
	}
	if !found {
		t.Fatalf("JobSyncSystemSettings not registered in NewDefault(): %+v", jobs)
	}
}
