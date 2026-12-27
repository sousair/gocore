package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func TestErr(t *testing.T) {
	t.Run("given error/when attr/then key error and message value", func(t *testing.T) {
		a := Err(errors.New("boom"))
		if a.Key != "error" || a.Value.String() != "boom" {
			t.Fatalf("got %s=%s", a.Key, a.Value.String())
		}
	})
	t.Run("given nil/when attr/then <nil> value", func(t *testing.T) {
		if got := Err(nil).Value.String(); got != "<nil>" {
			t.Fatalf("got %q", got)
		}
	})
}

func logLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("unmarshal %q: %v", buf.String(), err)
	}
	return m
}

func TestTraceHandler(t *testing.T) {
	t.Run("given active span/when log/then trace_id and span_id injected", func(t *testing.T) {
		buf := &bytes.Buffer{}
		log := slog.New(newTraceHandler(slog.NewJSONHandler(buf, nil)))
		tp := sdktrace.NewTracerProvider() // no exporter: spans are real but unshipped
		ctx, span := tp.Tracer("test").Start(context.Background(), "op")
		log.InfoContext(ctx, "hello")
		span.End()
		m := logLine(t, buf)
		if m["trace_id"] != span.SpanContext().TraceID().String() {
			t.Fatalf("trace_id missing or wrong: %v", m["trace_id"])
		}
		if m["span_id"] == nil {
			t.Fatal("span_id missing")
		}
	})
	t.Run("given no span/when log/then no trace fields", func(t *testing.T) {
		buf := &bytes.Buffer{}
		log := slog.New(newTraceHandler(slog.NewJSONHandler(buf, nil)))
		log.InfoContext(context.Background(), "hello")
		if m := logLine(t, buf); m["trace_id"] != nil {
			t.Fatal("unexpected trace_id")
		}
	})
}

func TestCancelHandler(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancelExpired()

	tests := []struct {
		name  string
		ctx   context.Context
		level slog.Level
		err   error
		want  string
	}{
		{"given cancelled context and cancel error/when log error/then warn", cancelled, slog.LevelError, fmt.Errorf("query: %w", context.Canceled), "WARN"},
		{"given cancelled context and another error/when log error/then error", cancelled, slog.LevelError, errors.New("boom"), "ERROR"},
		{"given live context and cancel error/when log error/then error", context.Background(), slog.LevelError, context.Canceled, "ERROR"},
		{"given expired deadline/when log error/then error", expired, slog.LevelError, context.DeadlineExceeded, "ERROR"},
		{"given expired deadline and cancel error/when log error/then error", expired, slog.LevelError, context.Canceled, "ERROR"},
		{"given cancelled context and a joined real error/when log error/then error", cancelled, slog.LevelError, errors.Join(errors.New("duplicate key"), context.Canceled), "ERROR"},
		{"given cancelled context and a failed rollback/when log error/then error", cancelled, slog.LevelError, fmt.Errorf("insert: duplicate key; rollback: %w", context.Canceled), "ERROR"},
		{"given cancelled context and cancel mentioned midway/when log error/then error", cancelled, slog.LevelError, errors.New("context canceled, then boom"), "ERROR"},
		{"given cancelled context/when log info/then info", cancelled, slog.LevelInfo, context.Canceled, "INFO"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			log := slog.New(newCancelHandler(slog.NewJSONHandler(buf, nil)))
			log.Log(tt.ctx, tt.level, "op_failed", Err(tt.err))
			if got := logLine(t, buf)["level"]; got != tt.want {
				t.Fatalf("want level %s, got %v", tt.want, got)
			}
		})
	}
	t.Run("given a grouped logger/when a cancelled request logs its error/then warn", func(t *testing.T) {
		buf := &bytes.Buffer{}
		log := slog.New(newCancelHandler(slog.NewJSONHandler(buf, nil))).WithGroup("req")
		log.ErrorContext(cancelled, "op_failed", Err(context.Canceled))
		if got := logLine(t, buf)["level"]; got != "WARN" {
			t.Fatalf("want level WARN, got %v", got)
		}
	})
	t.Run("given LOG_LEVEL error/when a cancelled request is lowered/then dropped", func(t *testing.T) {
		buf := &bytes.Buffer{}
		log := slog.New(newCancelHandler(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelError})))
		log.ErrorContext(cancelled, "op_failed", Err(context.Canceled))
		if buf.Len() != 0 {
			t.Fatalf("want no record, got %q", buf.String())
		}
	})
}

func TestLevelHandler(t *testing.T) {
	t.Run("given min warn/when debug record/then suppressed", func(t *testing.T) {
		buf := &bytes.Buffer{}
		log := slog.New(newLevelHandler(slog.LevelWarn, slog.NewJSONHandler(buf, nil)))
		log.DebugContext(context.Background(), "hello")
		if buf.Len() != 0 {
			t.Fatalf("expected no output, got %q", buf.String())
		}
	})
	t.Run("given min warn/when info record/then suppressed", func(t *testing.T) {
		buf := &bytes.Buffer{}
		log := slog.New(newLevelHandler(slog.LevelWarn, slog.NewJSONHandler(buf, nil)))
		log.InfoContext(context.Background(), "hello")
		if buf.Len() != 0 {
			t.Fatalf("expected no output, got %q", buf.String())
		}
	})
	t.Run("given min warn/when warn record/then passes", func(t *testing.T) {
		buf := &bytes.Buffer{}
		log := slog.New(newLevelHandler(slog.LevelWarn, slog.NewJSONHandler(buf, nil)))
		log.WarnContext(context.Background(), "hello")
		if buf.Len() == 0 {
			t.Fatal("expected output, got none")
		}
	})
}

func TestFanoutHandler(t *testing.T) {
	t.Run("given two sinks/when log/then both receive record", func(t *testing.T) {
		a, b := &bytes.Buffer{}, &bytes.Buffer{}
		log := slog.New(newFanoutHandler(slog.NewJSONHandler(a, nil), slog.NewJSONHandler(b, nil)))
		log.InfoContext(context.Background(), "x")
		if a.Len() == 0 || b.Len() == 0 {
			t.Fatal("fanout did not reach both sinks")
		}
	})
}
