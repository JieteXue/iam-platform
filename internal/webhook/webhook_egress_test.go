package webhook

import (
	"context"
	"errors"
	"testing"
)

// guardOutbound is the send-time half of the SSRF guard: creation-time checks
// can be bypassed by a hostname that starts resolving internally, or by an
// address spelled differently (trailing dot, upper case, odd IPv4 form).
func TestGuardOutboundRejectsNonPublicTargets(t *testing.T) {
	bad := []string{
		"https://127.0.0.1/hook",
		"https://localhost/hook",
		"https://LOCALHOST./hook",
		"https://[::1]/hook",
		"https://0.0.0.0/hook",
		"https://224.0.0.1/hook",
		"https://[ff02::1]/hook",
		"https://169.254.169.254/latest",
		"https://0.1.2.3/hook",
		"https://100.64.0.1/hook",
		"https://255.255.255.255/hook",
	}
	for _, raw := range bad {
		if err := guardOutbound(context.Background(), raw); !errors.Is(err, ErrPrivateTarget) {
			t.Errorf("guardOutbound(%q) = %v, want ErrPrivateTarget", raw, err)
		}
	}
}

func TestGuardOutboundAllowsPublicAndLocalHTTP(t *testing.T) {
	good := []string{
		"https://example.com/hook",
		"http://127.0.0.1:8080/hook",
		"http://LOCALHOST:8080/hook",
	}
	for _, raw := range good {
		if err := guardOutbound(context.Background(), raw); err != nil {
			t.Errorf("guardOutbound(%q) rejected a valid target: %v", raw, err)
		}
	}
}
