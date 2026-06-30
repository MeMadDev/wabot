package instagram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OAuth for "Instagram API with Instagram Login" (DEV-002, ticket H-3). The flow:
//
//  1. Redirect the browser to the authorize URL (AuthorizeURL).
//  2. Meta redirects back with ?code= → ExchangeCode swaps it for a SHORT-lived
//     (1h) token + the IG user id.
//  3. ExchangeForLongLivedToken upgrades the short-lived token to a 60-day token.
//  4. FetchAccount reads the username (and confirms the user id).
//  5. RefreshLongLivedToken extends a 60-day token before it expires.
//
// Hosts differ by step (confirmed against current Meta docs, 2026-07):
//   - authorize:  https://www.instagram.com/oauth/authorize
//   - exchange:   https://api.instagram.com/oauth/access_token   (POST form)
//   - long-lived: https://graph.instagram.com/access_token       (GET)
//   - refresh:    https://graph.instagram.com/refresh_access_token (GET)
//   - /me:        https://graph.instagram.com/{version}/me        (GET)
//
// This package stays free of os.Getenv (R1): all creds are passed in by the
// caller, which reads them from internal/config.
const (
	authorizeURL     = "https://www.instagram.com/oauth/authorize"
	tokenExchangeURL = "https://api.instagram.com/oauth/access_token"
	longLivedURL     = "https://graph.instagram.com/access_token"
	refreshURL       = "https://graph.instagram.com/refresh_access_token"

	// MessagingScope is the permission required to read/send DMs via the
	// Instagram-with-Instagram-Login messaging API.
	MessagingScope = "instagram_business_basic,instagram_business_manage_messages,instagram_business_manage_comments"

	// LongLivedTokenTTL is the documented lifetime of a long-lived IG token.
	LongLivedTokenTTL = 60 * 24 * time.Hour
)

func oauthHTTP() *http.Client { return &http.Client{Timeout: 30 * time.Second} }

// AuthorizeURL builds the OAuth authorize URL the browser is redirected to. state
// is the signed CSRF token (HMAC of workspace+nonce — see the httpapi layer).
// configID, when non-empty, selects a Business-Login configuration (configured
// login); otherwise the explicit scope is requested.
func AuthorizeURL(appID, redirectURI, state, configID string) string {
	q := url.Values{}
	q.Set("client_id", appID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("state", state)
	if configID != "" {
		q.Set("config_id", configID)
	} else {
		q.Set("scope", MessagingScope)
	}
	return authorizeURL + "?" + q.Encode()
}

// igError pulls Meta's error message out of a non-2xx body (the IG OAuth host
// returns {"error_type":...,"error_message":...}; the Graph host returns
// {"error":{"message":...}}). We try both.
func igError(status int, body []byte) error {
	var e struct {
		ErrorMessage string `json:"error_message"`
		ErrorType    string `json:"error_type"`
		Error        struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil {
		if e.ErrorMessage != "" {
			return fmt.Errorf("instagram oauth %d: %s", status, e.ErrorMessage)
		}
		if e.Error.Message != "" {
			return fmt.Errorf("instagram oauth %d: %s", status, e.Error.Message)
		}
	}
	return fmt.Errorf("instagram oauth %d: %s", status, strings.TrimSpace(string(body)))
}

// ExchangeResult is the short-lived token + the IG user id from the code exchange.
type ExchangeResult struct {
	AccessToken string // short-lived (1h)
	UserID      string // the IG user id (string form; the API returns a number)
}

// ExchangeCode swaps the authorization code for a short-lived access token + the
// IG user id (server-to-server, app secret). redirectURI MUST match the one used
// in the authorize step.
func ExchangeCode(ctx context.Context, appID, appSecret, redirectURI, code string) (ExchangeResult, error) {
	form := url.Values{}
	form.Set("client_id", appID)
	form.Set("client_secret", appSecret)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)
	form.Set("code", code)

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, tokenExchangeURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := oauthHTTP().Do(req)
	if err != nil {
		return ExchangeResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return ExchangeResult{}, igError(res.StatusCode, body)
	}
	// The user id may decode as a JSON number or string depending on the API
	// version; accept either.
	var out struct {
		AccessToken string      `json:"access_token"`
		UserID      json.Number `json:"user_id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return ExchangeResult{}, err
	}
	if out.AccessToken == "" {
		return ExchangeResult{}, fmt.Errorf("no access_token in exchange response")
	}
	return ExchangeResult{AccessToken: out.AccessToken, UserID: out.UserID.String()}, nil
}

// ExchangeForLongLivedToken upgrades a short-lived token to a 60-day token. It
// returns the new token and its expiry.
func ExchangeForLongLivedToken(ctx context.Context, appSecret, shortLivedToken string) (token string, expiresAt time.Time, err error) {
	q := url.Values{}
	q.Set("grant_type", "ig_exchange_token")
	q.Set("client_secret", appSecret)
	q.Set("access_token", shortLivedToken)
	return getToken(ctx, longLivedURL+"?"+q.Encode())
}

// RefreshLongLivedToken extends an unexpired long-lived token for another 60 days.
// Meta requires the token to be at least 24h old and not yet expired.
func RefreshLongLivedToken(ctx context.Context, longLivedToken string) (token string, expiresAt time.Time, err error) {
	q := url.Values{}
	q.Set("grant_type", "ig_refresh_token")
	q.Set("access_token", longLivedToken)
	return getToken(ctx, refreshURL+"?"+q.Encode())
}

// getToken performs a GET that returns {access_token, expires_in} and computes the
// absolute expiry. Shared by the long-lived exchange and the refresh.
func getToken(ctx context.Context, u string) (string, time.Time, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	res, err := oauthHTTP().Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return "", time.Time{}, igError(res.StatusCode, body)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"` // seconds
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", time.Time{}, err
	}
	if out.AccessToken == "" {
		return "", time.Time{}, fmt.Errorf("no access_token in token response")
	}
	exp := time.Now().Add(LongLivedTokenTTL)
	if out.ExpiresIn > 0 {
		exp = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)
	}
	return out.AccessToken, exp, nil
}

// Account is the connected IG account's identity.
type Account struct {
	ID       string // IG user/account id (used to route inbound webhooks)
	Username string // the @handle (display name for the UI)
}

// FetchAccount reads the IG account id + username for a token (GET /me). Confirms
// the id we got from the exchange and gives us the handle to show the seller.
func FetchAccount(ctx context.Context, token string) (Account, error) {
	q := url.Values{}
	q.Set("fields", "user_id,username")
	q.Set("access_token", token)
	u := fmt.Sprintf("%s/%s/me?%s", graphBase, graphVersion, q.Encode())

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	res, err := oauthHTTP().Do(req)
	if err != nil {
		return Account{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return Account{}, igError(res.StatusCode, body)
	}
	var out struct {
		UserID   json.Number `json:"user_id"`
		ID       json.Number `json:"id"` // some versions return "id"
		Username string      `json:"username"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Account{}, err
	}
	id := out.UserID.String()
	if id == "" || id == "0" {
		id = out.ID.String()
	}
	return Account{ID: id, Username: out.Username}, nil
}
