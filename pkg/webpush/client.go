package webpush

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	webpushgo "github.com/SherClockHolmes/webpush-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/sousair/gocore/pkg/telemetry"
)

const scopeName = "github.com/sousair/gocore/pkg/webpush"

// sendTimeout bounds one delivery: a hung push service must not hold a worker.
const sendTimeout = 15 * time.Second

// Client sends Web Push messages signed with one VAPID key pair.
type Client struct {
	publicKey, privateKey, subject string
	httpClient                     *http.Client
}

var _ Sender = (*Client)(nil)

// NewClient builds a Client. publicKey and privateKey are the base64url VAPID
// pair; subject is the VAPID contact (an https or mailto URL the push service
// can reach). httpClient may be nil for a default with a 15 s timeout. A
// non-nil client is copied and its redirect policy replaced: a push service
// answers directly, so a 3xx is a failure, and following it would let an
// endpoint bounce the request to an internal address.
func NewClient(publicKey, privateKey, subject string, httpClient *http.Client) *Client {
	pushClient := &http.Client{Timeout: sendTimeout}
	if httpClient != nil {
		copied := *httpClient
		pushClient = &copied
	}
	pushClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{publicKey: publicKey, privateKey: privateKey, subject: subject, httpClient: pushClient}
}

// Send posts payload to sub. It returns ErrGone for 404 and 410, and an
// error that never contains the endpoint URL for any other failure.
func (c *Client) Send(ctx context.Context, sub Subscription, payload []byte, opts Options) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	ctx, span := telemetry.TracerFromContext(ctx, scopeName).Start(ctx, "webpush.Send", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()
	span.SetAttributes(
		attribute.String("server.address", endpointHost(sub.Endpoint)),
		attribute.String("webpush.urgency", string(opts.Urgency)),
		attribute.Int64("webpush.ttl_seconds", int64(opts.TTL.Seconds())),
	)

	err := c.post(ctx, span, sub, payload, opts)
	switch {
	case errors.Is(err, ErrGone):
		span.SetAttributes(attribute.Bool("webpush.gone", true))
	case err != nil:
		telemetry.RecordError(span, err, err.Error())
	}
	return err
}

func (c *Client) post(ctx context.Context, span trace.Span, sub Subscription, payload []byte, opts Options) error {
	response, err := webpushgo.SendNotificationWithContext(ctx, payload,
		&webpushgo.Subscription{Endpoint: sub.Endpoint, Keys: webpushgo.Keys{Auth: sub.Auth, P256dh: sub.P256dh}},
		&webpushgo.Options{
			HTTPClient: c.httpClient, RecordSize: 0, Topic: "", VapidExpiration: time.Time{},
			Subscriber: c.subject, VAPIDPublicKey: c.publicKey, VAPIDPrivateKey: c.privateKey,
			TTL: int(opts.TTL.Seconds()), Urgency: webpushgo.Urgency(opts.Urgency),
		})
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err // the URL is the device's secret endpoint; keep it out of errors
		}
		return fmt.Errorf("webpush: send: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	span.SetAttributes(attribute.Int("http.response.status_code", response.StatusCode))
	switch {
	case response.StatusCode == http.StatusNotFound, response.StatusCode == http.StatusGone:
		return ErrGone
	case response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices:
		return fmt.Errorf("webpush: push service answered %d", response.StatusCode)
	}
	return nil
}

// endpointHost is the only part of the endpoint safe to record: the path is the device secret.
func endpointHost(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
