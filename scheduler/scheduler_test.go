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

func TestNextDaily(t *testing.T) {
	loc := time.Local
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"before clock", time.Date(2026, 12, 8, 1, 0, 0, 0, loc), time.Date(2026, 12, 8, 2, 0, 0, 0, loc)},
		{"after clock", time.Date(2026, 12, 8, 3, 0, 0, 0, loc), time.Date(2026, 12, 9, 2, 0, 0, 0, loc)},
		{"exactly at clock", time.Date(2026, 12, 8, 2, 0, 0, 0, loc), time.Date(2026, 12, 9, 2, 0, 0, 0, loc)},
	}
	for _, c := range cases {
		if got := nextDaily(c.now, 2, 0); !got.Equal(c.want) {
			t.Errorf("%s: nextDaily = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRegisterDailyJobValidation(t *testing.T) {
	s := New()
	s.Register(Job{Name: "both", Interval: time.Minute, DailyAt: "02:00", Fn: func() error { return nil }})
	s.Register(Job{Name: "bad-format", DailyAt: "2点", Fn: func() error { return nil }})
	s.Register(Job{Name: "daily", DailyAt: "02:00", Fn: func() error { return nil }})
	s.Register(Job{Name: "daily-run-on-start", DailyAt: "02:00", RunOnStart: true, Fn: func() error { return nil }})

	jobs := s.Jobs()
	if len(jobs) != 2 {
		t.Fatalf("Jobs() = %+v, want 2 valid daily jobs", jobs)
	}
	for _, j := range jobs {
		if j.DailyAt != "02:00" {
			t.Fatalf("job %s DailyAt = %q, want 02:00", j.Name, j.DailyAt)
		}
		if j.RunOnStart {
			t.Fatalf("job %s RunOnStart should be ignored for daily job", j.Name)
		}
	}
}
