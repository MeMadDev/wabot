package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	shiprocketBaseURL = "https://apiv2.shiprocket.in/v1/external"

	// Shiprocket auth tokens live 240h (10 days). Refresh proactively well before
	// then so a live call never races an expiry; a mid-flight 401 is still handled
	// by a transparent single re-login (see authed).
	tokenRefreshAfter     = 216 * time.Hour // 9 of the 10 days
	shiprocketHTTPTimeout = 20 * time.Second
	maxRespBytes          = 1 << 20 // cap courier responses we read into memory

	// Small-parcel defaults (cm / kg) when the owner hasn't configured a package —
	// a courier rejects a zero/blank package.
	defaultLengthCM  = 10.0
	defaultBreadthCM = 10.0
	defaultHeightCM  = 10.0
	defaultWeightKG  = 0.5

	paymentPrepaid = "Prepaid"
)

// cachedToken is a per-workspace auth token with its issue time (for expiry).
type cachedToken struct {
	token    string
	issuedAt time.Time
}

// Shiprocket is the courier adapter. Stateless per request except the
// per-workspace auth-token cache. stdlib HTTP only (no SDK), per repo convention.
type Shiprocket struct {
	baseURL string
	httpc   *http.Client
	mu      sync.Mutex
	tokens  map[string]cachedToken
}

// NewShiprocket builds the adapter with a bounded HTTP client and an empty token
// cache. It performs no network calls (inert until a workspace ships an order).
func NewShiprocket() *Shiprocket {
	return &Shiprocket{
		baseURL: shiprocketBaseURL,
		httpc:   &http.Client{Timeout: shiprocketHTTPTimeout},
		tokens:  map[string]cachedToken{},
	}
}

func (c *Shiprocket) Name() string { return "shiprocket" }

// Login returns a valid bearer token for the workspace, using the cache.
func (c *Shiprocket) Login(ctx context.Context, creds Credentials) (string, error) {
	return c.token(ctx, creds, false)
}

// token returns a valid bearer token for the workspace: the cached one unless
// force is set or it is near expiry, otherwise a fresh /auth/login.
func (c *Shiprocket) token(ctx context.Context, creds Credentials, force bool) (string, error) {
	if strings.TrimSpace(creds.Email) == "" || strings.TrimSpace(creds.Password) == "" {
		return "", errors.New("delivery: missing courier credentials")
	}
	if !force {
		c.mu.Lock()
		ct, ok := c.tokens[creds.WorkspaceID]
		c.mu.Unlock()
		if ok && ct.token != "" && time.Since(ct.issuedAt) < tokenRefreshAfter {
			return ct.token, nil
		}
	}
	tok, err := c.login(ctx, creds)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.tokens[creds.WorkspaceID] = cachedToken{token: tok, issuedAt: time.Now()}
	c.mu.Unlock()
	return tok, nil
}

// login performs POST /auth/login. Errors never include the courier's response
// body (which could echo the submitted credentials).
func (c *Shiprocket) login(ctx context.Context, creds Credentials) (string, error) {
	body, _ := json.Marshal(map[string]string{"email": creds.Email, "password": creds.Password})
	status, raw, err := c.do(ctx, http.MethodPost, "/auth/login", "", body)
	if err != nil {
		return "", err
	}
	if status/100 != 2 {
		return "", fmt.Errorf("delivery: courier login rejected (%d)", status)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Token == "" {
		return "", errors.New("delivery: unexpected login response")
	}
	return out.Token, nil
}

// authed performs an authenticated JSON request with a single transparent
// re-login on a 401 (covers a token invalidated before its 10-day TTL). in and
// out may be nil. Decodes a 2xx body into out.
func (c *Shiprocket) authed(ctx context.Context, creds Credentials, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		body, _ = json.Marshal(in)
	}
	tok, err := c.token(ctx, creds, false)
	if err != nil {
		return err
	}
	status, raw, err := c.do(ctx, method, path, tok, body)
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized {
		if tok, err = c.token(ctx, creds, true); err != nil {
			return err
		}
		if status, raw, err = c.do(ctx, method, path, tok, body); err != nil {
			return err
		}
	}
	if status/100 != 2 {
		return fmt.Errorf("delivery: courier request failed (%d)", status)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return errors.New("delivery: unexpected courier response")
		}
	}
	return nil
}

// do issues one HTTP request and returns the status + capped body. It never
// returns the body in an error (callers keep courier internals out of user-facing
// errors).
func (c *Shiprocket) do(ctx context.Context, method, path, token string, body []byte) (int, []byte, error) {
	var r io.Reader
	if len(body) > 0 {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, r)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.httpc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	return resp.StatusCode, raw, nil
}

