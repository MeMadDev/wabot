package bot

import (
	"sync"
	"time"
)

// VerticalSource reads a workspace (PostgresStore.GetWorkspace) so the reply
// prompt can carry its vertical's rules.
type VerticalSource interface {
	GetWorkspace(id string) (Workspace, error)
}

// verticalCacheTTL bounds how long a pet-mode switch takes to reach the bot's
// replies, and keeps the reply path at one workspace read per workspace per
// minute instead of one per message.
const verticalCacheTTL = time.Minute

// verticalRetryAfter is how long a failed lookup's answer (the last known
// vertical) is reused, so a database outage costs one read and one error log
// per workspace per interval rather than per message.
const verticalRetryAfter = 10 * time.Second

type verticalEntry struct {
	vertical string
	until    time.Time // reuse the entry until then
}

type verticalCache struct {
	mu   sync.Mutex
	src  VerticalSource
	byWS map[string]verticalEntry
}

// SetVerticalSource attaches the workspace reader. nil (file mode) means no
// vertical rules: every bot gets the generic reply rules.
func (p *Processor) SetVerticalSource(src VerticalSource) {
	p.verticals.mu.Lock()
	p.verticals.src = src
	p.verticals.byWS = nil
	p.verticals.mu.Unlock()
}

// verticalFor returns the vertical of the bot's workspace ("" = generic). A
// self-serve bot never has vertical rules, so it is not looked up. A failed
// read keeps the last known value for verticalRetryAfter: a database blip must
// neither drop a pet shop's safety rule nor block a reply.
func (p *Processor) verticalFor(b *Bot) string {
	if b == nil || b.SelfServe || b.WorkspaceID == "" {
		return VerticalNone
	}
	c := &p.verticals
	c.mu.Lock()
	src, e := c.src, c.byWS[b.WorkspaceID]
	c.mu.Unlock()
	if src == nil {
		return VerticalNone
	}
	if time.Now().Before(e.until) {
		return e.vertical
	}
	// Read outside the lock: a slow database must not queue every tenant's reply.
	ws, err := src.GetWorkspace(b.WorkspaceID)
	next := verticalEntry{vertical: ws.Vertical, until: time.Now().Add(verticalCacheTTL)}
	if err != nil {
		p.log.Error("workspace vertical lookup failed, using last known", "workspace", b.WorkspaceID, "error", err)
		next = verticalEntry{vertical: e.vertical, until: time.Now().Add(verticalRetryAfter)}
	}
	c.mu.Lock()
	if c.byWS == nil {
		c.byWS = map[string]verticalEntry{}
	}
	c.byWS[b.WorkspaceID] = next
	c.mu.Unlock()
	return next.vertical
}
