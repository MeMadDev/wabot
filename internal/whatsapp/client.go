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
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/safehttp"
)

// ErrNotSent marks a request Meta certainly did not act on: the message failed
// to build/validate, or Meta refused it with a 4xx (a send or a template
// submit). A transport error, timeout or 5xx is NOT marked — Meta may have
// accepted it, or never saw it.
var ErrNotSent = errors.New("whatsapp: message not sent")

type notSentError struct{ error }

func (e notSentError) Unwrap() []error { return []error{e.error, ErrNotSent} }

// NotSent wraps err so errors.Is(err, ErrNotSent) holds; the message is unchanged.
func NotSent(err error) error { return notSentError{err} }

// maxMediaBytes caps how much we'll download+upload for an image (WhatsApp's
// image limit is 5MB).
const maxMediaBytes = 5 << 20

// UploadMediaFromURL downloads an image from srcURL (with a browser-like
// User-Agent, so hotlink/UA-protected CDNs that 404 Meta's fetcher still serve
// us) and uploads the bytes to WhatsApp, returning a reusable media id. This
// makes media delivery robust: Meta never has to fetch the original URL. Only
// JPEG/PNG are accepted (WhatsApp's supported image types); anything else
// returns an error so the caller can fall back to text.
func (c *Client) UploadMediaFromURL(ctx context.Context, token, phoneNumberID, srcURL string) (string, error) {
	if token == "" {
		token = c.token
	}
	// 1) Fetch the source image as a browser would.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; wabot/1.0; +https://wabot)")
	// Ask ONLY for the formats WhatsApp accepts. Many CDNs (e.g. Shopify) content-
	// negotiate on Accept and would return webp/avif if we advertised them — which
	// WhatsApp rejects. Forcing jpeg/png makes the CDN serve a sendable image.
	req.Header.Set("Accept", "image/jpeg,image/png")
	// SSRF guard: the source URL is merchant/arbitrary, so fetch it through the
	// hardened client (dial-time private-IP check + no cross-host/downgrade
	// redirects). The Graph upload below stays on the plain client (trusted host).
	resp, err := c.fetchHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("fetch image (status %d)", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	ct = strings.TrimSpace(strings.ToLower(ct))
	if ct != "image/jpeg" && ct != "image/png" {
		return "", fmt.Errorf("unsupported image content-type %q", ct)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxMediaBytes {
		return "", fmt.Errorf("image exceeds %d bytes", maxMediaBytes)
	}

	// 2) Upload the bytes to WhatsApp → media id.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("messaging_product", "whatsapp")
	ext := "jpg"
	if ct == "image/png" {
		ext = "png"
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="upload.%s"`, ext))
	h.Set("Content-Type", ct)
	fw, err := mw.CreatePart(h)
	if err != nil {
		return "", err
	}
	if _, err := fw.Write(data); err != nil {
		return "", err
	}
	mw.Close()

	url := fmt.Sprintf("https://graph.facebook.com/%s/%s/media", graphAPIVersion, phoneNumberID)
	ureq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &buf)
	if err != nil {
		return "", err
	}
	ureq.Header.Set("Authorization", "Bearer "+token)
	ureq.Header.Set("Content-Type", mw.FormDataContentType())
	uresp, err := c.http.Do(ureq)
	if err != nil {
		return "", err
	}
	defer uresp.Body.Close()
	body, _ := io.ReadAll(uresp.Body)
	if uresp.StatusCode >= 300 {
		return "", fmt.Errorf("upload media (status %d): %s", uresp.StatusCode, string(body))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.ID == "" {
		return "", fmt.Errorf("upload media: no id in response")
	}
	return out.ID, nil
}

const graphAPIVersion = "v21.0"

// Client sends messages via the Cloud API.
type Client struct {
	token string
	appID string // Meta App ID — for resumable upload of media-header template samples
	http  *http.Client
	// fetchHTTP fetches merchant/arbitrary image URLs for UploadMediaFromURL. It
	// is SSRF-guarded (dial-time IP check + no cross-host/downgrade redirects);
	// the Graph API send path deliberately keeps the plain http client above.
	fetchHTTP *http.Client
}

// NewClient builds a Cloud API client using a Graph API access token.
func NewClient(token string) *Client {
	return &Client{
		token:     token,
		http:      &http.Client{Timeout: 15 * time.Second},
		fetchHTTP: safehttp.Client(15 * time.Second),
	}
}

// SetAppID sets the Meta App ID used by the Resumable Upload API (media-header
// template samples). Optional — only media-header template submits need it.
func (c *Client) SetAppID(id string) { c.appID = id }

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
		return "", NotSent(fmt.Errorf("build %s payload: %w", msg.Type, err))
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
		err := fmt.Errorf("send %s failed (status %d): %s", msg.Type, resp.StatusCode, string(body))
		if resp.StatusCode/100 == 4 {
			err = NotSent(err)
		}
		return "", err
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
// body using the Meta app secret. Returns true only when valid: with no secret
// configured nothing verifies (fail closed), so a local webhook test needs
// WHATSAPP_APP_SECRET and a signed body. config.Load refuses to boot on Render
// without the secret.
func VerifySignature(appSecret string, body []byte, signatureHeader string) bool {
	if appSecret == "" {
		return false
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
