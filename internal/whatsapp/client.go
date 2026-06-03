// Package whatsapp wraps the Meta WhatsApp Cloud API: sending messages,
// decoding inbound webhook payloads, and verifying webhook signatures.
package whatsapp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
)

const graphAPIVersion = "v21.0"

// Client sends messages via the Cloud API.
type Client struct {
	token string
	http  *http.Client
}

// NewClient builds a Cloud API client using a Graph API access token.
func NewClient(token string) *Client {
	return &Client{token: token, http: &http.Client{Timeout: 15 * time.Second}}
}

// Send posts a message using the client's default (global) token.
func (c *Client) Send(ctx context.Context, phoneNumberID, to string, msg outbound.Message) (string, error) {
	return c.SendAs(ctx, "", phoneNumberID, to, msg)
}

// SendAs validates a typed outbound message, builds the correct Cloud API
// payload for its type, and posts it using the given access token (falling back
// to the client's default token when token is empty). It returns the WhatsApp
// message id (wamid) used to correlate later delivery/read status webhooks. The
// message is validated before any network call, so a malformed payload fails
// fast and is never sent.
func (c *Client) SendAs(ctx context.Context, token, phoneNumberID, to string, msg outbound.Message) (string, error) {
	if token == "" {
		token = c.token
	}
	payload, err := msg.BuildPayload(to)
	if err != nil {
		return "", fmt.Errorf("build %s payload: %w", msg.Type, err)
	}

	buf, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("https://graph.facebook.com/%s/%s/messages", graphAPIVersion, phoneNumberID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("send %s failed (status %d): %s", msg.Type, resp.StatusCode, string(body))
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

// SendText is a convenience wrapper for a plain text reply.
func (c *Client) SendText(ctx context.Context, phoneNumberID, to, body string) (string, error) {
	return c.Send(ctx, phoneNumberID, to, outbound.Text(body))
}

// VerifySignature checks the X-Hub-Signature-256 header against the raw request
// body using the Meta app secret. Returns true when valid (or when no secret is
// configured, to ease local testing).
func VerifySignature(appSecret string, body []byte, signatureHeader string) bool {
	if appSecret == "" {
		return true // dev convenience when app secret isn't set yet
	}
	const prefix = "sha256="
	if !strings.HasPrefix(signatureHeader, prefix) {
		return false
	}
	want := strings.TrimPrefix(signatureHeader, prefix)

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	got := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(got), []byte(want))
}
