package pgxdb

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sousair/gocore/pkg/telemetry"
)

const (
	defaultConnectAttempts = 6
	defaultConnectBackoff  = time.Second
	maxConnectBackoff      = 30 * time.Second
)

// ConnectRetry bounds the boot-time wait for Postgres: Attempts tries in
// total, with Backoff as the first delay, doubling after each failure up to a
// 30s cap.
type ConnectRetry struct {
	Attempts int
	Backoff  time.Duration
}

// ConnectRetryFromEnv reads <prefix>_PG_CONNECT_ATTEMPTS and
// <prefix>_PG_CONNECT_BACKOFF, defaulting each when unset or empty. A set but
// unparseable or non-positive value is an error rather than a silent default,
// so a typo fails boot instead of changing the wait unnoticed.
func ConnectRetryFromEnv(prefix string) (ConnectRetry, error) {
	attemptsKey := prefix + "_PG_CONNECT_ATTEMPTS"
	backoffKey := prefix + "_PG_CONNECT_BACKOFF"
	retry := ConnectRetry{Attempts: defaultConnectAttempts, Backoff: defaultConnectBackoff}

	if raw := os.Getenv(attemptsKey); raw != "" {
		attempts, err := strconv.Atoi(raw)
		if err != nil || attempts < 1 {
			return ConnectRetry{}, fmt.Errorf("pgxdb: %s=%q: want a positive integer", attemptsKey, raw)
		}
		retry.Attempts = attempts
	}
	if raw := os.Getenv(backoffKey); raw != "" {
		backoff, err := time.ParseDuration(raw)
		if err != nil || backoff <= 0 {
			return ConnectRetry{}, fmt.Errorf("pgxdb: %s=%q: want a positive duration such as 1s", backoffKey, raw)
		}
		retry.Backoff = backoff
	}
	return retry, nil
}

// NewPoolWithRetry is NewPool that retries a failed first connection per
// retry. Each failed attempt except the last is logged at WARN; the final
// failure is returned wrapped with the attempts made and left for the caller to
// record. It stops early if ctx is cancelled, joining ctx.Err() with the last
// dial error. Attempts below 1 (such as a zero ConnectRetry) still make one
// attempt, and a Backoff of zero or less becomes the 1s default.
//
// Every connect failure is retried, including a bad DSN or a failed login, so
// a typo waits out the full retry window. Each attempt can block as long as the
// dial does: set connect_timeout in the DSN if packets may be dropped rather
// than refused.
func NewPoolWithRetry(ctx context.Context, dsn string, retry ConnectRetry, opts ...Option) (*pgxpool.Pool, error) {
	retry.Attempts = max(retry.Attempts, 1)
	if retry.Backoff <= 0 {
		retry.Backoff = defaultConnectBackoff
	}
	var pool *pgxpool.Pool
	attemptsMade, err := retryWithBackoff(ctx, retry.Attempts, retry.Backoff, func(attempt int) error {
		var err error
		pool, err = NewPool(ctx, dsn, opts...)
		if err != nil && attempt < retry.Attempts {
			slog.WarnContext(ctx, "pgx connect failed, retrying",
				slog.String("event", "pgxdb.connect_retry"),
				slog.Int("attempt", attempt),
				telemetry.Err(err))
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("pgxdb: connect failed after %d attempt(s): %w", attemptsMade, err)
	}
	return pool, nil
}

// retryWithBackoff calls fn (passing the 1-based attempt number) until it
// succeeds, up to attempts times, doubling the delay after each failure. It
// returns the number of attempts made and the last error, or ctx.Err() wrapped
// with the last error if ctx is cancelled while waiting.
func retryWithBackoff(ctx context.Context, attempts int, base time.Duration, fn func(attempt int) error) (int, error) {
	var err error
	delay := min(base, maxConnectBackoff)
	for attempt := 1; attempt <= attempts; attempt++ {
		if err = fn(attempt); err == nil {
			return attempt, nil
		}
		if attempt == attempts {
			return attempt, err
		}
		select {
		case <-ctx.Done():
			return attempt, fmt.Errorf("%w (last attempt: %w)", ctx.Err(), err)
		case <-time.After(delay):
		}
		delay = nextConnectBackoff(delay)
	}
	return attempts, err
}

// nextConnectBackoff doubles delay, never exceeding maxConnectBackoff. The
// explicit cap check keeps a huge delay from overflowing into a negative one.
func nextConnectBackoff(delay time.Duration) time.Duration {
	if delay >= maxConnectBackoff {
		return maxConnectBackoff
	}
	return min(delay*2, maxConnectBackoff)
}
