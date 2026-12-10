package petshop

import (
	"errors"
	"testing"
	"time"
)

func TestSettleRequestNormalize(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	past := now.Add(-48 * time.Hour)
	future := now.Add(time.Hour)
	cases := []struct {
		name string
		req  SettleRequest
		want time.Time
		ok   bool
	}{
		{"cash, default now", SettleRequest{Method: PaymentCash}, now, true},
		{"upi, backdated", SettleRequest{Method: PaymentUPI, PaidAt: &past}, past, true},
		{"due is not a settle method", SettleRequest{Method: PaymentDue}, time.Time{}, false},
		{"unknown method", SettleRequest{Method: "card"}, time.Time{}, false},
		{"future", SettleRequest{Method: PaymentCash, PaidAt: &future}, time.Time{}, false},
	}
	for _, c := range cases {
		got, err := c.req.Normalize(now)
		if c.ok != (err == nil) || (c.ok && !got.Equal(c.want)) {
			t.Errorf("%s: got %v, %v", c.name, got, err)
		}
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error %v is not ErrInvalid", c.name, err)
		}
	}
	if !errors.Is(ErrPaidBeforeBill, ErrInvalid) {
		t.Error("ErrPaidBeforeBill must be ErrInvalid")
	}
}
