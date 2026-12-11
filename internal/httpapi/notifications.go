package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/notify"
	"github.com/memaddev/wabot/internal/notify/webpush"
)

// Owner push notifications (docs/plans/MOBILE_APP_PLAN.md §3, §6). The caller is
// always the workspace owner (requireWorkspace resolves the workspace from the
// signed-in user), so user and workspace both come from the context, never the body.

const (
	maxNotifyBody     = 8 << 10 // a PushSubscription JSON is ~500 bytes
	defaultNotifyList = 30
	testPingsPerMin   = 3
	devicesPerMin     = 5
)

var (
	errNotifyUnavailable = errorString("notifications require Postgres — set DATABASE_URL")
	errBadMarkRead       = errorString("ids must be a list of 1 to 100 notification ids")
)

// notifyTestRL bounds "Send a test notification" per workspace (owner and admin
// share it): each one is a real push to every device. notifyDeviceRL bounds
// device registrations per workspace (the store also caps devices per owner).
var (
	notifyTestRL   = newRateLimiter(testPingsPerMin, time.Minute)
	notifyDeviceRL = newRateLimiter(devicesPerMin, time.Minute)
)

// SetNotifications attaches owner push. st (the settings/devices/list store)
// exists whenever Postgres does; n is nil when notifications are switched off.
func (s *Server) SetNotifications(n *notify.Notifier, st *notify.PGStore) {
	s.notifier, s.notifyStore = n, st
}

func (s *Server) notificationRoutes(r chi.Router) {
	r.Get("/", s.listNotifications)
	r.Post("/read", s.markNotificationsRead)
	r.Get("/settings", s.getNotificationSettings)
	r.Put("/settings", s.putNotificationSettings)
	r.Post("/devices", s.addNotificationDevice)
	r.Delete("/devices", s.deleteAllNotificationDevices)
	r.Delete("/devices/{id}", s.deleteNotificationDevice)
	r.Post("/test", s.sendTestNotification)
}

// notifyCaller returns the caller's workspace and user, or answers and returns
// ok=false (no store: 503; no signed-in owner: 401).
func (s *Server) notifyCaller(w http.ResponseWriter, r *http.Request) (ws, user string, ok bool) {
	if s.notifyStore == nil {
		writeErr(w, http.StatusServiceUnavailable, errNotifyUnavailable)
		return "", "", false
	}
	ws, user = workspaceFromCtx(r.Context()), ownerFromCtx(r.Context())
	if ws == "" || user == "" {
		writeErr(w, http.StatusUnauthorized, errUnauthorized)
		return "", "", false
	}
	return ws, user, true
}

// notifyErr maps the notify package's typed errors to HTTP; anything else is a
// 500 whose cause is logged, never echoed.
func (s *Server) notifyErr(w http.ResponseWriter, msg string, err error) {
	switch {
	case errors.Is(err, notify.ErrNotFound):
		writeErr(w, http.StatusNotFound, errorString("not found"))
	case errors.Is(err, notify.ErrWorkspaceMismatch):
		writeErr(w, http.StatusForbidden, errorString("this belongs to another account"))
	case errors.Is(err, notify.ErrEndpointTaken):
		writeErr(w, http.StatusConflict, errorString("this phone is already receiving notifications for another account"))
	case errors.Is(err, notify.ErrInvalidSettings):
		writeErr(w, http.StatusBadRequest, errorString("invalid settings: preview must be full or name_only, quiet hours 0-1439 minutes"))
	case errors.Is(err, webpush.ErrEndpointNotAllowed), errors.Is(err, webpush.ErrBadKeys):
		writeErr(w, http.StatusBadRequest, errorString("this browser's push subscription is not supported"))
	case errors.Is(err, notify.ErrDisabled):
		writeErr(w, http.StatusServiceUnavailable, errorString("notifications are switched off platform-wide"))
	case errors.Is(err, notify.ErrNoDevice):
		writeErr(w, http.StatusUnprocessableEntity, errorString("no phone is set up for notifications yet"))
	case errors.Is(err, notify.ErrDevicesFailed):
		writeErr(w, http.StatusUnprocessableEntity, errorString("your phone stopped receiving notifications — turn them on again"))
	default:
		s.serverErr(w, msg, err)
	}
}

// notifySettingsView is GET /api/notifications/settings: everything the
// Settings → Notifications card shows.
type notifySettingsView struct {
	Enabled   bool                  `json:"enabled"`          // false = switched off platform-wide
	PublicKey string                `json:"vapid_public_key"` // "" when switched off
	Settings  notify.Settings       `json:"settings"`
	Devices   []notify.Subscription `json:"devices"`
}

