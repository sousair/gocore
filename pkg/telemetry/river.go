package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const riverScope = "github.com/sousair/gocore/pkg/telemetry/river"

// traceparentKey is the job metadata key both River middlewares use to carry
// the W3C traceparent across the queue boundary.
const traceparentKey = "traceparent"

// retryWarnAttempts is how many failed attempts are logged as WARN before a job
// that still has attempts left is logged as ERROR. River's default of 25 attempts
// spans about 20 days, too long to wait for the first ERROR; with its default
// delays the fifth attempt comes about six minutes after the first.
const retryWarnAttempts = 4

// insertMiddleware injects the enqueuing trace's traceparent into every
// inserted job's metadata (JSON object), merging with whatever keys are
// already there rather than overwriting them.
//
// Embeds river.MiddlewareDefaults (not the deprecated
// river.JobInsertMiddlewareDefaults) per the type's own deprecation notice in
// river v0.39.0.
type insertMiddleware struct{ river.MiddlewareDefaults }

func (*insertMiddleware) InsertMany(ctx context.Context, manyParams []*rivertype.JobInsertParams, doInner func(context.Context) ([]*rivertype.JobInsertResult, error)) ([]*rivertype.JobInsertResult, error) {
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	if tp := carrier[traceparentKey]; tp != "" {
		for _, p := range manyParams {
			meta := map[string]any{}
			if len(p.Metadata) > 0 {
				_ = json.Unmarshal(p.Metadata, &meta)
			}
			meta[traceparentKey] = tp
			if b, err := json.Marshal(meta); err == nil {
				p.Metadata = b
			}
		}
	}
	return doInner(ctx)
}

// workerMiddleware extracts the enqueuing trace's traceparent (if present)
// from job metadata and starts a root span for the work attempt linked into
// that trace, then logs "river.job_failed" on error, at the level failureLevel
// picks. The error is always returned unchanged so River's retry/discard semantics are untouched. It
// also records the river.job.duration histogram.
type workerMiddleware struct {
	river.MiddlewareDefaults
	duration metric.Float64Histogram
}

func (m *workerMiddleware) Work(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
	meta := map[string]any{}
	if len(job.Metadata) > 0 {
		_ = json.Unmarshal(job.Metadata, &meta)
	}
	if tp, _ := meta[traceparentKey].(string); tp != "" {
		ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier{traceparentKey: tp})
	}

	tracer := otel.Tracer(riverScope)
	ctx, span := tracer.Start(ctx, "river.work "+job.Kind,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("river.kind", job.Kind),
			attribute.String("river.queue", job.Queue),
			attribute.Int("river.attempt", job.Attempt),
		))
	defer span.End()

	start := time.Now()
	err := doInner(ctx)
	outcome := "success"
	if err != nil {
		outcome = "error"
		RecordError(span, err, err.Error())
		// WithoutCancel: failureLevel has already decided, so newCancelHandler
		// must not lower an ERROR because the job's context was cancelled.
		slog.Log(context.WithoutCancel(ctx), failureLevel(job, err),
			fmt.Sprintf("river.work %s attempt=%d failed: %s", job.Kind, job.Attempt, err.Error()),
			Err(err),
			slog.String("event", "river.job_failed"),
			slog.String("kind", job.Kind), slog.String("queue", job.Queue), slog.Int("attempt", job.Attempt))
	}
	m.duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(
		attribute.String("river.kind", job.Kind),
		attribute.String("river.queue", job.Queue),
		attribute.String("river.outcome", outcome),
	))
	return err
}

// failureLevel is ERROR when the worker cancelled the job, on the last attempt,
// and on every attempt after retryWarnAttempts; otherwise WARN. A snooze is never
// ERROR, because River reschedules it without using up an attempt.
//
// It sees only what the worker returned. A cancel requested through the River
// client while attempts remain logs WARN, and an attempt that never returns (the
// process was killed) logs nothing.
func failureLevel(job *rivertype.JobRow, err error) slog.Level {
	var snoozed *rivertype.JobSnoozeError
	if errors.As(err, &snoozed) {
		return slog.LevelWarn
	}
	var cancelled *rivertype.JobCancelError
	if errors.As(err, &cancelled) || job.Attempt >= job.MaxAttempts || job.Attempt > retryWarnAttempts {
		return slog.LevelError
	}
	return slog.LevelWarn
}

// RiverInsertMiddleware injects the enqueuing trace's traceparent into every
// inserted job's metadata (merged with any existing keys, never overwriting
// them).
func RiverInsertMiddleware() rivertype.JobInsertMiddleware { return &insertMiddleware{} }

// RiverWorkerMiddleware extracts the traceparent from a job's metadata,
// starts a root span linked to the enqueuing trace, and logs
// "river.job_failed" (with telemetry.Err) when the job errors: WARN for the first
// four attempts while River will retry, ERROR after that, on the last attempt and
// when the worker cancels the job. A worker that returns its error must not log
// it too. Errors are always returned unchanged so River's retry semantics are
// untouched.
//
// A job whose last attempt never returns, because the process was killed, is
// discarded by River without a "river.job_failed" ERROR.
func RiverWorkerMiddleware() rivertype.WorkerMiddleware {
	hist, err := otel.Meter(riverScope).Float64Histogram(
		"river.job.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of River job work attempts."),
		metric.WithExplicitBucketBoundaries(durationBuckets...),
	)
	if err != nil {
		panic(err)
	}
	return &workerMiddleware{duration: hist}
}

// RiverMiddleware is the convenience entry point apps pass to
// river.Config.Middleware.
func RiverMiddleware() []rivertype.Middleware {
	return []rivertype.Middleware{RiverInsertMiddleware(), RiverWorkerMiddleware()}
}
