package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// This file adds WhatsApp message-template (HSM) MANAGEMENT against the Graph API:
// submitting a template for Meta approval and syncing its review status. Sending an
// approved template is a separate concern (the campaign path). The structs mirror
// Meta's wire format exactly; the marketing package maps its own Template into a
// CreateTemplateRequest at the call site, so this stays a dependency-free leaf.

// TemplateButton is a CTA on a template (Meta wire shape; types are UPPER-CASE).
type TemplateButton struct {
	Type        string   `json:"type"`                   // QUICK_REPLY | URL | PHONE_NUMBER | COPY_CODE
	Text        string   `json:"text,omitempty"`         // button label
	URL         string   `json:"url,omitempty"`          // URL buttons (may end with {{1}})
	PhoneNumber string   `json:"phone_number,omitempty"` // PHONE_NUMBER buttons
	Example     []string `json:"example,omitempty"`      // URL dynamic example / COPY_CODE sample
}

// TemplateExample carries the sample values Meta requires to review a template.
type TemplateExample struct {
	BodyText     [][]string `json:"body_text,omitempty"`     // one example row: [["Priya","20%"]]
	HeaderText   []string   `json:"header_text,omitempty"`   // header text variable sample
	HeaderHandle []string   `json:"header_handle,omitempty"` // media-header sample (from resumable upload)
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
	Status   string `json:"status"` // PENDING | APPROVED | REJECTED
	Category string `json:"category"`
}

// TemplateInfo is a synced template's status from Meta (list endpoint).
type TemplateInfo struct {
	Name           string `json:"name"`
	Status         string `json:"status"` // APPROVED | PENDING | REJECTED | ...
	Category       string `json:"category"`
	Language       string `json:"language"`
	RejectedReason string `json:"rejected_reason"`
	Components     []struct {
		Type string `json:"type"` // HEADER | BODY | FOOTER | BUTTONS
		Text string `json:"text"`
	} `json:"components"`
}

