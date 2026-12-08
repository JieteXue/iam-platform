// Package webhook signs and delivers IAM events to business platforms.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// EventTypes lists the events that can be subscribed to. It mirrors the audit
// actions emitted by internal/store.
var EventTypes = []string{
	"USER_CREATED", "USER_UPDATED", "USER_DISABLED", "USER_ENABLED", "USER_APPROVED",
	"USER_PROVISIONED", "USER_PROFILE_UPDATED", "IDENTITY_BOUND", "IDENTITY_LINKED",
	"PLATFORM_CREATED", "PLATFORM_STATUS_CHANGED",
	"PLATFORM_OWNER_ADDED", "PLATFORM_OWNER_REMOVED",
	"ROLE_CREATED", "ROLE_STATUS_CHANGED", "ROLE_PERMISSIONS_SET",
	"PERMISSION_CREATED", "PERMISSION_STATUS_CHANGED",
	"RESOURCE_CREATED", "RESOURCE_STATUS_CHANGED",
	"GROUP_CREATED", "GROUP_UPDATED", "GROUP_STATUS_CHANGED",
	"GROUP_MEMBER_ADDED", "GROUP_MEMBER_REMOVED",
	"GROUP_ROLE_BOUND", "GROUP_ROLE_REVOKED",
	"USER_ROLE_BOUND", "USER_ROLE_REVOKED",
	"INVITATION_CREATED", "INVITATION_RESENT", "INVITATION_REVOKED",
	"WEBHOOK_TEST",
}

var eventSet = func() map[string]bool {
	m := make(map[string]bool, len(EventTypes))
	for _, e := range EventTypes {
		m[e] = true
	}
	return m
}()

// ValidEvent reports whether the event name is documented.
func ValidEvent(name string) bool { return eventSet[name] }

// Envelope is the JSON body delivered to subscribers.
type Envelope struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	OccurredAt time.Time      `json:"occurred_at"`
	PlatformID *string        `json:"platform_id,omitempty"`
	Aggregate  Aggregate      `json:"aggregate"`
	Data       map[string]any `json:"data"`
}

type Aggregate struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Sign returns the value for X-IAM-Signature: sha256=HMAC(secret, timestamp+"."+body).
func Sign(secret string, timestamp time.Time, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp.Unix(), 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Verify checks a signature produced by Sign (useful for receivers and tests).
func Verify(secret string, timestamp time.Time, body []byte, signature string) bool {
	return hmac.Equal([]byte(Sign(secret, timestamp, body)), []byte(signature))
}

// Client posts envelopes to subscriber endpoints.
//
// The default HTTP client dials addresses that were re-validated at connect
// time. guardOutbound already rejects private targets before the request is
// sent, but a hostname can resolve differently between that check and the
// dial (DNS rebinding); the guarded dialer closes that window.
type Client struct {
	HTTP    *http.Client
	Timeout time.Duration
}

func NewClient(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{HTTP: guardedClient(timeout), Timeout: timeout}
}

// Result reports one delivery attempt.
type Result struct {
	Status    int
	Body      string
	Duration  time.Duration
	Timestamp time.Time
	Signature string
}

// Send delivers the envelope. Non-2xx responses are returned as an error along
// with the result so the caller can record status and body.
func (c *Client) Send(ctx context.Context, rawURL, secret string, env Envelope) (Result, error) {
	body, err := json.Marshal(env)
	if err != nil {
		return Result{}, fmt.Errorf("encode envelope: %w", err)
	}
	now := time.Now().UTC()
	signature := Sign(secret, now, body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "iam-webhook/1")
	req.Header.Set("X-IAM-Event", env.Type)
	req.Header.Set("X-IAM-Delivery", env.ID)
	req.Header.Set("X-IAM-Timestamp", strconv.FormatInt(now.Unix(), 10))
	req.Header.Set("X-IAM-Signature", signature)

	// Resolve at send time as well: a hostname that passed the literal check at
	// creation can still resolve to loopback or an internal address later.
	if err := guardOutbound(req.Context(), rawURL); err != nil {
		return Result{Timestamp: now, Signature: signature}, err
	}
	if target, err := url.Parse(rawURL); err == nil {
		// Carry the scheme to the dialer: the plain-http loopback exception
		// must not apply to https targets.
		req = req.WithContext(withScheme(req.Context(), target.Scheme))
	}
	started := time.Now()
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return Result{Timestamp: now, Signature: signature, Duration: time.Since(started)}, fmt.Errorf("post: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	result := Result{Status: resp.StatusCode, Body: string(raw), Duration: time.Since(started), Timestamp: now, Signature: signature}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return result, fmt.Errorf("endpoint returned %d", resp.StatusCode)
	}
	return result, nil
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return guardedClient(timeout)
}

// guardedClient returns a client whose dialer re-checks every resolved address
// right before connecting. An injected Client.HTTP bypasses this on purpose so
// tests can point at httptest listeners.
func guardedClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: guardedTransport()}
}

