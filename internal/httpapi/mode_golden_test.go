package httpapi

import (
	"bytes"
	"context"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

// Mode separation, acceptance check 1: a Products-mode (general) workspace reads
// byte-identical JSON before and after the mode split. The goldens were captured
// on the pre-split code (main at 438d7a3) and are never regenerated to make a
// failing run pass: a diff here means general workspaces changed.

var updateModeGolden = flag.Bool("update-mode-golden", false, "rewrite testdata/mode_golden/*.json")

// modeRouter serves the real /api router as the given Supabase user, so the
// workspace and its active mode are resolved by requireWorkspace, not injected.
func modeRouter(s *Server, owner string) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), ctxKeyOwner, owner)))
		})
	})
	r.Route("/api", s.adminRoutes)
	return r
}

func modeGet(t *testing.T, h http.Handler, path string) []byte {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}

// modeFixture is one mode's seeded data inside a workspace.
type modeFixture struct {
	botID string
	waID  string
}

// seedModeFixture writes one bot (bound to a number), two categories, two
// products, one order, a two-message chat and a lead, all in vertical.
func seedModeFixture(t *testing.T, pg *bot.PostgresStore, wsID, vertical, tag string) modeFixture {
	t.Helper()
	f := modeFixture{botID: "itest-mode-" + tag + "-" + wsID[:8], waID: "91980000" + tag4(tag)}
	if _, err := pg.SaveInWorkspace(bot.BotConfig{
		ID: f.botID, Name: "Lake View " + tag, PhoneNumberID: "pnid-" + tag + "-" + wsID[:8],
		SystemPrompt: "You are the " + tag + " assistant.", Model: "gemini-2.5-flash", Vertical: vertical,
	}, wsID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"Rooms " + tag, "Extras " + tag} {
		if _, err := pg.CreateCategory(wsID, vertical, c); err != nil {
			t.Fatal(err)
		}
	}
	for i, p := range []bot.Product{
		{Name: "Deluxe " + tag, Price: "₹3,499", Unit: "per night", Category: "Rooms " + tag, Active: true, Position: 0},
		{Name: "Breakfast " + tag, Price: "₹350", Category: "Extras " + tag, Active: true, Position: 1},
	} {
		if _, err := pg.SaveProductInWorkspace(wsID, vertical, p); err != nil {
			t.Fatalf("product %d: %v", i, err)
		}
	}
	if _, err := pg.CreateOrder(bot.Order{
		WorkspaceID: wsID, Source: "web", CustomerName: "Asha " + tag, CustomerPhone: f.waID,
		Items:  []bot.OrderItem{{Name: "Deluxe " + tag, Price: "₹3,499", AmountEach: 349900, Qty: 1, Kind: "product"}},
		Amount: 349900, Subtotal: 349900, Vertical: vertical,
	}); err != nil {
		t.Fatal(err)
	}
	if !pg.RecordInbound(f.botID, f.waID, "Is a room free tonight?", "wamid.in-"+tag+"-"+wsID[:8], "whatsapp", "") {
		t.Fatal("inbound not recorded")
	}
	pg.RecordOutbound(f.botID, f.waID, "Yes, Deluxe is free.", "wamid.out-"+tag+"-"+wsID[:8], "whatsapp")
	pg.Flag(f.botID, f.waID, "enquiry", "Room tonight", "high", "")
	return f
}

// tag4 turns a fixture tag into four stable digits for a phone suffix.
func tag4(tag string) string {
	var n int
	for _, c := range tag {
		n = (n*31 + int(c)) % 10000
	}
	return string([]byte{byte('0' + n/1000), byte('0' + n/100%10), byte('0' + n/10%10), byte('0' + n%10)})
}

var (
	goldenUUID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	goldenTS   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})`)
	goldenNum  = regexp.MustCompile(`"(id|product_id)":\d+`)
)

// normalizeGolden masks only what differs run to run (ids, the workspace-derived
// suffixes, timestamps); every other byte must match.
func normalizeGolden(b []byte, wsID string) []byte {
	b = bytes.ReplaceAll(b, []byte(wsID), []byte("WSUUID"))
	b = bytes.ReplaceAll(b, []byte(wsID[:8]), []byte("WSID"))
	b = goldenUUID.ReplaceAll(b, []byte("<uuid>"))
	b = goldenTS.ReplaceAll(b, []byte("<ts>"))
	b = goldenNum.ReplaceAll(b, []byte(`"$1":0`))
	return append(bytes.TrimRight(b, "\n"), '\n')
}

// generalEndpoints are the reads check 1 freezes for a Products-mode workspace.
func generalEndpoints(f modeFixture) map[string]string {
	return map[string]string{
		"bots":          "/api/bots",
		"stats":         "/api/stats",
		"products":      "/api/products",
		"categories":    "/api/categories",
		"orders":        "/api/orders",
		"conversations": "/api/bots/" + f.botID + "/conversations",
		"messages":      "/api/bots/" + f.botID + "/conversations/" + f.waID,
		"events":        "/api/bots/" + f.botID + "/events",
	}
}

func TestModeGeneralByteIdentical(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	f := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	h := modeRouter(s, owner)

	dir := filepath.Join("testdata", "mode_golden")
	for name, path := range generalEndpoints(f) {
		got := normalizeGolden(modeGet(t, h, path), ws.ID)
		file := filepath.Join(dir, name+".json")
		if *updateModeGolden {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s (%s) changed for a general workspace\n got: %s\nwant: %s", name, path, got, want)
		}
	}
}
