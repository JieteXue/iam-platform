package store

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/webhook"
)

func validateWebhook(in model.CreateWebhookInput) (string, []string, int, error) {
	raw := strings.TrimSpace(in.URL)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", nil, 0, fmt.Errorf("%w: url must be a valid absolute URL", ErrValidation)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", nil, 0, fmt.Errorf("%w: url must use http(s)", ErrValidation)
	}
	// One spelling for every comparison: case and a trailing root dot must not
	// change the verdict ("LOCALHOST." is the same host as "localhost").
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	ip := net.ParseIP(host)
	loopback := host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		(ip != nil && ip.IsLoopback())
	if scheme == "http" && !loopback {
		return "", nil, 0, fmt.Errorf("%w: https is required for non-local endpoints", ErrValidation)
	}
	// Webhooks are an outbound POST from inside the cluster. Plain-http loopback
	// stays available for local testing (the rule above), but an https URL must
	// never point at loopback, a private range, the link-local metadata address,
	// the unspecified address or a multicast group — that is an SSRF gadget for
	// any platform administrator.
	if scheme != "http" {
		if host == "localhost" || strings.HasSuffix(host, ".localhost") {
			return "", nil, 0, fmt.Errorf("%w: https webhooks may not target loopback or private addresses", ErrValidation)
		}
		if ip != nil && webhook.NonPublicIP(ip) {
			return "", nil, 0, fmt.Errorf("%w: https webhooks may not target loopback or private addresses", ErrValidation)
		}
	}
	events := make([]string, 0, len(in.Events))
	seen := map[string]bool{}
	for _, e := range in.Events {
		e = strings.ToUpper(strings.TrimSpace(e))
		if e == "" || seen[e] {
			continue
		}
		if !webhook.ValidEvent(e) {
			return "", nil, 0, fmt.Errorf("%w: unknown event %q (see GET /api/v1/webhook-events)", ErrValidation, e)
		}
		seen[e] = true
		events = append(events, e)
	}
	retries := in.MaxRetries
	if retries == 0 {
		retries = 5
	}
	if retries < 0 || retries > 20 {
		return "", nil, 0, fmt.Errorf("%w: max_retries must be between 0 and 20", ErrValidation)
	}
	return raw, events, retries, nil
}
