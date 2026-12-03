package pgxdb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

const unreachableDSN = "postgres://u:secretpw@127.0.0.1:1/db?sslmode=disable"

func TestRetryWithBackoff(t *testing.T) {
	t.Run("given a fn that fails twice/when retried/then it succeeds on the third attempt", func(t *testing.T) {
		calls := 0
		made, err := retryWithBackoff(context.Background(), 5, time.Millisecond, func(int) error {
			calls++
			if calls < 3 {
				return errors.New("refused")
			}
			return nil
		})
		if err != nil || calls != 3 || made != 3 {
			t.Fatalf("err=%v calls=%d made=%d, want nil/3/3", err, calls, made)
		}
	})

	t.Run("given a fn that always fails/when attempts run out/then the last error is returned", func(t *testing.T) {
		calls := 0
		made, err := retryWithBackoff(context.Background(), 3, time.Millisecond, func(int) error {
			calls++
			return fmt.Errorf("fail %d", calls)
		})
		if calls != 3 || made != 3 || err == nil || err.Error() != "fail 3" {
			t.Fatalf("err=%v calls=%d made=%d, want fail 3 after 3 calls", err, calls, made)
		}
	})

	t.Run("given a cancelled ctx/when waiting between attempts/then it returns ctx error joined with the last failure", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		made, err := retryWithBackoff(ctx, 10, time.Hour, func(int) error {
			cancel()
			return errors.New("dial refused")
		})
		if !errors.Is(err, context.Canceled) || made != 1 {
			t.Fatalf("err=%v made=%d, want context.Canceled after 1 attempt", err, made)
		}
		if !strings.Contains(err.Error(), "dial refused") {
			t.Errorf("error %q lost the dial cause", err)
		}
	})

	t.Run("given a base delay/when attempts fail/then each gap doubles", func(t *testing.T) {
		const base = 20 * time.Millisecond
		var stamps []time.Time
		_, _ = retryWithBackoff(context.Background(), 4, base, func(int) error {
			stamps = append(stamps, time.Now())
			return errors.New("fail")
		})
		for i, want := range []time.Duration{base, 2 * base, 4 * base} {
			// Lower bound only: upper bounds are flaky under CI scheduling.
			if got := stamps[i+1].Sub(stamps[i]); got < want {
				t.Errorf("gap %d = %v, want at least %v", i, got, want)
			}
		}
	})
}

func TestNextConnectBackoff(t *testing.T) {
	t.Run("given a small delay/when advanced/then it doubles", func(t *testing.T) {
		if got := nextConnectBackoff(time.Second); got != 2*time.Second {
			t.Fatalf("got %v, want 2s", got)
		}
	})

	t.Run("given a delay near the cap/when advanced/then it stops at the cap", func(t *testing.T) {
		if got := nextConnectBackoff(20 * time.Second); got != maxConnectBackoff {
			t.Fatalf("got %v, want %v", got, maxConnectBackoff)
		}
	})

	t.Run("given a delay that would overflow/when advanced/then it stays at the cap", func(t *testing.T) {
		if got := nextConnectBackoff(time.Duration(1<<62 + 1)); got != maxConnectBackoff {
			t.Fatalf("got %v, want %v", got, maxConnectBackoff)
		}
	})
}

