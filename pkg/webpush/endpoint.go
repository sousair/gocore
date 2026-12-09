package webpush

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

// ErrEndpointNotAllowed means a subscription endpoint is not an https URL on a known push service.
var ErrEndpointNotAllowed = errors.New("webpush: endpoint is not an allowed push service")

// pushServiceHosts match exactly; the server posts to the endpoint, so
// anything else would be an SSRF target.
func pushServiceHosts() []string {
	return []string{
		"fcm.googleapis.com",                // Chrome, Edge, Opera
		"android.googleapis.com",            // legacy Chrome GCM endpoints
		"updates.push.services.mozilla.com", // Firefox
		"web.push.apple.com",                // Safari
	}
}

// pushServiceDomains match any subdomain on a dot boundary.
func pushServiceDomains() []string {
	return []string{"push.services.mozilla.com", "push.apple.com", "notify.windows.com"}
}

// ValidateEndpoint returns nil when endpoint is an https URL on a known push
// service, with no userinfo and only the default port, and ErrEndpointNotAllowed
// otherwise. The host match is case-insensitive.
func ValidateEndpoint(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" {
		return ErrEndpointNotAllowed
	}
	host := strings.ToLower(parsed.Hostname())
	if slices.Contains(pushServiceHosts(), host) {
		return nil
	}
	for _, domain := range pushServiceDomains() {
		if strings.HasSuffix(host, "."+domain) {
			return nil
		}
	}
	return ErrEndpointNotAllowed
}
