package httpapi

import (
	"context"
	"errors"
	"log/slog"

	"github.com/memaddev/wabot/internal/safego"
)

// defaultInboundConcurrency caps how many inbound webhook messages (WhatsApp +
// Instagram) are processed at once. Each one may make an LLM call and several DB
// queries, so a burst queues here instead of exhausting the DB pool or tripping
// the LLM provider's rate limit. Override with INBOUND_CONCURRENCY.
const defaultInboundConcurrency = 16

// initTasks lazily builds the task groups. Lazy (not in NewServer) because many
// tests construct Server as a struct literal; sync.Once keeps concurrent webhook
// requests from racing the first initialisation.
func (s *Server) initTasks() {
	s.tasksOnce.Do(func() {
		log := s.log
		if log == nil {
			log = slog.Default()
		}
		limit := s.inboundLimit
		if limit <= 0 {
			limit = defaultInboundConcurrency
		}
		s.inbound = safego.NewGroup(log, limit)
		s.bg = safego.NewGroup(log, 0)
	})
}

// SetInboundConcurrency sets the inbound-message concurrency cap. Call before the
// server starts handling requests; n <= 0 keeps the default.
func (s *Server) SetInboundConcurrency(n int) { s.inboundLimit = n }

// goInbound processes one inbound webhook message off the request goroutine:
// panic-safe, concurrency-capped, and drained on shutdown.
func (s *Server) goInbound(name string, fn func()) {
	s.initTasks()
	s.inbound.Go(name, fn)
}

// goBackground runs detached follow-up work (customer notifications, broadcasts,
// courier status) panic-safe and drained on shutdown. Not concurrency-capped:
// these are already bounded by their callers (one per order/campaign action).
func (s *Server) goBackground(name string, fn func()) {
	s.initTasks()
	s.bg.Go(name, fn)
}

// Drain waits for in-flight inbound and background tasks to finish, or for ctx
// to expire. Called after http.Server.Shutdown has stopped new requests, so a
// redeploy doesn't cut a customer's reply or an order update off mid-send.
// A broadcast still running at the deadline is abandoned; boot-time
// ReconcileStuckCampaigns marks it partial so the owner can Resume it.
func (s *Server) Drain(ctx context.Context) error {
	s.initTasks()
	return errors.Join(s.inbound.Wait(ctx), s.bg.Wait(ctx))
}
