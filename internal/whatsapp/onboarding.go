package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Embedded Signup onboarding helpers — the server-side steps after the Meta popup
// returns a code: exchange it for a token, subscribe our app to the seller's WABA,
// and register their phone number for the Cloud API. All read/return raw Graph API
// results; the caller stores the token (encrypted) on the bot. graphAPIVersion is
// shared with client.go.

func onboardingClient() *http.Client { return &http.Client{Timeout: 30 * time.Second} }

// graphError pulls Meta's {"error":{"message":...}} out of a non-2xx body.
func graphError(status int, body []byte) error {
	var e struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    int    `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return fmt.Errorf("graph %d: %s", status, e.Error.Message)
	}
	return fmt.Errorf("graph %d: %s", status, string(body))
}

// ExchangeEmbeddedSignupCode swaps the code from the Embedded Signup popup for a
// business-integration access token (server-to-server, using the app secret).
func ExchangeEmbeddedSignupCode(ctx context.Context, appID, appSecret, code string) (string, error) {
	q := url.Values{}
	q.Set("client_id", appID)
	q.Set("client_secret", appSecret)
	q.Set("code", code)
	u := fmt.Sprintf("https://graph.facebook.com/%s/oauth/access_token?%s", graphAPIVersion, q.Encode())

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	res, err := onboardingClient().Do(req)
	if err != nil {
		// NEVER return/wrap the raw *url.Error: its string contains the request URL,
		// which carries client_secret + code in the query. Return a fixed message.
		return "", errors.New("token exchange request failed")
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return "", graphError(res.StatusCode, body)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("no access_token in exchange response")
	}
	return out.AccessToken, nil
}

// SubscribeApp subscribes our app to the WABA's webhooks (so inbound messages for
// this seller reach our /webhook). Idempotent on Meta's side.
func SubscribeApp(ctx context.Context, wabaID, token string) error {
	u := fmt.Sprintf("https://graph.facebook.com/%s/%s/subscribed_apps", graphAPIVersion, wabaID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := onboardingClient().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return graphError(res.StatusCode, body)
	}
	return nil
}

// PhoneNumberBelongsToWABA reports whether phoneNumberID is one of the numbers on
// wabaID, per Graph's GET /{waba_id}/phone_numbers. Called with the caller's freshly
// exchanged token (which proves they control the WABA) — this is the authoritative
// ownership gate before we attach a number to a workspace and let it send on the
// shared global System-User token. A false result means the caller does not own the
// number and must be rejected.
func PhoneNumberBelongsToWABA(ctx context.Context, wabaID, phoneNumberID, token string) (bool, error) {
	u := fmt.Sprintf("https://graph.facebook.com/%s/%s/phone_numbers", graphAPIVersion, wabaID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := onboardingClient().Do(req)
	if err != nil {
		return false, errors.New("phone-number ownership check failed")
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return false, graphError(res.StatusCode, body)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return false, err
	}
	for _, p := range out.Data {
		if p.ID == phoneNumberID {
			return true, nil
		}
	}
	return false, nil
}

// ErrNumberNotVerified: the pasted token could not read the phone number.
var ErrNumberNotVerified = errors.New("couldn't verify this number with WhatsApp")

// VerifyTokenReadsNumber proves an access token controls phoneNumberID:
// GET /{phone_number_id}?fields=id with that token must answer 2xx with the
// same id. Anything else (Meta refusal, network error, another id) fails closed
// with an error wrapping ErrNumberNotVerified; the wrapped detail (status or
// cause, never the token or Meta's message) is for server logs only.
func VerifyTokenReadsNumber(ctx context.Context, phoneNumberID, token string) error {
	u := fmt.Sprintf("https://graph.facebook.com/%s/%s?fields=id", graphAPIVersion, url.PathEscape(phoneNumberID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("%w: build request", ErrNumberNotVerified)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := onboardingClient().Do(req)
	if err != nil {
		return fmt.Errorf("%w: graph request failed", ErrNumberNotVerified)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%w: graph status %d", ErrNumberNotVerified, res.StatusCode)
	}
	var out struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out) != nil || out.ID != phoneNumberID {
		return fmt.Errorf("%w: graph answered another id", ErrNumberNotVerified)
	}
	return nil
}

// RegisterPhone registers a phone number for the Cloud API with a 6-digit 2-step
// PIN. Required to send from a freshly-onboarded number. Safe to call repeatedly;
// the caller treats failure as non-fatal (the number may already be registered).
func RegisterPhone(ctx context.Context, phoneNumberID, token, pin string) error {
	u := fmt.Sprintf("https://graph.facebook.com/%s/%s/register", graphAPIVersion, phoneNumberID)
	payload, _ := json.Marshal(map[string]string{"messaging_product": "whatsapp", "pin": pin})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := onboardingClient().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return graphError(res.StatusCode, body)
	}
	return nil
}
