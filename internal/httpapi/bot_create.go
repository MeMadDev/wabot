package httpapi

import (
	"errors"
	"net/http"

	"github.com/memaddev/wabot/internal/bot"
)

// codeBotExists: a create raced another create of the same bot name in the
// same workspace (a double submit, two tabs); the first one made the bot.
const codeBotExists = "bot_exists"

var errBotDuplicate = errors.New("a bot with this name was just created in your workspace — refresh to see it")

// botIDRetries bounds how often a create re-derives its id after losing an id
// race to ANOTHER workspace (each retry re-reads the free slug).
const botIDRetries = 3

// botCreator is the insert-only create (PostgresStore). Without it the create
// falls back to SaveInWorkspace (file store: single process, dev only).
type botCreator interface {
	CreateInWorkspace(cfg bot.BotConfig, wsID string) (bot.BotConfig, error)
}

// createBotInWorkspace inserts a new bot whose id was derived from its name.
// Losing the id to a concurrent create in this workspace is errBotDuplicate
// (409); losing it to another workspace re-derives the id and retries.
func (s *Server) createBotInWorkspace(cfg bot.BotConfig, wsID string) (bot.BotConfig, error) {
	c, ok := s.store.(botCreator)
	if !ok {
		return s.store.SaveInWorkspace(cfg, wsID)
	}
	for attempt := 0; ; attempt++ {
		saved, err := c.CreateInWorkspace(cfg, wsID)
		if !errors.Is(err, bot.ErrBotIDTaken) {
			return saved, err
		}
		if _, gerr := s.store.GetInWorkspace(cfg.ID, wsID); gerr == nil {
			return bot.BotConfig{}, errBotDuplicate
		}
		if attempt == botIDRetries {
			return bot.BotConfig{}, err
		}
		cfg.ID = s.uniqueBotID(cfg.Name)
	}
}

// writeBotExists answers errBotDuplicate with 409 bot_exists; ok=false for any
// other error.
func writeBotExists(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, errBotDuplicate) {
		return false
	}
	writeJSON(w, http.StatusConflict, map[string]string{"error": errBotDuplicate.Error(), "code": codeBotExists})
	return true
}
