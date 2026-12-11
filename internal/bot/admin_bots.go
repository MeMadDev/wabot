package bot

import (
	"context"
	"errors"
	"io/fs"

	"github.com/jackc/pgx/v5"
)

// MeeraBotID is SmartSeller's own assistant (Meera), live on WhatsApp.
const MeeraBotID = "smartseller-assistant"

// ErrPauseRefused: the admin pause never applies to Meera.
var ErrPauseRefused = errors.New("Meera (smartseller-assistant) is SmartSeller's own assistant and cannot be paused from the admin panel")

// ErrAdminPaused: an owner tried to delete a bot a platform admin paused.
// Deleting it would free its number for a new, unpaused bot.
var ErrAdminPaused = errors.New("Paused by SmartSeller: contact support")

// keepPausedNumberSQL is an upsert's DO UPDATE guard: an admin-paused bot's
// phone_number_id can't change (cleared included), or the number would be free
// for a new, unpaused bot. A refused row writes nothing (0 rows affected).
const keepPausedNumberSQL = `not (bots.admin_paused and excluded.phone_number_id is distinct from bots.phone_number_id)`

// pausedNumberChange reports whether botID, as the caller may see it (workspace
// wsID, mode vertical), is admin-paused with a number other than
// phoneNumberID ("" = none). It explains a 0-row write; the write itself was
// already refused atomically in SQL.
func (s *PostgresStore) pausedNumberChange(botID, wsID, vertical, phoneNumberID string) (bool, error) {
	var paused bool
	err := s.pool.QueryRow(context.Background(), `
		select exists (select 1 from bots
		 where id = $1 and (workspace_id is null or workspace_id = $2) and vertical = $3
		   and admin_paused and phone_number_id is distinct from nullif($4, ''))`,
		botID, wsID, vertical, phoneNumberID).Scan(&paused)
	return paused, err
}

// deleteBotUnlessPaused deletes the bots matching where (args bind its $n)
// unless one is admin-paused, which returns ErrAdminPaused and deletes nothing.
// A where that matches no row is not an error. Owner deletes only: the admin
// workspace reset and orphan cleanup delete bots with their own SQL.
func (s *PostgresStore) deleteBotUnlessPaused(where string, args ...any) error {
	ctx := context.Background()
	tag, err := s.pool.Exec(ctx, `delete from bots where `+where+` and not admin_paused`, args...)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	var paused bool
	if err := s.pool.QueryRow(ctx,
		`select exists (select 1 from bots where `+where+` and admin_paused)`, args...).Scan(&paused); err != nil {
		return err
	}
	if paused {
		return ErrAdminPaused
	}
	return nil
}

// checkAdminPause validates an admin pause/resume request before any write.
func checkAdminPause(id string, disabled bool) error {
	if !validID.MatchString(id) {
		return ErrNotFound
	}
	if disabled && id == MeeraBotID {
		return ErrPauseRefused
	}
	return nil
}

// SetBotDisabled pauses (true) or resumes (false) any bot, whatever its
// workspace, and returns it. Writes admin_paused only: the owner's own on/off
// (disabled) is never touched, so a resume restores the owner's choice. ErrNotFound for
// an unknown or malformed id; ErrPauseRefused for pausing Meera. The caller
// reloads the Registry.
func (s *PostgresStore) SetBotDisabled(ctx context.Context, id string, disabled bool) (BotConfig, error) {
	if err := checkAdminPause(id, disabled); err != nil {
		return BotConfig{}, err
	}
	cfg, err := scanBot(s.pool.QueryRow(ctx,
		`update bots set admin_paused = $2 where id = $1 returning `+botColumns, id, disabled))
	if errors.Is(err, pgx.ErrNoRows) {
		return BotConfig{}, ErrNotFound
	}
	return cfg, err
}

// SetBotDisabled is the file-mode (local dev) equivalent.
func (s *FileStore) SetBotDisabled(_ context.Context, id string, disabled bool) (BotConfig, error) {
	if err := checkAdminPause(id, disabled); err != nil {
		return BotConfig{}, err
	}
	cfg, err := s.Get(id)
	if errors.Is(err, fs.ErrNotExist) {
		return BotConfig{}, ErrNotFound
	}
	if err != nil {
		return BotConfig{}, err
	}
	cfg.AdminPaused = disabled
	return s.Save(cfg)
}
