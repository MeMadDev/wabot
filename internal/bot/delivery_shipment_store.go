package bot

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// DeliveryShipmentStore maps orders to courier shipments and resolves an inbound
// courier webhook back to a workspace/order (WhatsApp pillar B1). Postgres-only;
// the API type-asserts for it and no-ops (file mode) when unsupported.
type DeliveryShipmentStore interface {
	// SetOrderShipment records the courier shipment on an order after "approve &
	// ship" (provider + shipment id + AWB + tracking URL).
	SetOrderShipment(orderID, provider, shipmentID, awb, trackingURL string) error
	// GetOrderByAWB resolves a courier AWB (globally unique) to OUR order. The
	// workspace is taken from the order — the webhook NEVER trusts a workspace id
	// from the payload.
	GetOrderByAWB(awb string) (Order, bool)
	// GetWorkspaceByWebhookToken resolves a delivery webhook token to its (enabled)
	// workspace. Empty/unknown/disabled → ok=false.
	GetWorkspaceByWebhookToken(token string) (string, bool)
	// GetDeliveryWebhookToken returns the workspace's stored webhook token ("" when
	// none has been minted yet).
	GetDeliveryWebhookToken(wsID string) (string, error)
	// SetDeliveryWebhookToken stores/rotates the workspace's webhook token; errors
	// when there is no delivery account row to attach it to.
	SetDeliveryWebhookToken(wsID, token string) error
}

var _ DeliveryShipmentStore = (*PostgresStore)(nil)

// SetOrderShipment stamps the courier shipment onto an order.
func (s *PostgresStore) SetOrderShipment(orderID, provider, shipmentID, awb, trackingURL string) error {
	_, err := s.pool.Exec(context.Background(),
		`update orders set delivery_provider=$2, shipment_id=$3, awb=$4, tracking_url=$5 where id=$1`,
		orderID, provider, shipmentID, awb, trackingURL)
	return err
}

// GetOrderByAWB looks up the order carrying a courier AWB (uses the partial index
// orders_awb_idx). A blank AWB or no match returns ok=false.
func (s *PostgresStore) GetOrderByAWB(awb string) (Order, bool) {
	if strings.TrimSpace(awb) == "" {
		return Order{}, false
	}
	row := s.pool.QueryRow(context.Background(), orderSelect+` where awb=$1 limit 1`, awb)
	o, err := scanOrder(row)
	if err != nil {
		return Order{}, false
	}
	return o, true
}

// GetWorkspaceByWebhookToken resolves a webhook token to its workspace. The token
// is a random 256-bit secret matched exactly on an indexed column; a disabled
// account's token is rejected (enabled=true), so disconnecting kills the webhook.
func (s *PostgresStore) GetWorkspaceByWebhookToken(token string) (string, bool) {
	if strings.TrimSpace(token) == "" {
		return "", false
	}
	var wsID string
	err := s.pool.QueryRow(context.Background(),
		`select workspace_id::text from delivery_accounts where webhook_token=$1 and enabled=true`, token).Scan(&wsID)
	if err != nil {
		return "", false
	}
	return wsID, true
}

// GetDeliveryWebhookToken returns the workspace's stored token, or "" when the
// account has none (or no account row) yet.
func (s *PostgresStore) GetDeliveryWebhookToken(wsID string) (string, error) {
	var tok string
	err := s.pool.QueryRow(context.Background(),
		`select webhook_token from delivery_accounts where workspace_id=$1`, wsID).Scan(&tok)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return tok, nil
}

// SetDeliveryWebhookToken stores/rotates the workspace's webhook token. It errors
// when no delivery account exists (the owner must connect an account first).
func (s *PostgresStore) SetDeliveryWebhookToken(wsID, token string) error {
	tag, err := s.pool.Exec(context.Background(),
		`update delivery_accounts set webhook_token=$2, updated_at=now() where workspace_id=$1`, wsID, token)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("no delivery account to attach a webhook token")
	}
	return nil
}
