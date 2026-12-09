package webpush

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateEndpoint(t *testing.T) {
	allowed := []string{
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://android.googleapis.com/gcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://web.push.apple.com/x",
		"https://api.push.apple.com/x",
		"https://FCM.googleapis.com/x",
		"https://wns2-par02p.notify.windows.com/w/?token=x",
		"https://a.b.push.services.mozilla.com/x",
	}
	for _, endpoint := range allowed {
		require.NoError(t, ValidateEndpoint(endpoint), endpoint)
	}
	rejected := []string{
		"http://fcm.googleapis.com/x",
		"https://evil.com/x",
		"https://push.apple.com.evil.com/x",
		"https://evilpush.apple.com/x",
		"https://push.apple.com/x",
		"https://user@fcm.googleapis.com/x",
		"https://fcm.googleapis.com:8443/x",
		"https://localhost/x",
		"",
		"::",
	}
	for _, endpoint := range rejected {
		require.ErrorIs(t, ValidateEndpoint(endpoint), ErrEndpointNotAllowed, endpoint)
	}
}
