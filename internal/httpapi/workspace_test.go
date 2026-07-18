package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

// fakeWorkspaceStore layers bot.WorkspaceStore over the IDOR fakeStore so the
// updateWorkspace handler's store type-assertion succeeds. It holds a single
// workspace ("wsA") and records the UpdateWorkspace argument, so a test can
// prove a rejected payload never reaches the write.
type fakeWorkspaceStore struct {
	*fakeStore
	ws      bot.Workspace
	updated *bot.Workspace
}

func newFakeWorkspaceStore() *fakeWorkspaceStore {
	return &fakeWorkspaceStore{
		fakeStore: &fakeStore{},
		ws:        bot.Workspace{ID: "wsA", Name: "Acme", Plan: "free_trial", PauseResumeMinutes: 240},
	}
}

func (f *fakeWorkspaceStore) GetOrCreateWorkspace(string) (bot.Workspace, error) { return f.ws, nil }
func (f *fakeWorkspaceStore) GetWorkspace(id string) (bot.Workspace, error) {
	if id != f.ws.ID {
		return bot.Workspace{}, errors.New("not found")
	}
	return f.ws, nil
}
func (f *fakeWorkspaceStore) UpdateWorkspace(ws bot.Workspace) (bot.Workspace, error) {
	f.updated = &ws
	f.ws = ws
	return ws, nil
}
func (f *fakeWorkspaceStore) ListWorkspaces() ([]bot.Workspace, error) {
	return []bot.Workspace{f.ws}, nil
}

func putWorkspace(f *fakeWorkspaceStore, body string) *httptest.ResponseRecorder {
	s := &Server{store: f, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	w := httptest.NewRecorder()
	s.updateWorkspace(w, reqWithParams(http.MethodPut, nil, "wsA", body))
	return w
}

// TestUpdateWorkspace_PauseResumeBounds: pause_resume_minutes is accepted only in
// [15, 10080]; out-of-range values get a 400 and the store write is never reached.
func TestUpdateWorkspace_PauseResumeBounds(t *testing.T) {
	cases := []struct {
		minutes    int
		wantStatus int
	}{
		{14, http.StatusBadRequest},
		{15, http.StatusOK},
		{10080, http.StatusOK},
		{10081, http.StatusBadRequest},
	}
	for _, c := range cases {
		f := newFakeWorkspaceStore()
		w := putWorkspace(f, `{"pause_resume_minutes":`+strconv.Itoa(c.minutes)+`}`)
		if w.Code != c.wantStatus {
			t.Errorf("minutes=%d: got %d, want %d (body: %s)", c.minutes, w.Code, c.wantStatus, w.Body)
			continue
		}
		if c.wantStatus == http.StatusBadRequest {
			if f.updated != nil {
				t.Errorf("minutes=%d: UpdateWorkspace was called on a rejected payload", c.minutes)
			}
			continue
		}
		if f.updated == nil || f.updated.PauseResumeMinutes != c.minutes {
			t.Errorf("minutes=%d: stored %+v, want PauseResumeMinutes=%d", c.minutes, f.updated, c.minutes)
		}
	}
}

// TestUpdateWorkspace_OmittedFieldsUnchanged: a partial payload updates only the
// fields it carries — omitting pause_resume_minutes must not reset it, and
// omitting name must not blank it.
func TestUpdateWorkspace_OmittedFieldsUnchanged(t *testing.T) {
	t.Run("name only keeps the pause window", func(t *testing.T) {
		f := newFakeWorkspaceStore()
		if w := putWorkspace(f, `{"name":"New Name"}`); w.Code != http.StatusOK {
			t.Fatalf("got %d, want 200 (body: %s)", w.Code, w.Body)
		}
		if f.ws.Name != "New Name" || f.ws.PauseResumeMinutes != 240 {
			t.Errorf("workspace = %+v, want name updated and PauseResumeMinutes still 240", f.ws)
		}
	})

	t.Run("pause window only keeps the name", func(t *testing.T) {
		f := newFakeWorkspaceStore()
		w := putWorkspace(f, `{"pause_resume_minutes":60}`)
		if w.Code != http.StatusOK {
			t.Fatalf("got %d, want 200 (body: %s)", w.Code, w.Body)
		}
		if f.ws.Name != "Acme" || f.ws.PauseResumeMinutes != 60 {
			t.Errorf("workspace = %+v, want PauseResumeMinutes=60 and name still Acme", f.ws)
		}
		// The response (same Workspace serialization GET /api/workspace uses)
		// carries the setting back to the frontend.
		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if got, ok := resp["pause_resume_minutes"].(float64); !ok || int(got) != 60 {
			t.Errorf("response pause_resume_minutes = %v, want 60", resp["pause_resume_minutes"])
		}
	})
}
