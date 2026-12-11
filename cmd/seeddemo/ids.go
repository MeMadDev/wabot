package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

// Every demo row carries one of these markers, so --purge deletes exactly the
// demo rows (scoped to the one workspace) and nothing else:
//   - uuid primary keys end with demoUUIDNode (deterministic per row key, so a
//     re-run hits ON CONFLICT (id) DO NOTHING instead of duplicating). The CRM
//     shows an order's first 8 hex chars as its number, so those come from the
//     hash; rows seeded before 2026-12-11 carry legacyUUIDPrefix there instead,
//     and purge and the counts still recognise them;
//   - bot ids start with demoBotPrefix;
//   - products carry source_platform = demoSource (+ a stable source_id);
//   - messages carry wa_message_id starting with demoWamidPrefix;
//   - every demo customer's phone is demoPhonePrefix + 6 digits. Indian mobiles
//     start 6-9, so 91 5xxxx xxxxx is not a real mobile; marketing.NormalizePhone
//     keeps it (12 digits starting 91) and petshop.ReceiptPhoneOK refuses it.
const (
	demoUUIDNode     = "5eedde005eed"
	legacyUUIDPrefix = "5eedde00"
	demoBotPrefix    = "seeddemo-"
	demoSource       = "seeddemo"
	demoWamidPrefix  = "wamid.SEEDDEMO."
	demoPhonePrefix  = "915550"
)

// SQL predicates for the markers above (Postgres regex / LIKE patterns).
const (
	demoUUIDRe     = "-" + demoUUIDNode + "$|^" + legacyUUIDPrefix + "-"
	legacyUUIDLike = legacyUUIDPrefix + "-%"
	demoBotLike    = demoBotPrefix + "%"
	demoWamidLike  = demoWamidPrefix + "%"
	demoPhoneRe    = "^" + demoPhonePrefix + "[0-9]{6}$"
)

// Mode keys (workspaces.vertical / bots.vertical values).
const (
	modeProducts = ""
	modePets     = "pet_shop"
)

// noMode tags a report row of a table that has no mode column.
const noMode = "*"

// modeLabel is the report label of a mode.
func modeLabel(m string) string {
	switch m {
	case modePets:
		return "pets"
	case noMode:
		return "all"
	}
	return "products"
}

// demoUUID is a valid v4-shaped uuid whose node group is demoUUIDNode and
// whose rest is a hash of (kind, key): stable across runs, distinct first 8.
func demoUUID(kind, key string) string {
	sum := sha1.Sum([]byte(kind + "\x00" + key))
	return uuidLayout(hex.EncodeToString(sum[:]))
}

// uuidLayout places the hash and the marker; a variable so a test can seed
// rows in the legacy layout and prove purge still finds them.
var uuidLayout = func(h string) string {
	return fmt.Sprintf("%s-%s-4%s-8%s-%s", h[0:8], h[8:12], h[12:15], h[15:18], demoUUIDNode)
}

// demoBotID is the id of the bot the seeder creates for a mode in workspace ws
// (only when the workspace has no bot of that mode). Purge deletes only these ids.
func demoBotID(mode, ws string) string { return demoBotPrefix + modeLabel(mode) + "-" + ws8(ws) }

// demoBotIDs are the ids the seeder may create in ws, one per mode.
func demoBotIDs(ws string) []string {
	return []string{demoBotID(modeProducts, ws), demoBotID(modePets, ws)}
}

func ws8(wsID string) string { return strings.ReplaceAll(wsID, "-", "")[:8] }

// demoPhone is the fake WhatsApp number of demo person n (n < 1,000,000).
func demoPhone(n int) string { return fmt.Sprintf("%s%06d", demoPhonePrefix, 100+n) }

func demoWamid(key string) string {
	sum := sha1.Sum([]byte(key))
	return demoWamidPrefix + hex.EncodeToString(sum[:10])
}

// ist is India time: every demo timestamp falls in shop hours here.
var ist = time.FixedZone("IST", 5*3600+1800)

// clock places demo events in the past, in IST shop hours, deterministically.
type clock struct {
	now time.Time
	rnd *rand.Rand
}

func newClock(now time.Time) *clock {
	return &clock{now: now, rnd: rand.New(rand.NewPCG(2026, 1211))}
}

// at is daysAgo days back at hh:mm IST, moved a day further back if it would not
// be at least ten minutes in the past (so nothing demo is ever due in the future).
func (c *clock) at(daysAgo, hh, mm int) time.Time {
	n := c.now.In(ist)
	t := time.Date(n.Year(), n.Month(), n.Day(), hh, mm, 0, 0, ist).AddDate(0, 0, -daysAgo)
	for !t.Before(c.now.Add(-10 * time.Minute)) {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

// shopTime is a random moment daysAgo days back between 10:00 and 20:30 IST.
func (c *clock) shopTime(daysAgo int) time.Time {
	mins := c.rnd.IntN(10*60 + 30)
	return c.at(daysAgo, 10+mins/60, mins%60)
}

func (c *clock) intn(n int) int { return c.rnd.IntN(n) }

// pick returns one element of xs.
func pick[T any](c *clock, xs []T) T { return xs[c.rnd.IntN(len(xs))] }
