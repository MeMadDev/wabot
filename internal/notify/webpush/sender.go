package webpush

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/memaddev/wabot/internal/safehttp"
)

const (
	sendTimeout = 10 * time.Second
	// defaultTTL: how long the push service keeps an undelivered message. A
	// "customer is waiting" ping older than a day is stale.
	defaultTTL = 24 * time.Hour
	// maxErrBody caps how much of an error response we read (never logged raw).
	maxErrBody = 4 << 10
)

// Urgency header values (RFC 8030 §5.3) used by this product.
const (
	UrgencyHigh   = "high"
	UrgencyNormal = "normal"
)

// ErrGone means the push service no longer knows this subscription (404/410):
// the caller must disable it and never retry.
var ErrGone = errors.New("webpush: subscription gone")

// ErrRequestFailed means the push service could not be reached (DNS, connect,
// TLS, timeout). It carries no URL: a *url.Error would name the endpoint.
var ErrRequestFailed = errors.New("webpush: request failed")

// Subscription is what the browser's PushSubscription reports.
type Subscription struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// Sender POSTs encrypted messages to push services.
type Sender struct {
	vapid  *VAPID
	client *http.Client
	now    func() time.Time
	// checkEndpoint is CheckEndpoint in production; tests swap it to reach an
	// httptest server (never exposed outside the package).
	checkEndpoint func(string) error
}

// NewSender returns a Sender that uses the SSRF-hardened safehttp client.
func NewSender(v *VAPID) *Sender {
	return &Sender{vapid: v, client: safehttp.Client(sendTimeout), now: time.Now, checkEndpoint: CheckEndpoint}
}

// Send encrypts payload for sub and POSTs it. It returns nil on 2xx, ErrGone on
// 404/410, ErrEndpointNotAllowed for an endpoint off the allowlist (nothing is
// sent), ErrRequestFailed when the service cannot be reached, and a
// StatusError for any other response. Errors never carry the
// endpoint URL or the payload, so they are safe to log.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, urgency string) error {
	if err := s.checkEndpoint(sub.Endpoint); err != nil {
		return err
	}
	body, err := Encrypt(sub.P256dh, sub.Auth, payload)
	if err != nil {
		return err
	}
	auth, err := s.vapid.authorization(sub.Endpoint, s.now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrEndpointNotAllowed
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(defaultTTL.Seconds())))
	if urgency == "" {
		urgency = UrgencyNormal
	}
	req.Header.Set("Urgency", urgency)

	resp, err := s.client.Do(req)
	if err != nil {
		if errors.Is(err, safehttp.ErrBlockedHost) {
			return ErrEndpointNotAllowed
		}
		return ErrRequestFailed
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrBody))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	default:
		return &StatusError{Code: resp.StatusCode}
	}
}

// StatusError is a non-2xx, non-gone push service answer (400 bad VAPID, 413
// too large, 429 rate limited, 5xx).
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("webpush: push service answered %d", e.Code) }
