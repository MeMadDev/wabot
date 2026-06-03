package whatsapp

import (
	"strings"
	"testing"
)

func TestParseStatuses_FailedCarriesReason(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{"statuses":[
	  {"id":"wamid.failed","status":"failed","timestamp":"1","recipient_id":"91999","errors":[
	    {"code":131053,"title":"Media upload error","message":"unable to upload","error_data":{"details":"Could not retrieve media from URL"}}]},
	  {"id":"wamid.read","status":"read","timestamp":"2","recipient_id":"91999"}
	]}}]}]}`)

	st, err := ParseStatuses(body)
	if err != nil {
		t.Fatalf("ParseStatuses: %v", err)
	}
	if len(st) != 2 {
		t.Fatalf("want 2 statuses, got %d", len(st))
	}
	failed := st[0]
	if failed.Status != "failed" {
		t.Fatalf("want failed, got %q", failed.Status)
	}
	if !strings.Contains(failed.Reason, "131053") || !strings.Contains(failed.Reason, "Could not retrieve media") {
		t.Errorf("reason missing code/details: %q", failed.Reason)
	}
	// non-failed statuses carry no reason
	if st[1].Reason != "" {
		t.Errorf("read status should have no reason, got %q", st[1].Reason)
	}
}
