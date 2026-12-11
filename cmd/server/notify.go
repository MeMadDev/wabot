package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/config"
	"github.com/memaddev/wabot/internal/notify"
	"github.com/memaddev/wabot/internal/safego"
)

// Owner push notifications (docs/plans/MOBILE_APP_PLAN.md §3.2). internal/bot
// cannot import internal/notify (notify's tests import bot), so the reply-path
// hook is wired here: a ConvoLog decorator for Flag / RecordInbound and an
// Alerter for "bot stopped". Both only enqueue (never block, never fail a reply).

// openNotifications returns the settings/devices store (whenever Postgres is
// on) and the notifier (nil = dormant, see buildNotifier).
func openNotifications(cfg config.Config, pg *bot.PostgresStore, reg *bot.Registry, log *slog.Logger) (*notify.Notifier, *notify.PGStore) {
	if pg == nil {
		log.Info("owner notifications", "enabled", false, "reason", "no database")
		return nil, nil
	}
	st := notify.NewPGStore(pg.Pool())
	return buildNotifier(cfg, st, notifyResolver{reg: reg, pg: pg}, log), st
}

// buildNotifier is on by default and dormant until the three VAPID values are
// set (INFO). NOTIFY_ENABLED=off is the kill switch (INFO). Values that are set
// but do not parse are an operator mistake: one ERROR line, never the values.
func buildNotifier(cfg config.Config, st notify.Store, res notify.Resolver, log *slog.Logger) *notify.Notifier {
	if !cfg.NotifyEnabled {
		log.Info("owner notifications", "enabled", false, "reason", "NOTIFY_ENABLED=off")
		return nil
	}
	if cfg.VAPIDPublicKey == "" && cfg.VAPIDPrivateKey == "" && cfg.VAPIDSubject == "" {
		log.Info("owner notifications", "enabled", false, "reason", "VAPID keys not set")
		return nil
	}
	n, err := notify.New(notify.Config{
		Enabled:         true,
		VAPIDPublicKey:  cfg.VAPIDPublicKey,
		VAPIDPrivateKey: cfg.VAPIDPrivateKey,
		VAPIDSubject:    cfg.VAPIDSubject,
	}, st, res, log)
	if err != nil {
		log.Error("owner notifications OFF: VAPID_PUBLIC_KEY / VAPID_PRIVATE_KEY / VAPID_SUBJECT missing or invalid", "error", err)
		return nil
	}
	log.Info("owner notifications", "enabled", true)
	return n
}

// startNotifier runs the notifier's worker until ctx ends.
func startNotifier(ctx context.Context, n *notify.Notifier, log *slog.Logger) {
	if n == nil {
		return
	}
	safego.NewGroup(log, 1).Go("notify worker", func() { n.Run(ctx) })
}

// notifyResolver answers the notifier's two lookups: bot → workspace from the
// in-memory registry (it runs on the reply path), customer name from the spine.
type notifyResolver struct {
	reg *bot.Registry
	pg  *bot.PostgresStore
}

func (r notifyResolver) BotWorkspace(botID string) string {
	if b := r.reg.ByID(botID); b != nil {
		return b.WorkspaceID
	}
	return ""
}

func (r notifyResolver) CustomerName(_ context.Context, workspaceID, waID string) string {
	if notify.SourceFromPeer(waID) != notify.SourceWhatsApp {
		return ""
	}
	p, err := r.pg.GetProfileByPhone(workspaceID, waID)
	if err != nil {
		return ""
	}
	return p.Name
}

// notifyingConvos is the Postgres conversation log plus the notify hook. It
// embeds *bot.PostgresStore so every optional interface the processor asserts
// on its ConvoLog (CampaignAttributor, …) keeps working unchanged.
type notifyingConvos struct {
	*bot.PostgresStore
	n   *notify.Notifier
	log *slog.Logger
}

// Flag records the event, then hands it to the notifier. The owner's test chat
// never reaches here (Processor.TestReply does not call ConvoLog).
func (c notifyingConvos) Flag(botID, waID, kind, note, intent, campaignID string) {
	c.PostgresStore.Flag(botID, waID, kind, note, intent, campaignID)
	c.enqueue(notify.Event{BotID: botID, WaID: waID, Kind: kind, Intent: intent, Note: note,
		Source: notify.SourceFromPeer(waID)})
}

// RecordInbound records the message; a new one is offered to the notifier as
// "every message" (dropped in memory unless the owner turned that on).
func (c notifyingConvos) RecordInbound(botID, waID, body, waMessageID, channel, campaignID string) bool {
	isNew := c.PostgresStore.RecordInbound(botID, waID, body, waMessageID, channel, campaignID)
	if isNew {
		c.enqueue(notify.Event{Key: notify.EventEveryMessage, BotID: botID, WaID: waID, Text: body,
			Source: notify.SourceFromPeer(waID)})
	}
	return isNew
}

// enqueue never lets the notify hook break a reply, not even with a panic.
func (c notifyingConvos) enqueue(e notify.Event) {
	defer safego.Recover(c.log, "notify enqueue")
	c.n.Enqueue(e)
}

// botStoppedAlerter turns the processor's plan-gate verdict into a bot_stopped
// event (deduped to one per workspace per IST day by the notifications table).
type botStoppedAlerter struct {
	n   *notify.Notifier
	log *slog.Logger
}

func (a botStoppedAlerter) BotStopped(botID, workspaceID string, reason error) {
	defer safego.Recover(a.log, "notify bot stopped")
	stop := notify.StopNotLive
	if errors.Is(reason, bot.ErrMessageLimitReached) {
		stop = notify.StopLimitReached
	}
	a.n.Enqueue(notify.Event{Key: notify.EventBotStopped, BotID: botID, WorkspaceID: workspaceID,
		StopReason: stop, Source: notify.SourceWhatsApp})
}

var (
	_ bot.ConvoLog           = notifyingConvos{}
	_ bot.CampaignAttributor = notifyingConvos{}
	_ bot.Alerter            = botStoppedAlerter{}
)
