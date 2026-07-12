package intel

import (
	"sort"
	"time"
)

// India festival calendar (BRAIN_V2_PLAN §3.1) — a static, deterministic, 0-token
// table of the major buying occasions an Indian SMB plans around, 2026–2027, plus
// wedding-season window markers (one Festival entry at each window's start).
//
// ⚠️ Maintenance (recurring chore): extend by one year every year — add 2028 by late
// 2027 or the Brain goes festival-blind. Movable dates (lunar/solar panchang, moon
// sighting) are the widely published national dates; regional observance can differ
// by ±1 day — fine for "a festival is coming, plan a campaign" purposes.

// istZone is Asia/Kolkata as a fixed offset (IST has no DST — safe forever, and it
// avoids depending on the host tzdata). Shared by the festival calendar and the
// stale-brief day-boundary check (guard.go).
var istZone = time.FixedZone("IST", 5*3600+30*60)

// festivalLookahead is how far ahead the snapshot surfaces festivals (§7.1: 21 days).
const festivalLookahead = 21 * 24 * time.Hour

// festivalDate is the calendar's date layout (also Festival.Date's JSON format).
const festivalDate = "2006-01-02"

// festivalCalendar lists festival dates in ascending order. Dates verified against
// widely published 2026/2027 panchang calendars; comments flag the movable ones.
var festivalCalendar = []struct{ date, name string }{
	// --- 2026 ---
	{"2026-01-14", "Makar Sankranti"}, // solar transit; some panchangs list Jan 15
	{"2026-01-14", "Pongal"},          // Thai Pongal, same solar transit (±1 day)
	{"2026-01-15", "Wedding season (mid-Jan to Feb)"},
	{"2026-03-04", "Holi"},        // Rangwali Holi; Holika Dahan is Mar 3
	{"2026-03-20", "Eid al-Fitr"}, // moon-dependent (±1 day)
	{"2026-04-01", "Wedding season (Apr to Jun)"},
	{"2026-08-26", "Onam"}, // Thiruvonam
	{"2026-08-28", "Raksha Bandhan"},
	{"2026-09-14", "Ganesh Chaturthi"},
	{"2026-10-11", "Navratri begins"},
	{"2026-10-20", "Dussehra"},
	{"2026-10-29", "Karva Chauth"},
	{"2026-11-01", "Wedding season (Nov to mid-Dec)"},
	{"2026-11-08", "Diwali"},    // Lakshmi Puja
	{"2026-11-10", "Bhai Dooj"}, // Diwali +2 (tithi-dependent, ±1 day)
	{"2026-12-25", "Christmas"},
	// --- 2027 ---
	{"2027-01-15", "Makar Sankranti"}, // solar transit; some panchangs list Jan 14
	{"2027-01-15", "Pongal"},          // Thai Pongal (±1 day)
	{"2027-01-15", "Wedding season (mid-Jan to Feb)"},
	{"2027-03-10", "Eid al-Fitr"}, // moon-dependent (±1 day)
	{"2027-03-22", "Holi"},        // late in 2027 (Adhik-Masa year); Holika Dahan Mar 21
	{"2027-04-01", "Wedding season (Apr to Jun)"},
	{"2027-08-17", "Raksha Bandhan"},
	{"2027-09-03", "Ganesh Chaturthi"},
	{"2027-09-14", "Onam"}, // Thiruvonam (±1 day)
	{"2027-09-30", "Navratri begins"},
	{"2027-10-09", "Dussehra"},
	{"2027-10-18", "Karva Chauth"},
	{"2027-10-29", "Diwali"},    // Lakshmi Puja
	{"2027-10-31", "Bhai Dooj"}, // Diwali +2 (tithi-dependent, ±1 day)
	{"2027-11-01", "Wedding season (Nov to mid-Dec)"},
	{"2027-12-25", "Christmas"},
}

// Upcoming returns the festivals falling within [now, now+window], with DaysAway
// computed as IST calendar-day difference (0 = today in India), sorted soonest
// first. Deterministic, 0 tokens.
func Upcoming(now time.Time, window time.Duration) []Festival {
	windowDays := int(window / (24 * time.Hour))
	ny, nm, nd := now.In(istZone).Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, istZone)

	var out []Festival
	for _, f := range festivalCalendar {
		d, err := time.ParseInLocation(festivalDate, f.date, istZone)
		if err != nil {
			continue // malformed table entry — skip rather than break the brief
		}
		daysAway := int(d.Sub(today) / (24 * time.Hour))
		if daysAway < 0 || daysAway > windowDays {
			continue
		}
		out = append(out, Festival{Name: f.name, Date: f.date, DaysAway: daysAway})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DaysAway < out[j].DaysAway })
	return out
}
