package telemetry

import "log/slog"

const errKey = "error"

// Err is the one sanctioned way to attach an error to a log record. The key
// is "error" (never "err") so LogQL queries have a single name to target.
func Err(err error) slog.Attr {
	if err == nil {
		return slog.String(errKey, "<nil>")
	}
	return slog.String(errKey, err.Error())
}
