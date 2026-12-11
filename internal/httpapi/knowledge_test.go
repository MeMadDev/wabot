package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/knowledge"
)

func knowledgeServer(t *testing.T) (*Server, *bot.PostgresStore) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return &Server{store: pg, log: slog.New(slog.NewTextHandler(io.Discard, nil))}, pg
}

// knowledgeCall routes a request through the real knowledge routes as wsID.
func knowledgeCall(s *Server, wsID, method, path string, body any) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	s.knowledgeRoutes(r)
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	req = req.WithContext(context.WithValue(req.Context(), ctxKeyWorkspace, wsID))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestKnowledgeAPIFlowAndIsolation(t *testing.T) {
	s, pg := knowledgeServer(t)
	a, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	b, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	ba, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-kb-hotel-" + a.ID[:8], Name: "Lake View Hotel", SystemPrompt: "Hotel assistant. Free Wi-Fi."}, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-kb-other-" + b.ID[:8], Name: "Other", SystemPrompt: "x"}, b.ID); err != nil {
		t.Fatal(err)
	}
	base := "/bots/" + ba.ID + "/knowledge"
	_ = pg.RecordUnanswered(a.ID, ba.ID, "919800000001", "whatsapp", "Is smoking allowed in rooms?")
	_ = pg.RecordUnanswered(a.ID, ba.ID, "919800000002", "whatsapp", "Is smoking allowed in the rooms?")

	var view struct {
		Facts     []knowledge.Fact
		Questions []knowledge.Question
		Checklist knowledge.Checklist
	}
	w := knowledgeCall(s, a.ID, http.MethodGet, base, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if len(view.Questions) != 1 || view.Questions[0].Count != 2 {
		t.Fatalf("questions = %+v", view.Questions)
	}
	if strings.Contains(w.Body.String(), "919800000001") {
		t.Fatal("customer phone must not be returned")
	}
	if view.Checklist.Industry != "hotel" || view.Checklist.Covered != 1 || view.Checklist.Total < 10 {
		t.Errorf("checklist = %s %d/%d", view.Checklist.Industry, view.Checklist.Covered, view.Checklist.Total)
	}

	// Workspace B gets 404 on every route for A's bot.
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, base},
		{http.MethodPost, base + "/facts"},
		{http.MethodPost, base + "/questions/" + itoa(view.Questions[0].ID) + "/answer"},
		{http.MethodPost, base + "/questions/" + itoa(view.Questions[0].ID) + "/dismiss"},
		{http.MethodPut, base + "/business-type"},
	} {
		if w := knowledgeCall(s, b.ID, c.method, c.path, map[string]string{"question": "x", "answer": "y", "business_type": "hotel"}); w.Code != http.StatusNotFound {
			t.Errorf("%s %s as B = %d, want 404", c.method, c.path, w.Code)
		}
	}

	// Validation.
	if w := knowledgeCall(s, a.ID, http.MethodPost, base+"/facts", map[string]string{"question": "Parking", "answer": ""}); w.Code != http.StatusBadRequest {
		t.Errorf("empty answer = %d", w.Code)
	}
	if w := knowledgeCall(s, a.ID, http.MethodPost, base+"/facts", map[string]string{"question": "Parking", "answer": strings.Repeat("a", knowledge.MaxAnswerRunes+1)}); w.Code != http.StatusBadRequest {
		t.Errorf("long answer = %d", w.Code)
	}
	if w := knowledgeCall(s, a.ID, http.MethodPut, base+"/business-type", map[string]string{"business_type": "spaceship"}); w.Code != http.StatusBadRequest {
		t.Errorf("bad business type = %d", w.Code)
	}

	// Answer the question (fact name defaults to the customer's question) → resolved.
	w = knowledgeCall(s, a.ID, http.MethodPost, base+"/questions/"+itoa(view.Questions[0].ID)+"/answer", map[string]string{"answer": "Rooms are <b>non-smoking</b>; terrace is fine."})
	if w.Code != http.StatusOK {
		t.Fatalf("answer: %d %s", w.Code, w.Body)
	}
	var fact knowledge.Fact
	_ = json.Unmarshal(w.Body.Bytes(), &fact)
	if fact.Question != "Is smoking allowed in rooms?" || strings.ContainsAny(fact.Answer, "<>") {
		t.Errorf("fact = %+v (question defaulted, markup stripped)", fact)
	}
	// Add from the checklist, edit, delete.
	w = knowledgeCall(s, a.ID, http.MethodPost, base+"/facts", map[string]string{"question": "Check-in / check-out time", "answer": "12 PM / 11 AM", "topic_key": "hotel.checkin"})
	if w.Code != http.StatusOK {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	var added knowledge.Fact
	_ = json.Unmarshal(w.Body.Bytes(), &added)
	if w := knowledgeCall(s, a.ID, http.MethodPut, base+"/facts/"+itoa(added.ID), map[string]string{"question": "Check-in / check-out time", "answer": "1 PM / 11 AM", "topic_key": "hotel.checkin"}); w.Code != http.StatusOK {
		t.Errorf("edit: %d", w.Code)
	}
	w = knowledgeCall(s, a.ID, http.MethodGet, base, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if len(view.Questions) != 0 || len(view.Facts) != 2 || view.Checklist.Covered != 3 {
		t.Errorf("after answer: q=%d facts=%d covered=%d", len(view.Questions), len(view.Facts), view.Checklist.Covered)
	}
	if w := knowledgeCall(s, b.ID, http.MethodDelete, base+"/facts/"+itoa(added.ID), nil); w.Code != http.StatusNotFound {
		t.Errorf("foreign delete = %d", w.Code)
	}
	if w := knowledgeCall(s, a.ID, http.MethodDelete, base+"/facts/"+itoa(added.ID), nil); w.Code != http.StatusNoContent {
		t.Errorf("delete = %d", w.Code)
	}
	if w := knowledgeCall(s, a.ID, http.MethodPut, base+"/business-type", map[string]string{"business_type": "salon"}); w.Code != http.StatusNoContent {
		t.Errorf("set type = %d", w.Code)
	}
	w = knowledgeCall(s, a.ID, http.MethodGet, base, nil)
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if view.Checklist.Industry != "salon" || view.Checklist.Detected {
		t.Errorf("chosen type not applied: %+v", view.Checklist.Industry)
	}
}

// Meera's unanswered_questions tool reads only the signed-in workspace.
func TestAssistantUnansweredToolWorkspaceIsolation(t *testing.T) {
	s, pg := knowledgeServer(t)
	a, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	b, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	ba, _ := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-kbm-a-" + a.ID[:8], Name: "Alpha Hotel", SystemPrompt: "hotel rooms"}, a.ID)
	bb, _ := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-kbm-b-" + b.ID[:8], Name: "Beta Hotel", SystemPrompt: "hotel rooms"}, b.ID)
	_ = pg.RecordUnanswered(a.ID, ba.ID, "919811111111", "whatsapp", "Is there a swimming pool?")
	_ = pg.RecordUnanswered(b.ID, bb.ID, "919822222222", "whatsapp", "Secret question from Beta?")

	var tool func(context.Context) (any, error)
	for _, tl := range s.assistantTools(a.ID, bot.VerticalNone) {
		if tl.Name == "unanswered_questions" {
			tool = tl.Run
		}
	}
	if tool == nil {
		t.Fatal("unanswered_questions tool not registered")
	}
	out, err := tool(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	got := string(raw)
	if !strings.Contains(got, "swimming pool") || !strings.Contains(got, `"times_asked":1`) || !strings.Contains(got, "/bots/{bot}/teach") {
		t.Errorf("tool output = %s", got)
	}
	if strings.Contains(got, "Secret question") || strings.Contains(got, "9198") {
		t.Fatalf("leak across workspaces or phone exposed: %s", got)
	}
}

// Meera's complaints tool answers "any complaints?" from the signed-in workspace's
// complaint events only, with names (or a masked phone) — never another tenant's.
func TestAssistantComplaintsToolWorkspaceIsolation(t *testing.T) {
	s, pg := knowledgeServer(t)
	a, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	b, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	ba, _ := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-cmp-a-" + a.ID[:8], Name: "Alpha Hotel", SystemPrompt: "hotel"}, a.ID)
	bb, _ := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-cmp-b-" + b.ID[:8], Name: "Beta Hotel", SystemPrompt: "hotel"}, b.ID)
	pg.Flag(ba.ID, "919811112222", "complaint", "AC not working in room, wants a refund", "none", "")
	pg.Flag(ba.ID, "919811113333", "enquiry", "Asked about Deluxe rates", "medium", "")
	pg.Flag(bb.ID, "919822224444", "complaint", "Beta secret complaint", "none", "")

	var tool func(context.Context) (any, error)
	for _, tl := range s.assistantTools(a.ID, bot.VerticalNone) {
		if tl.Name == "complaints" {
			tool = tl.Run
		}
	}
	if tool == nil {
		t.Fatal("complaints tool not registered")
	}
	out, err := tool(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	got := string(raw)
	if !strings.Contains(got, "AC not working") || !strings.Contains(got, `"open_complaints":1`) || !strings.Contains(got, "2222") {
		t.Errorf("tool output = %s", got)
	}
	if strings.Contains(got, "Beta secret") || strings.Contains(got, "Deluxe rates") || strings.Contains(got, "919811112222") {
		t.Fatalf("leak across workspaces, a non-complaint, or a full phone: %s", got)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// The checklist follows the BOT's mode, not the workspace's active one: a Pets
// bot's type is locked to pet_shop (an owner pick is ignored and a change is
// refused with 409, storing nothing); a Products bot in a workspace whose stored
// mode is Pets is still detected from the bot (boutique) and can be changed.
func TestKnowledgeChecklistFollowsBotMode(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err := pg.SetWorkspaceVertical(context.Background(), ws.ID, bot.VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	s.knowledgeRoutes(r)
	call := func(vertical, method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var rd io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rd = bytes.NewReader(raw)
		}
		req := httptest.NewRequest(method, path, rd)
		req = req.WithContext(context.WithValue(context.WithValue(req.Context(), ctxKeyWorkspace, ws.ID), ctxKeyVertical, vertical))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	checklist := func(vertical, botID string) knowledge.Checklist {
		t.Helper()
		w := call(vertical, http.MethodGet, "/bots/"+botID+"/knowledge", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("get: %d %s", w.Code, w.Body)
		}
		if !strings.Contains(w.Body.String(), `"locked":`) {
			t.Errorf("checklist JSON has no locked field: %s", w.Body)
		}
		var view struct{ Checklist knowledge.Checklist }
		_ = json.Unmarshal(w.Body.Bytes(), &view)
		return view.Checklist
	}
	save := func(vertical, botID string) {
		t.Helper()
		if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: botID, Name: "Sharma Store", SystemPrompt: "Friendly assistant.", Vertical: vertical}, ws.ID); err != nil {
			t.Fatal(err)
		}
	}

	pet := "itest-kb-pet-" + ws.ID[:8]
	save(bot.VerticalPetShop, pet)
	// A type stored before the lock (via the store; the API now refuses it) is ignored.
	if err := pg.SetBotBusinessType(ws.ID, pet, "salon"); err != nil {
		t.Fatal(err)
	}
	if cl := checklist(bot.VerticalPetShop, pet); cl.Industry != knowledge.IndustryPetShop || cl.Detected || !cl.Locked {
		t.Errorf("Pets bot checklist = %q detected=%v locked=%v, want pet_shop/false/true", cl.Industry, cl.Detected, cl.Locked)
	}
	w := call(bot.VerticalPetShop, http.MethodPut, "/bots/"+pet+"/knowledge/business-type", map[string]string{"business_type": "hotel"})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"error":"this bot's business type is set by its mode"`) {
		t.Errorf("Pets bot business-type change = %d %s, want 409 locked", w.Code, w.Body)
	}
	if got, _ := pg.BotBusinessType(ws.ID, pet); got != "salon" {
		t.Errorf("refused change stored %q, want the old salon untouched", got)
	}

	gen := "itest-kb-gen-" + ws.ID[:8]
	save(bot.VerticalNone, gen)
	if cl := checklist(bot.VerticalNone, gen); cl.Industry != "boutique" || !cl.Detected || cl.Locked {
		t.Errorf("Products bot checklist (workspace stored as Pets) = %q detected=%v locked=%v, want boutique/true/false", cl.Industry, cl.Detected, cl.Locked)
	}
	if w := call(bot.VerticalNone, http.MethodPut, "/bots/"+gen+"/knowledge/business-type", map[string]string{"business_type": "hotel"}); w.Code != http.StatusNoContent {
		t.Fatalf("Products bot business-type change = %d %s, want 204", w.Code, w.Body)
	}
	if cl := checklist(bot.VerticalNone, gen); cl.Industry != "hotel" || cl.Detected || cl.Locked {
		t.Errorf("Products bot after pick = %q detected=%v locked=%v, want hotel/false/false", cl.Industry, cl.Detected, cl.Locked)
	}
}