func TestConnectRetryFromEnv(t *testing.T) {
	t.Run("given no env vars/when read/then the defaults apply", func(t *testing.T) {
		t.Setenv("TESTAPP_PG_CONNECT_ATTEMPTS", "")
		t.Setenv("TESTAPP_PG_CONNECT_BACKOFF", "")
		got, err := ConnectRetryFromEnv("TESTAPP")
		want := ConnectRetry{Attempts: 6, Backoff: time.Second}
		if err != nil || got != want {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	})

	t.Run("given both env vars/when read/then they override the defaults", func(t *testing.T) {
		t.Setenv("TESTAPP_PG_CONNECT_ATTEMPTS", "3")
		t.Setenv("TESTAPP_PG_CONNECT_BACKOFF", "250ms")
		got, err := ConnectRetryFromEnv("TESTAPP")
		want := ConnectRetry{Attempts: 3, Backoff: 250 * time.Millisecond}
		if err != nil || got != want {
			t.Fatalf("got %+v, %v; want %+v", got, err, want)
		}
	})

	badValues := []struct{ name, key, value string }{
		{"garbage attempts", "ATTEMPTS", "many"},
		{"zero attempts", "ATTEMPTS", "0"},
		{"negative attempts", "ATTEMPTS", "-2"},
		{"garbage backoff", "BACKOFF", "soon"},
		{"zero backoff", "BACKOFF", "0s"},
		{"negative backoff", "BACKOFF", "-1s"},
		{"backoff without unit", "BACKOFF", "5"},
	}
	for _, tc := range badValues {
		t.Run("given "+tc.name+"/when read/then it returns an error", func(t *testing.T) {
			t.Setenv("TESTAPP_PG_CONNECT_"+tc.key, tc.value)
			if got, err := ConnectRetryFromEnv("TESTAPP"); err == nil {
				t.Fatalf("got %+v, want error", got)
			}
		})
	}
}

func TestNewPoolWithRetry(t *testing.T) {
	t.Run("given an unreachable db/when attempts run out/then the error counts them", func(t *testing.T) {
		pool, err := NewPoolWithRetry(context.Background(), unreachableDSN, ConnectRetry{Attempts: 2, Backoff: time.Millisecond})
		if pool != nil || err == nil {
			t.Fatalf("pool=%v err=%v, want nil pool and error", pool, err)
		}
		if !strings.Contains(err.Error(), "after 2 attempt(s)") {
			t.Errorf("error %q lacks attempt count", err)
		}
	})

	t.Run("given a zero ConnectRetry/when connecting/then it still tries once", func(t *testing.T) {
		pool, err := NewPoolWithRetry(context.Background(), unreachableDSN, ConnectRetry{})
		if pool != nil || err == nil {
			t.Fatalf("pool=%v err=%v, want nil pool and error", pool, err)
		}
		if !strings.Contains(err.Error(), "after 1 attempt(s)") {
			t.Errorf("error %q lacks attempt count", err)
		}
	})

	t.Run("given zero Backoff/when connecting/then it falls back to the default delay", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, err := NewPoolWithRetry(ctx, unreachableDSN, ConnectRetry{Attempts: 3})
		// A zero delay would burn all 3 attempts at once; the 1s default waits
		// until ctx expires after attempt 1.
		if !strings.Contains(err.Error(), "after 1 attempt(s)") || time.Since(start) > time.Second {
			t.Errorf("err=%v elapsed=%v, want 1 attempt then ctx expiry", err, time.Since(start))
		}
	})

	t.Run("given an already-cancelled ctx/when connecting/then it stops after one attempt", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := NewPoolWithRetry(ctx, unreachableDSN, ConnectRetry{Attempts: 5, Backoff: time.Hour})
		if err == nil || !strings.Contains(err.Error(), "after 1 attempt(s)") || !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v, want 1 attempt wrapping context.Canceled", err)
		}
	})
}

func TestNewPoolWithRetryLogging(t *testing.T) {
	t.Run("given 3 attempts/when all fail/then exactly 2 retry records are logged and the password never leaks", func(t *testing.T) {
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		_, err := NewPoolWithRetry(context.Background(), unreachableDSN, ConnectRetry{Attempts: 3, Backoff: time.Millisecond})
		if err == nil {
			t.Fatal("want error")
		}
		assertRetryRecords(t, logs.Bytes(), 2)
		if strings.Contains(logs.String(), "secretpw") || strings.Contains(err.Error(), "secretpw") {
			t.Errorf("password leaked: logs=%s err=%v", logs.String(), err)
		}
	})
}

func assertRetryRecords(t *testing.T, logs []byte, want int) {
	t.Helper()
	var attempts []int
	for line := range bytes.SplitSeq(bytes.TrimSpace(logs), []byte("\n")) {
		var record struct {
			Event   string `json:"event"`
			Attempt int    `json:"attempt"`
		}
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatalf("bad log line %q: %v", line, err)
		}
		if record.Event == "pgxdb.connect_retry" {
			attempts = append(attempts, record.Attempt)
		}
	}
	if len(attempts) != want {
		t.Fatalf("retry records attempts=%v, want %d records", attempts, want)
	}
	for i, attempt := range attempts {
		if attempt != i+1 {
			t.Errorf("record %d has attempt=%d, want %d", i, attempt, i+1)
		}
	}
}
