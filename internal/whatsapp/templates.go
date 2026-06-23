package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// This file adds WhatsApp message-template (HSM) MANAGEMENT against the Graph API:
// submitting a template for Meta approval and syncing its review status. Sending an
// approved template is a separate concern (the campaign path). The structs mirror
// Meta's wire format exactly; the marketing package maps its own Template into a
// CreateTemplateRequest at the call site, so this stays a dependency-free leaf.

// TemplateButton is a CTA on a template (Meta wire shape; types are UPPER-CASE).
type TemplateButton struct {
	Type string `json:"type"`          // QUICK_REPLY | URL
	Text string `json:"text"`          // button label
	URL  string `json:"url,omitempty"` // URL buttons only
}

// TemplateExample carries the sample values Meta requires to review a template.
type TemplateExample struct {
	BodyText [][]string `json:"body_text,omitempty"` // one example row: [["Priya","20%"]]
}

// TemplateComponent is one part of a template (HEADER/BODY/FOOTER/BUTTONS).
type TemplateComponent struct {
	Type    string           `json:"type"`             // HEADER | BODY | FOOTER | BUTTONS
	Format  string           `json:"format,omitempty"` // HEADER only: TEXT
	Text    string           `json:"text,omitempty"`
	Example *TemplateExample `json:"example,omitempty"`
	Buttons []TemplateButton `json:"buttons,omitempty"`
}

// CreateTemplateRequest is the POST body for /{WABA_ID}/message_templates.
type CreateTemplateRequest struct {
	Name       string              `json:"name"`
	Language   string              `json:"language"` // e.g. "en"
	Category   string              `json:"category"` // MARKETING | UTILITY | AUTHENTICATION (upper-case)
	Components []TemplateComponent `json:"components"`
}

// CreateTemplateResult is Meta's response to a create/submit.
type CreateTemplateResult struct {
	ID       string `json:"id"`
	Status   string `json:"status"`   // PENDING | APPROVED | REJECTED
	Category string `json:"category"`
}

// TemplateInfo is a synced template's status from Meta (list endpoint).
type TemplateInfo struct {
	Name           string `json:"name"`
	Status         string `json:"status"` // APPROVED | PENDING | REJECTED | ...
	Category       string `json:"category"`
	Language       string `json:"language"`
	RejectedReason string `json:"rejected_reason"`
}

// CreateTemplate submits a template to Meta for approval against the seller's WABA.
// Returns Meta's id + initial status (usually PENDING). token falls back to the
// client's global token when empty (the test number) — sellers pass their own.
func (c *Client) CreateTemplate(ctx context.Context, token, wabaID string, req CreateTemplateRequest) (CreateTemplateResult, error) {
	if token == "" {
		token = c.token
	}
	buf, err := json.Marshal(req)
	if err != nil {
		return CreateTemplateResult{}, err
	}
	endpoint := fmt.Sprintf("https://graph.facebook.com/%s/%s/message_templates", graphAPIVersion, wabaID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return CreateTemplateResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return CreateTemplateResult{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return CreateTemplateResult{}, fmt.Errorf("submit template: %s", metaErrorMessage(body, resp.StatusCode))
	}
	var out CreateTemplateResult
	_ = json.Unmarshal(body, &out)
	return out, nil
}

// ListTemplates fetches the seller's templates + statuses from Meta, used to sync
// pending → approved/rejected. Returns up to `limit` (Meta paginates; one page is
// plenty for a small seller — we don't follow paging in this MVP).
func (c *Client) ListTemplates(ctx context.Context, token, wabaID string, limit int) ([]TemplateInfo, error) {
	if token == "" {
		token = c.token
	}
	if limit <= 0 || limit > 250 {
		limit = 100
	}
	q := url.Values{}
	q.Set("fields", "name,status,category,language,rejected_reason")
	q.Set("limit", fmt.Sprintf("%d", limit))
	endpoint := fmt.Sprintf("https://graph.facebook.com/%s/%s/message_templates?%s", graphAPIVersion, wabaID, q.Encode())
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("list templates: %s", metaErrorMessage(body, resp.StatusCode))
	}
	var out struct {
		Data []TemplateInfo `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// metaErrorMessage extracts a human-friendly reason from a Graph API error body,
// preferring Meta's user-facing message and falling back to the status code.
func metaErrorMessage(body []byte, status int) string {
	var e struct {
		Error struct {
			Message      string `json:"message"`
			ErrorUserMsg string `json:"error_user_msg"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil {
		if e.Error.ErrorUserMsg != "" {
			return e.Error.ErrorUserMsg
		}
		if e.Error.Message != "" {
			return e.Error.Message
		}
	}
	return fmt.Sprintf("WhatsApp API returned status %d", status)
}
