package webpush

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeclarativePayload_WithTagIsMutable(t *testing.T) {
	badge := 3
	got, err := DeclarativePayload(Notification{
		Title: "Padaria Aurora", Body: "Padaria Aurora · R$ 23,90", Lang: "pt-BR",
		Navigate: "https://app.example.test/revisar", Tag: "revisao-1", AppBadge: &badge,
	})
	require.NoError(t, err)
	require.JSONEq(t, `{"web_push":8030,"mutable":true,"notification":{"title":"Padaria Aurora","body":"Padaria Aurora · R$ 23,90","lang":"pt-BR","navigate":"https://app.example.test/revisar","app_badge":3,"tag":"revisao-1"}}`, string(got))
	require.Equal(t, `{"web_push":8030,"mutable":true,"notification":{"title":"Padaria Aurora","body":"Padaria Aurora · R$ 23,90","lang":"pt-BR","navigate":"https://app.example.test/revisar","app_badge":3,"tag":"revisao-1"}}`, string(got))
}

func TestDeclarativePayload_WithoutTagIsNotMutable(t *testing.T) {
	got, err := DeclarativePayload(validNotification())
	require.NoError(t, err)
	require.NotContains(t, string(got), `"mutable"`)
	require.NotContains(t, string(got), `"tag"`)
}

func TestDeclarativePayload_LangPassesThrough(t *testing.T) {
	notification := validNotification()
	notification.Lang = "en-US"
	got, err := DeclarativePayload(notification)
	require.NoError(t, err)
	require.Contains(t, string(got), `"lang":"en-US"`)
}

func TestDeclarativePayload_TruncatesLongTitle(t *testing.T) {
	notification := validNotification()
	notification.Title = strings.Repeat("ã", 250)
	got, err := DeclarativePayload(notification)
	require.NoError(t, err)
	var decoded struct{ Notification struct{ Title string } }
	require.NoError(t, json.Unmarshal(got, &decoded))
	require.Equal(t, strings.Repeat("ã", 199)+"…", decoded.Notification.Title)
	require.Len(t, []rune(decoded.Notification.Title), 200)
}

func TestDeclarativePayload_AppBadge(t *testing.T) {
	got, err := DeclarativePayload(validNotification())
	require.NoError(t, err)
	require.NotContains(t, string(got), "app_badge")

	zero := 0
	notification := validNotification()
	notification.AppBadge = &zero
	got, err = DeclarativePayload(notification)
	require.NoError(t, err)
	require.Contains(t, string(got), `"app_badge":0`)
}

func TestDeclarativePayload_RejectsInvalidNavigate(t *testing.T) {
	for _, navigate := range []string{"/revisar", "", "ftp://app.example.test/x", "https:///revisar", "::"} {
		notification := validNotification()
		notification.Navigate = navigate
		_, err := DeclarativePayload(notification)
		require.ErrorIs(t, err, ErrNavigateInvalid, navigate)
	}
}

func TestDeclarativePayload_RejectsOversizedPayload(t *testing.T) {
	notification := validNotification()
	notification.Body = strings.Repeat("a", 5000)
	_, err := DeclarativePayload(notification)
	require.ErrorIs(t, err, ErrPayloadTooLarge)
}

func validNotification() Notification {
	return Notification{Title: "Padaria Aurora", Body: "R$ 23,90", Lang: "pt-BR", Navigate: "https://app.example.test/revisar"}
}
