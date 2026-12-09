package whatsapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

type statusTransport int

func (s statusTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(s), Body: io.NopCloser(strings.NewReader(`{}`))}, nil
}

// ErrNotSent marks only failures that certainly never reached the customer: a
// message that didn't build, or a 4xx from Meta — never a 5xx. The error text
// is unchanged by the mark.
func TestSendNotSentMarking(t *testing.T) {
	ctx := context.Background()
	c := NewClient("tok")
	_, err := c.Send(ctx, "pn", "919820012345", outbound.Text(""))
	if !errors.Is(err, ErrNotSent) || !strings.HasPrefix(err.Error(), "build text payload:") {
		t.Fatalf("build failure = %v, want ErrNotSent with the original text", err)
	}
	for status, want := range map[int]bool{400: true, 429: true, 500: false, 503: false} {
		c.http = &http.Client{Transport: statusTransport(status)}
		_, err := c.Send(ctx, "pn", "919820012345", outbound.Text("hi"))
		if err == nil || errors.Is(err, ErrNotSent) != want {
			t.Errorf("status %d: err %v, ErrNotSent=%v want %v", status, err, errors.Is(err, ErrNotSent), want)
		}
	}
}

// A template submit is marked ErrNotSent only on Meta's 4xx refusal — the pet
// pack's resubmit cooldown keys off this, so a 5xx stays immediately retryable.
func TestCreateTemplateNotSentMarking(t *testing.T) {
	ctx := context.Background()
	c := NewClient("tok")
	for status, want := range map[int]bool{400: true, 429: true, 500: false, 503: false} {
		c.http = &http.Client{Transport: statusTransport(status)}
		_, err := c.CreateTemplate(ctx, "", "waba", CreateTemplateRequest{Name: "t"})
		if err == nil || errors.Is(err, ErrNotSent) != want {
			t.Errorf("status %d: err %v, ErrNotSent=%v want %v", status, err, errors.Is(err, ErrNotSent), want)
		}
	}
}
