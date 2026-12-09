package webpush

import (
	"context"
	"errors"
	"time"
)

// ErrGone means the push service no longer knows the subscription (404 or 410):
// the caller should delete it.
var ErrGone = errors.New("webpush: subscription gone")

// Urgency is the RFC 8030 Urgency header: how eagerly the push service wakes the device.
type Urgency string

const (
	// UrgencyHigh wakes the device promptly.
	UrgencyHigh Urgency = "high"
	// UrgencyNormal lets the push service batch delivery.
	UrgencyNormal Urgency = "normal"
)

// Subscription is a browser's PushSubscription: where to post and the keys to encrypt with.
type Subscription struct {
	// Endpoint is the push service URL. Treat it as a secret.
	Endpoint string
	// P256dh is the browser's base64url public key.
	P256dh string
	// Auth is the browser's base64url authentication secret.
	Auth string
}

// Options tunes one delivery.
type Options struct {
	// TTL is how long the push service keeps the message for an offline device.
	TTL     time.Duration
	Urgency Urgency
}

// Sender posts payload to a subscription. It returns ErrGone when the push
// service says the subscription is dead, and any other error for a failed delivery.
type Sender interface {
	Send(ctx context.Context, sub Subscription, payload []byte, opts Options) error
}
