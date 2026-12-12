package whatsapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type captureTransport struct{ body []byte }

func (c *captureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.body, _ = io.ReadAll(r.Body)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.x"}]}`))}, nil
}

// Each button parameter carries its own button's position: two button
// components never share an index.
func TestSendTemplateButtonIndices(t *testing.T) {
	ct := &captureTransport{}
	c := NewClient("tok")
	c.http = &http.Client{Transport: ct}
	if _, err := c.SendTemplate(context.Background(), "", "pn", "91", TemplateMessage{
		Name: "t", Language: "en", URLButtonParam: "A1", URLButtonIndex: 2, CopyCode: "SAVE", CopyCodeIndex: 1,
	}); err != nil {
		t.Fatal(err)
	}
	var p struct {
		Template struct {
			Components []struct {
				SubType string `json:"sub_type"`
				Index   string `json:"index"`
			} `json:"components"`
		} `json:"template"`
	}
	if err := json.Unmarshal(ct.body, &p); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, comp := range p.Template.Components {
		got[comp.SubType] = comp.Index
	}
	if got["url"] != "2" || got["copy_code"] != "1" || len(got) != 2 {
		t.Fatalf("button indices = %v, want url 2, copy_code 1", got)
	}
}
