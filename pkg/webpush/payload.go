package webpush

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

const (
	// declarativeWebPushMagic marks a payload the browser shows itself, without a service worker.
	declarativeWebPushMagic = 8030
	// maxTitleRunes keeps the whole payload far below the push limit even when every rune escapes.
	maxTitleRunes = 200
	// maxPayloadBytes is the smallest payload size every push service accepts (RFC 8030 section 7.2).
	maxPayloadBytes = 4096
)

var (
	// ErrNavigateInvalid means Notification.Navigate is not an absolute http or https URL with a host.
	ErrNavigateInvalid = errors.New("webpush: navigate must be an absolute http(s) URL")
	// ErrPayloadTooLarge means the encoded payload is over the 4 KB push limit.
	ErrPayloadTooLarge = errors.New("webpush: payload exceeds 4096 bytes")
)

// Notification is what the browser shows for one push.
type Notification struct {
	Title string
	Body  string
	// Lang is the BCP 47 tag of Title and Body, for example "pt-BR".
	Lang string
	// Navigate is the absolute URL opened when the user taps the notification.
	Navigate string
	// Tag makes the push replace earlier banners of the same tag; empty stacks a new banner.
	Tag string
	// AppBadge sets the app badge; nil leaves it alone and a pointer to 0 clears it.
	AppBadge *int
}

type declarativePayload struct {
	WebPush int `json:"web_push"`
	// Mutable wakes the service worker before Safari shows the push, so it can close
	// the earlier banners of the same tag: WebKit posts every push as a new banner whatever its tag.
	Mutable      bool                    `json:"mutable,omitempty"`
	Notification declarativeNotification `json:"notification"`
}

type declarativeNotification struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Lang     string `json:"lang"`
	Navigate string `json:"navigate"`
	AppBadge *int   `json:"app_badge,omitempty"`
	Tag      string `json:"tag,omitempty"`
}

// DeclarativePayload encodes the Declarative Web Push message the browser shows
// itself and opens Navigate on a tap. A long title is cut to 200 runes. It
// returns ErrNavigateInvalid or ErrPayloadTooLarge when the message cannot be sent.
func DeclarativePayload(n Notification) ([]byte, error) {
	if err := validateNavigate(n.Navigate); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(declarativePayload{
		WebPush: declarativeWebPushMagic, Mutable: n.Tag != "",
		Notification: declarativeNotification{
			Title: truncateRunes(n.Title, maxTitleRunes), Body: n.Body, Lang: n.Lang,
			Navigate: n.Navigate, AppBadge: n.AppBadge, Tag: n.Tag,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("webpush: encode payload: %w", err)
	}
	if len(encoded) > maxPayloadBytes {
		return nil, ErrPayloadTooLarge
	}
	return encoded, nil
}

func validateNavigate(navigate string) error {
	parsed, err := url.Parse(navigate)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ErrNavigateInvalid
	}
	return nil
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}