func (s *Server) getNotificationSettings(w http.ResponseWriter, r *http.Request) {
	ws, user, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	st, err := s.notifyStore.GetSettings(r.Context(), user)
	if err != nil {
		s.notifyErr(w, "couldn't load notification settings", err)
		return
	}
	devices, err := s.notifyStore.ListSubscriptions(r.Context(), ws)
	if err != nil {
		s.notifyErr(w, "couldn't load notification devices", err)
		return
	}
	if devices == nil {
		devices = []notify.Subscription{}
	}
	writeJSON(w, http.StatusOK, notifySettingsView{Enabled: s.notifier != nil, PublicKey: s.notifier.PublicKey(),
		Settings: st, Devices: devices})
}

// notifySettingsPatch is PUT /api/notifications/settings. Absent fields keep
// their current value; {"reset": true} restores the defaults.
type notifySettingsPatch struct {
	Reset        bool    `json:"reset"`
	Waiting      *bool   `json:"waiting"`
	HotLead      *bool   `json:"hot_lead"`
	Order        *bool   `json:"order"`
	Complaint    *bool   `json:"complaint"`
	BotStopped   *bool   `json:"bot_stopped"`
	EveryMessage *bool   `json:"every_message"`
	Preview      *string `json:"preview"`
	QuietEnabled *bool   `json:"quiet_enabled"`
	QuietStart   *int    `json:"quiet_start"`
	QuietEnd     *int    `json:"quiet_end"`
}

func (p notifySettingsPatch) apply(st *notify.Settings) {
	setBool := func(dst *bool, v *bool) {
		if v != nil {
			*dst = *v
		}
	}
	setBool(&st.Waiting, p.Waiting)
	setBool(&st.HotLead, p.HotLead)
	setBool(&st.Order, p.Order)
	setBool(&st.Complaint, p.Complaint)
	setBool(&st.BotStopped, p.BotStopped)
	setBool(&st.EveryMessage, p.EveryMessage)
	setBool(&st.QuietEnabled, p.QuietEnabled)
	if p.Preview != nil {
		st.Preview = *p.Preview
	}
	if p.QuietStart != nil {
		st.QuietStart = *p.QuietStart
	}
	if p.QuietEnd != nil {
		st.QuietEnd = *p.QuietEnd
	}
}

