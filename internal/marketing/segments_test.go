package marketing

import "testing"

// TestValidSegment covers the closed-enum guard: every catalogued segment is valid,
// and anything else (empty, junk, a near-miss) is rejected so the server never trusts
// a client-supplied segment id.
func TestValidSegment(t *testing.T) {
	for _, seg := range Segments {
		if !ValidSegment(string(seg.ID)) {
			t.Errorf("ValidSegment(%q) = false, want true (it's in the catalogue)", seg.ID)
		}
		if seg.Title == "" || seg.Description == "" {
			t.Errorf("segment %q is missing owner-facing copy (title=%q desc=%q)", seg.ID, seg.Title, seg.Description)
		}
	}
	for _, bad := range []string{"", "lapsed", "LAPSED_BUYERS_30D", "everyone", "repeat_buyers "} {
		if ValidSegment(bad) {
			t.Errorf("ValidSegment(%q) = true, want false", bad)
		}
	}
}

// TestSegmentsExposeTheFourIDs pins the catalogue to the four supported ids so a
// rename or drop is a deliberate, test-visible change (the wizard + the T2b capability
// map key off these).
func TestSegmentsExposeTheFourIDs(t *testing.T) {
	want := map[SegmentID]bool{
		SegmentLapsedBuyers30d: true, SegmentRecentBuyers14d: true,
		SegmentRepeatBuyers: true, SegmentHighIntentNoOrder72h: true,
	}
	if len(Segments) != len(want) {
		t.Fatalf("len(Segments) = %d, want %d", len(Segments), len(want))
	}
	for _, seg := range Segments {
		if !want[seg.ID] {
			t.Errorf("unexpected segment id %q in the catalogue", seg.ID)
		}
	}
}
