package scheduler

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// TemplateSender is the real Sender: it reuses the workspace's connected number +
// token (marketing.Connection.MarketingCreds), the owner's synced templates and
// whatsapp.Client.SendTemplate — the same pieces broadcasts and order-lifecycle
// sends use — without changing any of them.
//
// template_key selects the workspace's APPROVED template whose Meta name equals
// the key (the pet template pack, slice 2, submits them under fixed names). The
// payload is {"body_params": ["…", …]}: one pre-formatted string per body {{n}}
// (money already as "₹1,250" — never raw paise). Only parameter-free templates
// (marketing.Template.ParameterFree) are sendable, and a reserved platform key
// (marketing.PlatformNamePrefix) only resolves to a platform-pack UTILITY row;
// anything else is ErrTemplateUnavailable.
type TemplateSender struct {
	creds     Creds
	templates Templates
	client    TemplateClient
}

// Creds resolves the sending number + token of one mode of a workspace
// (bot.PostgresStore).
type Creds interface {
	MarketingCreds(wsID, vertical string) (phoneNumberID, token, wabaID string, ok bool)
}

// Templates lists one mode's synced WhatsApp templates (bot.PostgresStore).
type Templates interface {
	ListMarketingTemplates(wsID, vertical string) ([]marketing.Template, error)
}

// TemplateClient sends an approved template (*whatsapp.Client).
type TemplateClient interface {
	SendTemplate(ctx context.Context, token, phoneNumberID, to string, m whatsapp.TemplateMessage) (string, error)
}

// Payload is the template-send payload shape.
type Payload struct {
	BodyParams []string `json:"body_params"`
}

func NewTemplateSender(creds Creds, templates Templates, client TemplateClient) *TemplateSender {
	return &TemplateSender{creds: creds, templates: templates, client: client}
}

func (s *TemplateSender) Send(ctx context.Context, o Outgoing) (string, error) {
	// The row's own mode picks the number. With no bound bot in that mode the send
	// is ErrNotConnected; it never falls back to the other mode's number.
	phoneNumberID, token, _, ok := s.creds.MarketingCreds(o.WorkspaceID, o.Vertical)
	if !ok {
		return "", ErrNotConnected
	}
	tpl, err := s.approvedTemplate(o.WorkspaceID, o.Vertical, o.TemplateKey)
	if err != nil {
		return "", err
	}
	var p Payload
	if len(o.Payload) > 0 {
		if err := json.Unmarshal(o.Payload, &p); err != nil {
			return "", fmt.Errorf("%w: %v", ErrBadPayload, err)
		}
	}
	if want := marketing.TemplateVariableCount(tpl.Body); len(p.BodyParams) != want {
		return "", fmt.Errorf("%w: %d body params for %d variables", ErrBadPayload, len(p.BodyParams), want)
	}
	wamid, err := s.client.SendTemplate(ctx, token, phoneNumberID, o.To, whatsapp.TemplateMessage{
		Name: tpl.MetaName(), Language: tpl.Language, BodyParams: p.BodyParams,
	})
	if err != nil && IsPerUserLimitReason(err.Error()) {
		return "", fmt.Errorf("%w: %v", ErrPerUserLimit, err)
	}
	return wamid, err
}

func (s *TemplateSender) approvedTemplate(wsID, vertical, key string) (marketing.Template, error) {
	if key == "" {
		return marketing.Template{}, ErrTemplateUnavailable
	}
	tpls, err := s.templates.ListMarketingTemplates(wsID, vertical)
	if err != nil {
		return marketing.Template{}, fmt.Errorf("%w: %v", ErrTemplateLookup, err)
	}
	platform := marketing.IsPlatformName(key)
	for _, t := range tpls {
		if t.MetaName() == key && t.MetaStatus == marketing.TemplateApproved && t.ParameterFree() &&
			(!platform || t.IsPlatformPack()) {
			return t, nil
		}
	}
	return marketing.Template{}, ErrTemplateUnavailable
}
