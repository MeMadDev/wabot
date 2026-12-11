package whatsapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// graphStub answers every Graph request with one status and body, recording
// the request.
type graphStub struct {
	status int
	body   string
	err    error
	got    *http.Request
}

func (g *graphStub) RoundTrip(r *http.Request) (*http.Response, error) {
	g.got = r
	if g.err != nil {
		return nil, g.err
	}
	return &http.Response{StatusCode: g.status, Body: io.NopCloser(strings.NewReader(g.body)), Header: http.Header{}}, nil
}

func withGraph(t *testing.T, g *graphStub) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = g
	t.Cleanup(func() { http.DefaultTransport = old })
}

func TestVerifyTokenReadsNumber(t *testing.T) {
	cases := []struct {
		name string
		stub graphStub
		ok   bool
	}{
		{"token reads the number", graphStub{status: 200, body: `{"id":"1234567890"}`}, true},
		{"another id", graphStub{status: 200, body: `{"id":"999"}`}, false},
		{"meta refuses", graphStub{status: 400, body: `{"error":{"message":"Unsupported get request"}}`}, false},
		{"not json", graphStub{status: 200, body: `<html>`}, false},
		{"network error", graphStub{err: errors.New("dial")}, false},
	}
	for _, c := range cases {
		stub := c.stub
		withGraph(t, &stub)
		err := VerifyTokenReadsNumber(context.Background(), "1234567890", "tok")
		if (err == nil) != c.ok || (err != nil && !errors.Is(err, ErrNumberNotVerified)) {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
		if stub.got == nil || stub.got.Header.Get("Authorization") != "Bearer tok" || !strings.Contains(stub.got.URL.Path, "/1234567890") {
			t.Errorf("%s: request = %+v", c.name, stub.got)
		}
	}
}
