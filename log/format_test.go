package log

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

func TestFormatterConcurrentWrites(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewFormatter(&buf, slog.LevelInfo))

	const n = 50
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			logger.Error("concurrent", "i", i)
		}(i)
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != n {
		t.Fatalf("lines = %d, want %d", len(lines), n)
	}
	for _, line := range lines {
		if !strings.Contains(line, "concurrent") || strings.Count(line, "[ERROR]") != 1 {
			t.Fatalf("interleaved log line: %q", line)
		}
	}
}