func (s *Server) putNotificationSettings(w http.ResponseWriter, r *http.Request) {
	ws, user, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	var body notifySettingsPatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxNotifyBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errorString("invalid JSON"))
		return
	}
	ctx := r.Context()
	if body.Reset {
		if err := s.notifyStore.ResetSettings(ctx, ws, user); err != nil {
			s.notifyErr(w, "couldn't reset notification settings", err)
			return
		}
	} else {
		st, err := s.notifyStore.GetSettings(ctx, user)
		if err != nil {
			s.notifyErr(w, "couldn't load notification settings", err)
			return
		}
		body.apply(&st)
		st.UserID, st.WorkspaceID = user, ws
		if err := s.notifyStore.PutSettings(ctx, st); err != nil {
			s.notifyErr(w, "couldn't save notification settings", err)
			return
		}
	}
	s.notifier.InvalidateSettings(user)
	st, err := s.notifyStore.GetSettings(ctx, user)
	if err != nil {
		s.notifyErr(w, "couldn't load notification settings", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// addNotificationDevice registers this browser: the body is the browser's
// PushSubscription.toJSON() ({endpoint, keys: {p256dh, auth}}).
func (s *Server) addNotificationDevice(w http.ResponseWriter, r *http.Request) {
	ws, user, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	if !notifyDeviceRL.allow(ws) {
		writeErr(w, http.StatusTooManyRequests, errorString("too many devices registered, try again in a minute"))
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxNotifyBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errorString("invalid JSON"))
		return
	}
	sub, err := s.notifyStore.SaveSubscription(r.Context(), notify.Subscription{
		WorkspaceID: ws, UserID: user, Endpoint: strings.TrimSpace(body.Endpoint),
		P256dh: strings.TrimSpace(body.Keys.P256dh), Auth: strings.TrimSpace(body.Keys.Auth),
		DeviceLabel: deviceLabel(r.UserAgent()),
	})
	if err != nil {
		s.notifyErr(w, "couldn't save the notification device", err)
		return
	}
	s.log.Info("notify: device registered", "workspace", ws, "device", sub.ID, "label", sub.DeviceLabel)
	writeJSON(w, http.StatusCreated, sub)
}

func (s *Server) deleteNotificationDevice(w http.ResponseWriter, r *http.Request) {
	ws, _, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	if err := s.notifyStore.DeleteSubscription(r.Context(), ws, chi.URLParam(r, "id")); err != nil {
		s.notifyErr(w, "couldn't remove the notification device", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteAllNotificationDevices is DELETE /api/notifications/devices: the
// caller's own devices in this workspace (after a password reset).
func (s *Server) deleteAllNotificationDevices(w http.ResponseWriter, r *http.Request) {
	ws, user, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	n, err := s.notifyStore.DeleteOwnerSubscriptions(r.Context(), ws, user)
	if err != nil {
		s.notifyErr(w, "couldn't remove the notification devices", err)
		return
	}
	s.log.Info("notify: owner removed all devices", "workspace", ws, "removed", n)
	writeJSON(w, http.StatusOK, map[string]int64{"removed": n})
}

func (s *Server) sendTestNotification(w http.ResponseWriter, r *http.Request) {
	ws, _, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	s.sendTest(w, r, ws)
}

// sendTest is the owner's and the admin's "Send a test notification". A
// switched-off platform answers 503 before the rate limit is charged.
func (s *Server) sendTest(w http.ResponseWriter, r *http.Request, ws string) {
	if s.notifier == nil {
		s.notifyErr(w, "", notify.ErrDisabled)
		return
	}
	if !notifyTestRL.allow(ws) {
		writeErr(w, http.StatusTooManyRequests, errorString("too many test notifications, try again in a minute"))
		return
	}
	sent, err := s.notifier.SendTest(r.Context(), ws)
	if err != nil {
		s.notifyErr(w, "couldn't send the test notification", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"sent": sent})
}

func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) {
	ws, user, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	limit := defaultNotifyList
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = v
	}
	rows, err := s.notifyStore.ListNotifications(r.Context(), ws, user, limit)
	if err != nil {
		s.notifyErr(w, "couldn't load notifications", err)
		return
	}
	unread, err := s.notifyStore.UnreadCount(r.Context(), ws, user)
	if err != nil {
		s.notifyErr(w, "couldn't load notifications", err)
		return
	}
	if rows == nil {
		rows = []notify.Notification{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": rows, "unread": unread})
}

// markReadBody is POST /api/notifications/read. No body, {} or ids omitted
// marks every unread row; ids marks only those (1..100 UUIDs).
type markReadBody struct {
	IDs *[]string `json:"ids"`
}

func (s *Server) markNotificationsRead(w http.ResponseWriter, r *http.Request) {
	ws, user, ok := s.notifyCaller(w, r)
	if !ok {
		return
	}
	var body markReadBody
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxNotifyBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, errBadMarkRead)
		return
	}
	var n int64
	var err error
	if body.IDs == nil {
		n, err = s.notifyStore.MarkAllRead(r.Context(), ws, user)
	} else {
		n, err = s.notifyStore.MarkRead(r.Context(), ws, user, *body.IDs)
	}
	if errors.Is(err, notify.ErrInvalidIDs) {
		writeErr(w, http.StatusBadRequest, errBadMarkRead)
		return
	}
	if err != nil {
		s.notifyErr(w, "couldn't mark notifications read", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"marked": n})
}

// deviceLabel names a device for the settings list ("Android · Chrome") from
// its user agent. Order matters: Edge and Samsung UAs also say Chrome, Chrome
// UAs also say Safari, and iPadOS reports itself as a Mac.
func deviceLabel(ua string) string {
	platform := ""
	switch {
	case strings.Contains(ua, "Android"):
		platform = "Android"
	case strings.Contains(ua, "iPhone"):
		platform = "iPhone"
	case strings.Contains(ua, "iPad"):
		platform = "iPad"
	case strings.Contains(ua, "Windows"):
		platform = "Windows"
	case strings.Contains(ua, "Mac OS X"):
		platform = "Mac"
	case strings.Contains(ua, "CrOS"):
		platform = "Chromebook"
	case strings.Contains(ua, "Linux"):
		platform = "Linux"
	}
	browser := ""
	switch {
	case strings.Contains(ua, "Edg/"), strings.Contains(ua, "EdgA/"):
		browser = "Edge"
	case strings.Contains(ua, "SamsungBrowser"):
		browser = "Samsung Internet"
	case strings.Contains(ua, "OPR/"):
		browser = "Opera"
	case strings.Contains(ua, "Firefox/"), strings.Contains(ua, "FxiOS"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/"), strings.Contains(ua, "CriOS"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	switch {
	case platform != "" && browser != "":
		return platform + " · " + browser
	case platform != "":
		return platform
	case browser != "":
		return browser
	}
	return "Browser"
}
