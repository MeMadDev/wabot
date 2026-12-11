package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/notify"
)

// adminNotifyRecent is how many of the owner's latest notifications the admin
// card lists (event and delivery outcome only: never the message text).
const adminNotifyRecent = 20

// adminNotifyRow is one notification as the operator sees it: no title, body,
// chat id or link (personal data stays with the owner).
type adminNotifyRow struct {
	Event            string     `json:"event"`
	CreatedAt        time.Time  `json:"created_at"`
	PushedAt         *time.Time `json:"pushed_at"`
	SuppressedReason string     `json:"suppressed_reason,omitempty"`
	ReadAt           *time.Time `json:"read_at"`
}

// adminNotifyView is GET /api/admin/workspaces/{wsID}/notifications.
type adminNotifyView struct {
	Enabled  bool                  `json:"enabled"` // false = NOTIFY_ENABLED off / VAPID keys missing
	Settings notify.Settings       `json:"settings"`
	Devices  []notify.Subscription `json:"devices"`
	Recent   []adminNotifyRow      `json:"recent"`
	Counts   map[string]int        `json:"recent_counts"` // per event, over Recent
	Unread   int                   `json:"unread"`
}

// adminNotifyWorkspace checks the store and the workspace in the URL and
// returns the workspace id, or answers and returns ok=false.
func (s *Server) adminNotifyWorkspace(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.notifyStore == nil {
		writeErr(w, http.StatusServiceUnavailable, errNotifyUnavailable)
		return "", false
	}
	ws := chi.URLParam(r, "wsID")
	if !s.adminWorkspaceFound(w, r, ws) {
		return "", false
	}
	return ws, true
}

func (s *Server) adminGetNotifications(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.adminNotifyWorkspace(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	owner, err := s.notifyStore.WorkspaceOwner(ctx, ws)
	if err != nil {
		s.notifyErr(w, "couldn't load the workspace owner", err)
		return
	}
	view := adminNotifyView{Enabled: s.notifier != nil, Recent: []adminNotifyRow{}, Counts: map[string]int{}}
	if view.Settings, err = s.notifyStore.GetSettings(ctx, owner); err != nil {
		s.notifyErr(w, "couldn't load notification settings", err)
		return
	}
	if view.Devices, err = s.notifyStore.ListSubscriptions(ctx, ws); err != nil {
		s.notifyErr(w, "couldn't load notification devices", err)
		return
	}
	if view.Devices == nil {
		view.Devices = []notify.Subscription{}
	}
	rows, err := s.notifyStore.ListNotifications(ctx, ws, owner, adminNotifyRecent)
	if err != nil {
		s.notifyErr(w, "couldn't load notifications", err)
		return
	}
	for _, n := range rows {
		view.Recent = append(view.Recent, adminNotifyRow{Event: n.Event, CreatedAt: n.CreatedAt,
			PushedAt: n.PushedAt, SuppressedReason: n.SuppressedReason, ReadAt: n.ReadAt})
		view.Counts[n.Event]++
	}
	if view.Unread, err = s.notifyStore.UnreadCount(ctx, ws, owner); err != nil {
		s.notifyErr(w, "couldn't load notifications", err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// adminDeleteNotificationDevices is "Remove all devices" (a lost phone).
func (s *Server) adminDeleteNotificationDevices(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.adminNotifyWorkspace(w, r)
	if !ok {
		return
	}
	n, err := s.notifyStore.DeleteAllSubscriptions(r.Context(), ws)
	if err != nil {
		s.notifyErr(w, "couldn't remove the notification devices", err)
		return
	}
	s.log.Info("admin removed notification devices", "workspace", ws, "removed", n, "admin", emailFromCtx(r.Context()))
	writeJSON(w, http.StatusOK, map[string]int64{"removed": n})
}

// adminSendTestNotification sends the test ping to the workspace owner's
// devices; every attempt is audit-logged with the admin's email.
func (s *Server) adminSendTestNotification(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.adminNotifyWorkspace(w, r)
	if !ok {
		return
	}
	s.log.Info("admin sent test notification", "workspace", ws, "admin", emailFromCtx(r.Context()))
	s.sendTest(w, r, ws)
}