// BodyText is the template's body as Meta currently holds it ("" if not listed).
func (t TemplateInfo) BodyText() string {
	for _, c := range t.Components {
		if strings.EqualFold(c.Type, "BODY") {
			return c.Text
		}
	}
	return ""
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
		apiErr := newAPIError("submit template", body, resp.StatusCode)
		if resp.StatusCode/100 == 4 {
			return CreateTemplateResult{}, NotSent(apiErr)
		}
		return CreateTemplateResult{}, apiErr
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
	q.Set("fields", "name,status,category,language,rejected_reason,components")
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
		return nil, newAPIError("list templates", body, resp.StatusCode)
	}
	var out struct {
		Data []TemplateInfo `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// TemplateMessage is a fully-resolved approved-template send for one recipient.
// Only the fields the template actually uses need be set.
type TemplateMessage struct {
	Name            string
	Language        string
	HeaderImageURL  string   // media header (image)
	HeaderVideoURL  string   // media header (video)
	HeaderDocURL    string   // media header (document)
	HeaderTextParam string   // value for a header text {{1}}
	BodyParams      []string // values for body {{1}}..{{n}}
	URLButtonParam  string   // value for the dynamic-URL button's {{1}}
	URLButtonIndex  int      // that button's position in the template's buttons
	CopyCode        string   // value for a copy-code button
	CopyCodeIndex   int      // that button's position in the template's buttons
}

// SendTemplate sends an APPROVED template message to one recipient, resolving the
// header, body, and button parameters. Returns the wamid for delivery-status
// correlation. token falls back to the global token when empty. This is the only
// way to message a contact outside the 24h session window.
func (c *Client) SendTemplate(ctx context.Context, token, phoneNumberID, to string, m TemplateMessage) (string, error) {
	if token == "" {
		token = c.token
	}
	var components []map[string]any
	// Header component (media or text variable).
	switch {
	case m.HeaderImageURL != "":
		components = append(components, map[string]any{"type": "header", "parameters": []map[string]any{{"type": "image", "image": map[string]string{"link": m.HeaderImageURL}}}})
	case m.HeaderVideoURL != "":
		components = append(components, map[string]any{"type": "header", "parameters": []map[string]any{{"type": "video", "video": map[string]string{"link": m.HeaderVideoURL}}}})
	case m.HeaderDocURL != "":
		components = append(components, map[string]any{"type": "header", "parameters": []map[string]any{{"type": "document", "document": map[string]string{"link": m.HeaderDocURL}}}})
	case m.HeaderTextParam != "":
		components = append(components, map[string]any{"type": "header", "parameters": []map[string]any{{"type": "text", "text": m.HeaderTextParam}}})
	}
	// Body parameters.
	if len(m.BodyParams) > 0 {
		params := make([]map[string]string, 0, len(m.BodyParams))
		for _, p := range m.BodyParams {
			params = append(params, map[string]string{"type": "text", "text": p})
		}
		components = append(components, map[string]any{"type": "body", "parameters": params})
	}
	// Button parameters: Meta's "index" is the button's position among ALL the
	// template's buttons (quick replies and static links included).
	if m.URLButtonParam != "" {
		components = append(components, map[string]any{"type": "button", "sub_type": "url", "index": strconv.Itoa(m.URLButtonIndex), "parameters": []map[string]string{{"type": "text", "text": m.URLButtonParam}}})
	}
	if m.CopyCode != "" {
		components = append(components, map[string]any{"type": "button", "sub_type": "copy_code", "index": strconv.Itoa(m.CopyCodeIndex), "parameters": []map[string]string{{"type": "coupon_code", "coupon_code": m.CopyCode}}})
	}
	tmpl := map[string]any{
		"name":     m.Name,
		"language": map[string]string{"code": m.Language},
	}
	if len(components) > 0 {
		tmpl["components"] = components
	}
	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                to,
		"type":              "template",
		"template":          tmpl,
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	endpoint := fmt.Sprintf("https://graph.facebook.com/%s/%s/messages", graphAPIVersion, phoneNumberID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", newAPIError("", body, resp.StatusCode)
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &out)
	if len(out.Messages) > 0 {
		return out.Messages[0].ID, nil
	}
	return "", nil
}

// UploadResumableFromURL downloads a media URL and uploads it via Meta's Resumable
// Upload API, returning a header handle to use as a media-header template's example.
// Requires the App ID (SetAppID). token falls back to the global token when empty.
func (c *Client) UploadResumableFromURL(ctx context.Context, token, mediaURL string) (string, error) {
	if token == "" {
		token = c.token
	}
	if c.appID == "" {
		return "", fmt.Errorf("media-header templates need META_APP_ID configured on the server")
	}
	// 1. Download the sample bytes.
	dreq, err := http.NewRequestWithContext(ctx, http.MethodGet, mediaURL, nil)
	if err != nil {
		return "", err
	}
	dresp, err := c.http.Do(dreq)
	if err != nil {
		return "", err
	}
	defer dresp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(dresp.Body, maxMediaBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) == 0 || int64(len(data)) > maxMediaBytes {
		return "", fmt.Errorf("sample media is empty or larger than the %dMB limit", maxMediaBytes>>20)
	}
	mime := dresp.Header.Get("Content-Type")
	if mime == "" {
		mime = http.DetectContentType(data)
	}

	// 2. Open a resumable upload session.
	startURL := fmt.Sprintf("https://graph.facebook.com/%s/%s/uploads?file_length=%d&file_type=%s",
		graphAPIVersion, c.appID, len(data), url.QueryEscape(mime))
	sreq, err := http.NewRequestWithContext(ctx, http.MethodPost, startURL, nil)
	if err != nil {
		return "", err
	}
	sreq.Header.Set("Authorization", "OAuth "+token)
	sresp, err := c.http.Do(sreq)
	if err != nil {
		return "", err
	}
	defer sresp.Body.Close()
	sbody, _ := io.ReadAll(sresp.Body)
	if sresp.StatusCode >= 300 {
		return "", newAPIError("start upload", sbody, sresp.StatusCode)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(sbody, &session); err != nil || session.ID == "" {
		return "", fmt.Errorf("start upload: no session id")
	}

	// 3. Upload the bytes; the response carries the handle.
	upURL := fmt.Sprintf("https://graph.facebook.com/%s/%s", graphAPIVersion, session.ID)
	ureq, err := http.NewRequestWithContext(ctx, http.MethodPost, upURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	ureq.Header.Set("Authorization", "OAuth "+token)
	ureq.Header.Set("file_offset", "0")
	uresp, err := c.http.Do(ureq)
	if err != nil {
		return "", err
	}
	defer uresp.Body.Close()
	ubody, _ := io.ReadAll(uresp.Body)
	if uresp.StatusCode >= 300 {
		return "", newAPIError("upload media", ubody, uresp.StatusCode)
	}
	var out struct {
		H string `json:"h"`
	}
	if err := json.Unmarshal(ubody, &out); err != nil || out.H == "" {
		return "", fmt.Errorf("upload media: no handle returned")
	}
	return out.H, nil
}

// APIError is a Graph API error answer (an HTTP status >= 300), with Meta's
// owner-facing text (error_user_title / error_user_msg) kept apart from its
// developer message. Error() is "<op>: <reason>" (just the reason with no op),
// the reason preferring Meta's user message, then its message, then the status.
type APIError struct {
	Op        string
	Status    int
	Message   string // error.message: developer text
	UserTitle string // error.error_user_title
	UserMsg   string // error.error_user_msg
}

func (e *APIError) Error() string {
	reason := e.UserMsg
	if reason == "" {
		reason = e.Message
	}
	if reason == "" {
		reason = fmt.Sprintf("WhatsApp API returned status %d", e.Status)
	}
	if e.Op == "" {
		return reason
	}
	return e.Op + ": " + reason
}

// Refused reports whether Meta refused the request itself (a 4xx), which the
// owner can fix, as opposed to an outage on Meta's side.
func (e *APIError) Refused() bool { return e.Status/100 == 4 }

// OwnerText is Meta's owner-facing explanation ("<title>: <message>", or
// either alone), "" when Meta sent none.
func (e *APIError) OwnerText() string {
	title, msg := strings.TrimSpace(e.UserTitle), strings.TrimSpace(e.UserMsg)
	switch {
	case title != "" && msg != "":
		return title + ": " + msg
	case msg != "":
		return msg
	}
	return title
}

func newAPIError(op string, body []byte, status int) *APIError {
	var e struct {
		Error struct {
			Message        string `json:"message"`
			ErrorUserTitle string `json:"error_user_title"`
			ErrorUserMsg   string `json:"error_user_msg"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	return &APIError{Op: op, Status: status, Message: e.Error.Message,
		UserTitle: e.Error.ErrorUserTitle, UserMsg: e.Error.ErrorUserMsg}
}
