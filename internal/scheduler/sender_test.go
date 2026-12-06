package scheduler

import (
	"context"
	"errors"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

type fakeCreds struct{ ok bool }

func (c fakeCreds) MarketingCreds(string) (string, string, string, bool) {
	return "pnid-1", "tok", "waba", c.ok
}

type fakeTemplates []marketing.Template

func (t fakeTemplates) ListMarketingTemplates(string) ([]marketing.Template, error) { return t, nil }

type brokenTemplates struct{}

func (brokenTemplates) ListMarketingTemplates(string) ([]marketing.Template, error) {
	return nil, errors.New("db down")
}

type fakeClient struct {
	got whatsapp.TemplateMessage
	to  string
	err error
}

func (c *fakeClient) SendTemplate(_ context.Context, token, pnid, to string, m whatsapp.TemplateMessage) (string, error) {
	if token != "tok" || pnid != "pnid-1" {
		return "", errors.New("wrong creds")
	}
	c.got, c.to = m, to
	return "wamid.X", c.err
}

func refillTemplate() marketing.Template {
	return marketing.Template{Name: "local", MetaTemplateName: "pet_refill_due", Language: "en",
		Body: "Hi {{1}}, {{2}} may be running low.", MetaStatus: marketing.TemplateApproved,
		Buttons: []marketing.TemplateButton{{Type: "quick_reply", Text: "Remind later"}}}
}

func TestTemplateSender(t *testing.T) {
	out := Outgoing{WorkspaceID: "ws", To: "919800000001", TemplateKey: "pet_refill_due",
		Payload: []byte(`{"body_params":["Asha","Bruno's food"]}`)}

	pending := refillTemplate()
	pending.MetaStatus = "pending"
	media := refillTemplate()
	media.HeaderFormat = marketing.HeaderImage
	coupon := refillTemplate()
	coupon.Buttons = []marketing.TemplateButton{{Type: marketing.ButtonCopyCode, Code: "X"}}

	cases := []struct {
		name string
		s    *TemplateSender
		o    Outgoing
		want error
	}{
		{"template lookup error", NewTemplateSender(fakeCreds{true}, brokenTemplates{}, &fakeClient{}), out, ErrTemplateLookup},
		{"no number", NewTemplateSender(fakeCreds{false}, fakeTemplates{refillTemplate()}, &fakeClient{}), out, ErrNotConnected},
		{"not approved", NewTemplateSender(fakeCreds{true}, fakeTemplates{pending}, &fakeClient{}), out, ErrTemplateUnavailable},
		{"media header needs a param", NewTemplateSender(fakeCreds{true}, fakeTemplates{media}, &fakeClient{}), out, ErrTemplateUnavailable},
		{"copy-code button needs a param", NewTemplateSender(fakeCreds{true}, fakeTemplates{coupon}, &fakeClient{}), out, ErrTemplateUnavailable},
		{"empty key", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()}, &fakeClient{}),
			Outgoing{WorkspaceID: "ws", To: "1"}, ErrTemplateUnavailable},
		{"param count mismatch", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()}, &fakeClient{}),
			Outgoing{WorkspaceID: "ws", To: "1", TemplateKey: "pet_refill_due", Payload: []byte(`{"body_params":["only one"]}`)}, ErrBadPayload},
		{"malformed payload", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()}, &fakeClient{}),
			Outgoing{WorkspaceID: "ws", To: "1", TemplateKey: "pet_refill_due", Payload: []byte(`[1]`)}, ErrBadPayload},
		{"meta per-user limit", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()},
			&fakeClient{err: errors.New("(#131049) not delivered to maintain healthy ecosystem engagement")}), out, ErrPerUserLimit},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := c.s.Send(context.Background(), c.o); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}

	client := &fakeClient{}
	s := NewTemplateSender(fakeCreds{true}, fakeTemplates{pending, refillTemplate()}, client)
	wamid, err := s.Send(context.Background(), out)
	if err != nil || wamid != "wamid.X" {
		t.Fatalf("send = %q, %v", wamid, err)
	}
	if client.to != out.To || client.got.Name != "pet_refill_due" || client.got.Language != "en" ||
		len(client.got.BodyParams) != 2 || client.got.BodyParams[1] != "Bruno's food" {
		t.Fatalf("template message = %+v to %s", client.got, client.to)
	}
}
