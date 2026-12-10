package scheduler

import (
	"context"
	"errors"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

type fakeCreds struct{ ok bool }

// MarketingCreds has a bound number only in Pets mode: a scheduled send that
// asked for any other mode's number would come back not connected.
func (c fakeCreds) MarketingCreds(_, vertical string) (string, string, string, bool) {
	if vertical != "pet_shop" {
		return "", "", "", false
	}
	return "pnid-1", "tok", "waba", c.ok
}

type fakeTemplates []marketing.Template

func (t fakeTemplates) ListMarketingTemplates(string, string) ([]marketing.Template, error) {
	return t, nil
}

type brokenTemplates struct{}

func (brokenTemplates) ListMarketingTemplates(string, string) ([]marketing.Template, error) {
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
	out := Outgoing{WorkspaceID: "ws", Vertical: "pet_shop", To: "919800000001", TemplateKey: "pet_refill_due",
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
		{"no number in the row's mode", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()}, &fakeClient{}),
			Outgoing{WorkspaceID: "ws", Vertical: "", To: "1", TemplateKey: "pet_refill_due"}, ErrNotConnected},
		{"not approved", NewTemplateSender(fakeCreds{true}, fakeTemplates{pending}, &fakeClient{}), out, ErrTemplateUnavailable},
		{"media header needs a param", NewTemplateSender(fakeCreds{true}, fakeTemplates{media}, &fakeClient{}), out, ErrTemplateUnavailable},
		{"copy-code button needs a param", NewTemplateSender(fakeCreds{true}, fakeTemplates{coupon}, &fakeClient{}), out, ErrTemplateUnavailable},
		{"empty key", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()}, &fakeClient{}),
			Outgoing{WorkspaceID: "ws", Vertical: "pet_shop", To: "1"}, ErrTemplateUnavailable},
		{"param count mismatch", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()}, &fakeClient{}),
			Outgoing{WorkspaceID: "ws", Vertical: "pet_shop", To: "1", TemplateKey: "pet_refill_due", Payload: []byte(`{"body_params":["only one"]}`)}, ErrBadPayload},
		{"malformed payload", NewTemplateSender(fakeCreds{true}, fakeTemplates{refillTemplate()}, &fakeClient{}),
			Outgoing{WorkspaceID: "ws", Vertical: "pet_shop", To: "1", TemplateKey: "pet_refill_due", Payload: []byte(`[1]`)}, ErrBadPayload},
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

// A reserved platform key (ss_…) resolves only to a platform-pack UTILITY row: an
// owner-authored, re-categorised (by us or Meta) or Meta-edited template under
// that name is never sent.
func TestTemplateSenderPlatformKey(t *testing.T) {
	pack := refillTemplate()
	pack.MetaTemplateName, pack.Category, pack.Source = "ss_pet_refill_due", marketing.CategoryUtility, marketing.SourcePetPack
	pack.MetaCategory = "utility"
	out := Outgoing{WorkspaceID: "ws", Vertical: "pet_shop", To: "919800000001", TemplateKey: "ss_pet_refill_due",
		Payload: []byte(`{"body_params":["Asha","Bruno's food"]}`)}

	owner := pack
	owner.Source = ""
	marketingCat := pack
	marketingCat.Category = marketing.CategoryMarketing
	metaMarketing := pack
	metaMarketing.MetaCategory = "marketing"
	metaEdited := pack
	metaEdited.MetaBody = "Huge sale {{1}}! {{2}}"
	for name, tpl := range map[string]marketing.Template{"owner-authored": owner, "re-categorised": marketingCat,
		"re-categorised by Meta": metaMarketing, "edited at Meta": metaEdited} {
		s := NewTemplateSender(fakeCreds{true}, fakeTemplates{tpl}, &fakeClient{})
		if _, err := s.Send(context.Background(), out); !errors.Is(err, ErrTemplateUnavailable) {
			t.Errorf("%s: err = %v, want ErrTemplateUnavailable", name, err)
		}
	}
	client := &fakeClient{}
	if _, err := NewTemplateSender(fakeCreds{true}, fakeTemplates{owner, pack}, client).Send(context.Background(), out); err != nil {
		t.Fatalf("pack template: %v", err)
	}
	if client.got.Name != "ss_pet_refill_due" {
		t.Fatalf("sent %+v", client.got)
	}
}
