package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

const testSubject = "https://app.example"

var testOptions = Options{TTL: time.Minute, Urgency: UrgencyNormal}

// testClient returns a client with a throwaway VAPID pair and a subscription
// whose endpoint answers with status and records the request headers.
func testClient(t *testing.T, status int, httpClient *http.Client) (*Client, Subscription, *http.Header) {
	t.Helper()
	publicKey, privateKey := generatedKeys(t)
	var seen http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	browserKey, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	authSecret := make([]byte, 16)
	_, err = rand.Read(authSecret)
	require.NoError(t, err)
	subscription := Subscription{
		Endpoint: server.URL + "/push/abc",
		P256dh:   base64.RawURLEncoding.EncodeToString(browserKey.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
	}
	return NewClient(publicKey, privateKey, testSubject, httpClient), subscription, &seen
}

func TestSend_AcceptedSetsVAPIDUrgencyAndTTLHeaders(t *testing.T) {
	client, subscription, seen := testClient(t, http.StatusCreated, nil)

	err := client.Send(context.Background(), subscription, []byte(`{}`), Options{TTL: 15 * time.Minute, Urgency: UrgencyHigh})

	require.NoError(t, err)
	require.Equal(t, "high", seen.Get("Urgency"))
	require.Equal(t, "900", seen.Get("TTL"))
	require.Equal(t, testSubject, vapidClaims(t, seen.Get("Authorization"))["sub"], "the VAPID subject is the configured contact")
}

// vapidClaims decodes the JWT claims of an `Authorization: vapid t=<jwt>, k=<key>` header.
func vapidClaims(t *testing.T, header string) map[string]any {
	t.Helper()
	token, _, found := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	require.True(t, found, header)
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims map[string]any
	require.NoError(t, json.Unmarshal(raw, &claims))
	return claims
}

func TestSend_GoneStatusesReturnErrGone(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		client, subscription, _ := testClient(t, status, nil)

		err := client.Send(context.Background(), subscription, []byte(`{}`), testOptions)

		require.ErrorIs(t, err, ErrGone, status)
	}
}

func TestSend_ServerErrorIsAFailureNotGone(t *testing.T) {
	client, subscription, _ := testClient(t, http.StatusInternalServerError, nil)

	err := client.Send(context.Background(), subscription, []byte(`{}`), testOptions)

	require.Error(t, err)
	require.NotErrorIs(t, err, ErrGone)
}

func TestSend_DoesNotFollowRedirects(t *testing.T) {
	followingClient := &http.Client{} // default policy follows up to 10 redirects
	for name, httpClient := range map[string]*http.Client{"default client": nil, "caller client with default policy": followingClient} {
		t.Run(name, func(t *testing.T) {
			targetHits := 0
			target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { targetHits++ }))
			t.Cleanup(target.Close)
			client, subscription, _ := testClient(t, http.StatusOK, httpClient)
			redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
			}))
			t.Cleanup(redirecting.Close)
			subscription.Endpoint = redirecting.URL + "/push/abc"

			err := client.Send(context.Background(), subscription, []byte(`{}`), testOptions)

			require.Error(t, err, "a 307 is a failed delivery")
			require.NotErrorIs(t, err, ErrGone)
			require.Zero(t, targetHits, "the redirect target was never called")
		})
	}
}

func TestSend_NilHTTPClientGetsADefault(t *testing.T) {
	client, _, _ := testClient(t, http.StatusOK, nil)

	require.NotNil(t, client.httpClient)
	require.NotZero(t, client.httpClient.Timeout)
}

func TestSend_TransportErrorKeepsTheEndpointOutOfTheError(t *testing.T) {
	client, subscription, _ := testClient(t, http.StatusOK, nil)
	subscription.Endpoint = "http://127.0.0.1:1/secret-device-path"

	err := client.Send(context.Background(), subscription, []byte(`{}`), testOptions)

	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret-device-path")
}

func recordedSpan(t *testing.T, status int, mutate func(*Subscription)) (sdktrace.ReadOnlySpan, string) {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	client, subscription, _ := testClient(t, status, nil)
	subscription.Endpoint += "/unique-device-token"
	if mutate != nil {
		mutate(&subscription)
	}
	ctx, parent := provider.Tracer("test").Start(context.Background(), "parent")

	_ = client.Send(ctx, subscription, []byte(`{}`), Options{TTL: 2 * time.Minute, Urgency: UrgencyHigh})
	parent.End()

	for _, span := range exporter.GetSpans().Snapshots() {
		if span.Name() == "webpush.Send" {
			return span, subscription.Endpoint
		}
	}
	require.FailNow(t, "no webpush.Send span recorded")
	return nil, ""
}

func attributeMap(span sdktrace.ReadOnlySpan) map[string]attribute.Value {
	attributes := map[string]attribute.Value{}
	for _, keyValue := range span.Attributes() {
		attributes[string(keyValue.Key)] = keyValue.Value
	}
	return attributes
}

func TestSend_SpanCarriesHostButNeverTheEndpoint(t *testing.T) {
	span, endpoint := recordedSpan(t, http.StatusCreated, nil)

	attributes := attributeMap(span)
	require.Equal(t, trace.SpanKindClient, span.SpanKind())
	require.Equal(t, "127.0.0.1", attributes["server.address"].AsString())
	require.Equal(t, "high", attributes["webpush.urgency"].AsString())
	require.EqualValues(t, 120, attributes["webpush.ttl_seconds"].AsInt64())
	require.EqualValues(t, http.StatusCreated, attributes["http.response.status_code"].AsInt64())
	require.NotContains(t, attributes, attribute.Key("webpush.gone"))
	for key, value := range attributes {
		require.NotContains(t, value.String(), "unique-device-token", key)
		require.NotEqual(t, endpoint, value.String(), key)
	}
}

func TestSend_GoneIsAnAttributeNotASpanError(t *testing.T) {
	span, _ := recordedSpan(t, http.StatusGone, nil)

	require.True(t, attributeMap(span)["webpush.gone"].AsBool())
	require.Equal(t, "Unset", span.Status().Code.String())
}

func TestSend_FailureMarksTheSpanError(t *testing.T) {
	span, _ := recordedSpan(t, http.StatusInternalServerError, nil)

	require.Equal(t, "Error", span.Status().Code.String())
	require.Len(t, span.Events(), 1)
}