// guardedTransport clones the standard transport's defaults (timeouts, keepalive,
// HTTP/2) and replaces only the dialer. Proxies are disabled: an HTTP proxy
// would dial the target itself and bypass the address guard entirely.
func guardedTransport() *http.Transport {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t = &http.Transport{}
	} else {
		t = t.Clone()
	}
	t.Proxy = nil
	t.DialContext = dialGuardedContext
	return t
}

// schemeKey carries the request URL scheme into the dialer.
type schemeKey struct{}

func withScheme(ctx context.Context, scheme string) context.Context {
	return context.WithValue(ctx, schemeKey{}, scheme)
}

func schemeOf(ctx context.Context) string {
	s, _ := ctx.Value(schemeKey{}).(string)
	return s
}

var guardedDialer = &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}

// dialGuardedContext dials only publicly routable addresses. Hostnames are
// resolved here and the connection is opened to the resolved IP, so the address
// that was checked is the address that is actually dialed.
func dialGuardedContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPrivateTarget, err)
	}
	host = normalizeHost(host)
	if ip := net.ParseIP(host); ip != nil {
		if !dialableAddress(ctx, ip) {
			return nil, fmt.Errorf("%w: %s", ErrPrivateTarget, host)
		}
		return guardedDialer.DialContext(ctx, network, addr)
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}
	var lastErr error
	for _, a := range addrs {
		if !dialableAddress(ctx, a.IP) {
			lastErr = fmt.Errorf("%w: %s resolved to %s", ErrPrivateTarget, host, a.IP)
			continue
		}
		conn, err := guardedDialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%w: %s has no address", ErrPrivateTarget, host)
	}
	return nil, lastErr
}

// NonPublicIP reports whether an address must never be reached by an outbound
// webhook: loopback, RFC1918/ULA, link-local (cloud metadata), multicast,
// interface-local multicast or the unspecified address. It is the single
// source of truth shared by the API/store validation and the dial-time guard.
func NonPublicIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 0.0.0.0/8 ("this network"), 100.64.0.0/10 (carrier-grade NAT) and
		// 224.0.0.0/4 + 240.0.0.0/4 (multicast/reserved incl. broadcast) are
		// not publicly routable.
		if ip4[0] == 0 {
			return true
		}
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] >= 224 {
			return true
		}
	}
	return false
}

// dialableAddress reports whether ip may be dialed. Loopback is allowed only
// over plain http, which is the documented local test channel.
func dialableAddress(ctx context.Context, ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return schemeOf(ctx) == "http"
	}
	return !NonPublicIP(ip)
}

// normalizeHost lowercases a hostname and drops the root dot, so "LOCALHOST."
// and "localhost" take the same branch.
func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

// ErrPrivateTarget is returned when a webhook would reach loopback, a private
// range or the link-local metadata address.
var ErrPrivateTarget = errors.New("webhook target resolves to a non-public address")

// guardOutbound refuses to POST to an address that is not publicly routable.
// Plain http to loopback stays allowed: that is the documented local test
// channel used by the console's "send test" button in development.
func guardOutbound(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return ErrPrivateTarget
	}
	host := normalizeHost(u.Hostname())
	loopbackOK := u.Scheme == "http"
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		if loopbackOK {
			return nil
		}
		return ErrPrivateTarget
	}
	if ip := net.ParseIP(host); ip != nil {
		if NonPublicIP(ip) {
			if loopbackOK && ip.IsLoopback() {
				return nil
			}
			return ErrPrivateTarget
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", host, err)
	}
	for _, addr := range addrs {
		if NonPublicIP(addr.IP) {
			return ErrPrivateTarget
		}
	}
	return nil
}

// Backoff returns the delay before the next attempt (30s * 2^attempts, max 1h).
func Backoff(attempts int) time.Duration {
	d := 30 * time.Second
	for i := 0; i < attempts && d < time.Hour; i++ {
		d *= 2
	}
	if d > time.Hour {
		d = time.Hour
	}
	return d
}

// GuardOutbound exposes the SSRF address check so other outbound callers (e.g.
// the platform integration proxy) share the exact same rules.
func GuardOutbound(ctx context.Context, raw string) error { return guardOutbound(ctx, raw) }

// GuardedClient returns a client whose dialer re-checks every resolved address
// right before connecting, defeating DNS rebinding.
func GuardedClient(timeout time.Duration) *http.Client { return guardedClient(timeout) }