// CreateShipment registers our order via POST /orders/create/adhoc and returns
// the courier's shipment id.
func (c *Shiprocket) CreateShipment(ctx context.Context, creds Credentials, req ShipmentRequest) (ShipmentResult, error) {
	var out struct {
		OrderID    json.Number `json:"order_id"`
		ShipmentID json.Number `json:"shipment_id"`
	}
	if err := c.authed(ctx, creds, http.MethodPost, "/orders/create/adhoc", buildAdhocOrder(req), &out); err != nil {
		return ShipmentResult{}, err
	}
	sid := out.ShipmentID.String()
	if sid == "" || sid == "0" {
		return ShipmentResult{}, errors.New("delivery: courier did not return a shipment id")
	}
	return ShipmentResult{ShipmentID: sid, OrderID: out.OrderID.String()}, nil
}

// buildAdhocOrder shapes a ShipmentRequest into the courier's create-order body.
// Money crosses the wire here in rupees (paiseToRupees) — the single boundary
// where our paise become the courier's decimal rupees. Package defaults fill in
// for a blank parcel.
func buildAdhocOrder(req ShipmentRequest) map[string]any {
	items := make([]map[string]any, 0, len(req.Items))
	for _, it := range req.Items {
		units := it.Units
		if units < 1 {
			units = 1
		}
		items = append(items, map[string]any{
			"name":          it.Name,
			"sku":           nz(it.SKU, it.Name),
			"units":         units,
			"selling_price": paiseToRupees(it.PricePaise),
		})
	}
	pkg := req.Package
	if pkg.Length <= 0 {
		pkg.Length = defaultLengthCM
	}
	if pkg.Breadth <= 0 {
		pkg.Breadth = defaultBreadthCM
	}
	if pkg.Height <= 0 {
		pkg.Height = defaultHeightCM
	}
	if pkg.Weight <= 0 {
		pkg.Weight = defaultWeightKG
	}
	return map[string]any{
		"order_id":              req.OrderID, // OUR order id → echoed in webhooks
		"order_date":            req.OrderDate,
		"pickup_location":       req.PickupLocation,
		"billing_customer_name": req.Billing.Name,
		"billing_last_name":     "",
		"billing_address":       req.Billing.Address,
		"billing_city":          req.Billing.City,
		"billing_pincode":       req.Billing.Pincode,
		"billing_state":         req.Billing.State,
		"billing_country":       nz(req.Billing.Country, "India"),
		"billing_email":         req.Billing.Email,
		"billing_phone":         req.Billing.Phone,
		"shipping_is_billing":   true,
		"order_items":           items,
		"payment_method":        nz(req.PaymentMethod, paymentPrepaid),
		"sub_total":             paiseToRupees(req.SubtotalPaise),
		"length":                pkg.Length,
		"breadth":               pkg.Breadth,
		"height":                pkg.Height,
		"weight":                pkg.Weight,
	}
}

// AssignAWB books a courier for a shipment via POST /courier/assign/awb.
func (c *Shiprocket) AssignAWB(ctx context.Context, creds Credentials, shipmentID string) (AWBResult, error) {
	var out struct {
		Response struct {
			Data struct {
				AWBCode     string `json:"awb_code"`
				CourierName string `json:"courier_name"`
			} `json:"data"`
		} `json:"response"`
	}
	if err := c.authed(ctx, creds, http.MethodPost, "/courier/assign/awb", map[string]any{"shipment_id": shipmentID}, &out); err != nil {
		return AWBResult{}, err
	}
	if out.Response.Data.AWBCode == "" {
		return AWBResult{}, errors.New("delivery: courier did not assign an AWB")
	}
	return AWBResult{AWB: out.Response.Data.AWBCode, CourierName: out.Response.Data.CourierName}, nil
}

// Track polls GET /courier/track/awb/{awb} — the fallback to the push webhook.
func (c *Shiprocket) Track(ctx context.Context, creds Credentials, awb string) (TrackResult, error) {
	var out struct {
		TrackingData struct {
			ShipmentStatus int `json:"shipment_status"`
			ShipmentTrack  []struct {
				AWBCode       string `json:"awb_code"`
				CurrentStatus string `json:"current_status"`
				CourierName   string `json:"courier_name"`
			} `json:"shipment_track"`
		} `json:"tracking_data"`
	}
	if err := c.authed(ctx, creds, http.MethodGet, "/courier/track/awb/"+url.PathEscape(awb), nil, &out); err != nil {
		return TrackResult{}, err
	}
	res := TrackResult{AWB: awb, StatusCode: out.TrackingData.ShipmentStatus}
	if len(out.TrackingData.ShipmentTrack) > 0 {
		t := out.TrackingData.ShipmentTrack[0]
		res.CurrentStatus = t.CurrentStatus
		res.CourierName = t.CourierName
		if t.AWBCode != "" {
			res.AWB = t.AWBCode
		}
	}
	return res, nil
}

// paiseToRupees converts our integer paise to the decimal rupees the courier API
// expects. This is the only place money leaves our system as a non-paise value.
func paiseToRupees(paise int64) float64 { return float64(paise) / 100 }

// nz returns def when s is blank.
func nz(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
