// Package webpush delivers encrypted Web Push messages (RFC 8030) to browser
// push services, signed with the server's VAPID key (RFC 8292).
//
// Client sends one message to one Subscription and reports a dead
// subscription as ErrGone. ValidateEndpoint is the SSRF allowlist a consumer
// applies to a browser-supplied endpoint before storing it, and ValidateKeys
// checks a VAPID key pair at boot. The client never follows redirects and
// keeps the endpoint URL, which is the device's secret, out of errors and
// spans. Client.Send does not check the endpoint, so consumers must call
// ValidateEndpoint before storing a subscription.
//
// DeclarativePayload builds the message body to pass to Client.Send.
package webpush
