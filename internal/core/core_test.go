package core

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWindows(t *testing.T) {
	const minute = int64(time.Minute / time.Millisecond)
	const now = 100 * minute
	for _, tc := range []struct {
		provider, ttl string
		expires, due  int64
	}{
		{"claude", "1h", now + 60*minute, now + 55*minute},
		{"claude", "5m", now + 5*minute, now + 4*minute},
		{"claude", "5m", now + 2*minute, now + minute},
		{"claude", "1h", now + 7*minute, now + 2*minute},
		{"codex", "", 0, now + 23*minute},
		{"ccr", "", now + 25*minute, now + 23*minute},
		{"ccr", "", now + 20*minute, now + 18*minute},
	} {
		p, err := Schedule(tc.provider, tc.ttl, tc.expires, now)
		if err != nil || p.Due != tc.due {
			t.Errorf("%+v => %+v %v", tc, p, err)
		}
	}
	for _, expiry := range []int64{0, now - 1, now + minute, now + 6*minute} {
		if _, err := Schedule("claude", "5m", expiry, now); err == nil {
			t.Errorf("accepted deadline %d", expiry)
		}
	}
	if _, err := Schedule("ccr", "", now+2*minute, now); err == nil {
		t.Fatal("accepted a routed request that missed its refresh time")
	}
	if _, err := Schedule("claude", "1h", now+5*minute, now); err == nil {
		t.Fatal("accepted an hourly cache too close to expiry")
	}
	if _, err := Schedule("claude", "", now+2*minute, now); err == nil {
		t.Fatal("guessed a TTL")
	}
}

func TestGuardrails(t *testing.T) {
	var s Session
	arm := func() {
		t.Helper()
		if err := s.Arm("codex", "model", "turn", "", 0, 100); err != nil {
			t.Fatal(err)
		}
	}
	arm()
	if s.Claim("turn", "model", s.Due-1) || s.Claim("stale", "model", s.Due) {
		t.Fatal("early or stale claim")
	}
	if s.Claim("turn", "other", s.Due) || s.State != "cancelled" {
		t.Fatal("model change")
	}
	arm()
	if s.Claim("turn", "model", 100+(25*time.Minute).Milliseconds()) || s.State != "expired" {
		t.Fatal("late wakeup")
	}
	arm()
	s.Cancel()
	if s.Claim("turn", "model", s.Due) {
		t.Fatal("cancelled")
	}
	arm()
	if !s.Claim("turn", "model", s.Due) || s.Claim("turn", "model", s.Due) {
		t.Fatal("duplicate claim")
	}
	if s.Record("turn", &Usage{Input: 100, Cached: 101}) == nil {
		t.Fatal("bad usage")
	}
	if err := s.Record("turn", nil); err != nil || s.Stats.Measured != 0 || s.State != "unmeasured" {
		t.Fatal("missing usage counted")
	}
}

func TestConcurrentClaimsAcrossAdapters(t *testing.T) {
	d := Store(t.TempDir())
	for _, host := range []string{"claude", "codex"} {
		_, err := d.Update(host, "same-id", func(s *Session) error { return s.Arm(host, "m", "key", "5m", 300000, 0) })
		if err != nil {
			t.Fatal(err)
		}
		var won atomic.Int32
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := d.Update(host, "same-id", func(s *Session) error {
					if s.Claim("key", "m", s.Due) {
						won.Add(1)
					}
					return nil
				})
				if err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if won.Load() != 1 {
			t.Fatalf("claimed %d times", won.Load())
		}
		_, err = d.Update(host, "same-id", func(s *Session) error { return s.Record("key", &Usage{Input: 100, Cached: 90, Output: 1}) })
		if err != nil {
			t.Fatal(err)
		}
	}
	total, err := d.Totals()
	if err != nil || total != (Stats{Attempts: 2, Measured: 2, Usage: Usage{Input: 200, Cached: 180, Output: 2}}) {
		t.Fatal(total, err)
	}
	entries, err := os.ReadDir(string(d))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("expected private files", err)
		}
	}
}
