package marketing

// Dynamic audience segments (brain-campaign-loop T1). A segment is a spine-derived
// audience the owner can target a campaign at WITHOUT hand-tagging contacts. The row
// definitions (SQL) live once in internal/bot/marketing_segment_store.go; this closed
// enum is the single source for the ids + owner-facing copy shared by the campaign
// wizard, the intel capability→segment map (T2b), and the draft prompt's audience line.

// SegmentID is the closed enum of supported dynamic segments.
type SegmentID string

const (
	// SegmentLapsedBuyers30d: paid at least once, but not in the last 30 days.
	SegmentLapsedBuyers30d SegmentID = "lapsed_buyers_30d"
	// SegmentRecentBuyers14d: has a paid order in the last 14 days.
	SegmentRecentBuyers14d SegmentID = "recent_buyers_14d"
	// SegmentRepeatBuyers: two or more paid orders.
	SegmentRepeatBuyers SegmentID = "repeat_buyers"
	// SegmentHighIntentNoOrder72h: asked with buying intent in the last week, still
	// no paid order, and the enquiry has sat for over 72h.
	SegmentHighIntentNoOrder72h SegmentID = "high_intent_no_order_72h"
)

// Segment is one selectable audience with owner-facing copy for the wizard.
type Segment struct {
	ID          SegmentID `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
}

// Segments is the ordered catalogue surfaced in the campaign wizard (display order).
var Segments = []Segment{
	{SegmentLapsedBuyers30d, "Lapsed buyers", "Bought before but not in the last 30 days"},
	{SegmentRecentBuyers14d, "Recent buyers", "Bought in the last 14 days"},
	{SegmentRepeatBuyers, "Repeat buyers", "Paid for two or more orders"},
	{SegmentHighIntentNoOrder72h, "Warm leads, no order yet", "Asked with buying intent this week but haven't ordered"},
}

// ValidSegment reports whether id is a known segment (server-side guard on the
// closed enum — a campaign never trusts a client-supplied segment id).
func ValidSegment(id string) bool {
	for _, seg := range Segments {
		if string(seg.ID) == id {
			return true
		}
	}
	return false
}
