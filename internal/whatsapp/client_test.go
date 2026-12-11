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

type bodyTransport struct {
	status int
	body   string
}

func (b bodyTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: b.status, Body: io.NopCloser(strings.NewReader(b.body))}, nil
}

// A refused template submit carries Meta's owner-facing title and message as
// an *APIError; the error text and the ErrNotSent mark are unchanged.
func TestCreateTemplateAPIError(t *testing.T) {
	const refusal = `{"error":{"message":"Invalid parameter","type":"OAuthException","code":100,
		"error_user_title":"Variables can't be at the start or end","error_user_msg":"Move {{1}} away from the start of the body."}}`
	c := NewClient("tok")
	c.http = &http.Client{Transport: bodyTransport{400, refusal}}
	_, err := c.CreateTemplate(context.Background(), "", "waba", CreateTemplateRequest{Name: "t"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !errors.Is(err, ErrNotSent) || !apiErr.Refused() {
		t.Fatalf("err = %v, want a refused *APIError marked ErrNotSent", err)
	}
	if got, want := apiErr.OwnerText(), "Variables can't be at the start or end: Move {{1}} away from the start of the body."; got != want {
		t.Errorf("OwnerText = %q, want %q", got, want)
	}
	if got, want := err.Error(), "submit template: Move {{1}} away from the start of the body."; got != want {
		t.Errorf("Error = %q, want %q", got, want)
	}

	c.http = &http.Client{Transport: bodyTransport{400, `{"error":{"message":"(#100) Invalid parameter"}}`}}
	_, err = c.CreateTemplate(context.Background(), "", "waba", CreateTemplateRequest{Name: "t"})
	if !errors.As(err, &apiErr) || apiErr.OwnerText() != "" || err.Error() != "submit template: (#100) Invalid parameter" {
		t.Errorf("no user text: err %v, owner %q", err, apiErr.OwnerText())
	}

	c.http = &http.Client{Transport: bodyTransport{503, `oops`}}
	_, err = c.CreateTemplate(context.Background(), "", "waba", CreateTemplateRequest{Name: "t"})
	if !errors.As(err, &apiErr) || apiErr.Refused() || err.Error() != "submit template: WhatsApp API returned status 503" {
		t.Errorf("5xx: err %v", err)
	}
}
