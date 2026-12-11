package bot

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrNumberUnavailable: the WhatsApp number is bound to another bot. The
// message is deliberately generic: it must not tell a caller whose number it is
// (or that it is bound at all) beyond "not here".
var ErrNumberUnavailable = errors.New("this number can't be connected here; contact support")

// botsNumberIndex is the global one-number-one-bot unique index (0001).
const botsNumberIndex = "bots_phone_number_id_uniq"

// numberTaken maps a violation of botsNumberIndex to ErrNumberUnavailable and
// passes any other error (another constraint included) through unchanged.
func numberTaken(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == botsNumberIndex {
		return ErrNumberUnavailable
	}
	return err
}

// botInsertSQL inserts one bot row ($1..$12, see writeBot); the caller appends
// its ON CONFLICT clause.
const botInsertSQL = `insert into bots (id,name,phone_number_id,model,disabled,system_prompt,templates,access_token,public_enabled,whatsapp_number,workspace_id,vertical)
		 values ($1,$2,nullif($3,''),$4,$5,$6,$7,nullif($8,''),$9,nullif($10,''),$11,$12)`

// CreateInWorkspace inserts a NEW bot and never touches an existing row: an id
// already taken (by anyone) writes nothing and returns ErrBotIDTaken. The
// create path uses it so two concurrent creates that derived the same id from
// the same name cannot both "succeed" on one row (SaveInWorkspace would update).
func (s *PostgresStore) CreateInWorkspace(cfg BotConfig, wsID string) (BotConfig, error) {
	return s.writeBot(cfg, wsID, ` on conflict (id) do nothing`)
}

// writeBot validates cfg and runs botInsertSQL + onConflict. No row written =
// ErrBotIDTaken (never a silent success); a number bound to another bot =
// ErrNumberUnavailable.
func (s *PostgresStore) writeBot(cfg BotConfig, wsID, onConflict string) (BotConfig, error) {
	if err := validateConfig(&cfg); err != nil {
		return BotConfig{}, err
	}
	tpl, err := json.Marshal(cfg.Templates)
	if err != nil {
		return BotConfig{}, err
	}
	var encToken string
	if cfg.AccessToken != "" {
		encToken, err = encryptSecret(cfg.AccessToken)
		if err != nil {
			return BotConfig{}, err
		}
	}
	tag, err := s.pool.Exec(context.Background(), botInsertSQL+onConflict,
		cfg.ID, cfg.Name, cfg.PhoneNumberID, cfg.Model, cfg.Disabled, cfg.SystemPrompt, tpl, encToken, cfg.PublicEnabled, cfg.WhatsAppNumber, wsID, cfg.Vertical)
	if err != nil {
		return BotConfig{}, numberTaken(err)
	}
	if tag.RowsAffected() == 0 {
		return BotConfig{}, ErrBotIDTaken
	}
	if cfg.AccessToken != "" {
		cfg.WhatsAppConnected = true
	}
	cfg.AccessToken = ""
	return cfg, nil
}

// ConnectBotNumber binds phoneNumberID to one existing bot of the workspace and
// mode (the Embedded Signup path) and turns it on (an admin pause is left as is),
// so an owner's edit saved while a connect was in flight is kept. A per-bot
// token pasted for the old number is cleared: an ES-connected bot sends on the
// global System-User token (Processor.botToken "" fallback), and a stale token
// would be used for the new number. ErrNotFound when no such bot (deleted,
// other workspace or mode); ErrNumberUnavailable when another bot holds the
// number; ErrAdminPaused when an admin-paused bot would change number.
func (s *PostgresStore) ConnectBotNumber(wsID, vertical, botID, phoneNumberID string) error {
	tag, err := s.pool.Exec(context.Background(), `
		update bots set phone_number_id = $4, disabled = disabled and admin_paused, access_token = null
		 where id = $3 and workspace_id = $1 and vertical = $2
		   and not (admin_paused and phone_number_id is distinct from $4)`,
		wsID, vertical, botID, phoneNumberID)
	if err != nil {
		return numberTaken(err)
	}
	if tag.RowsAffected() == 0 {
		if paused, err := s.pausedNumberChange(botID, wsID, vertical, phoneNumberID); err != nil {
			return err
		} else if paused {
			return ErrAdminPaused
		}
		return ErrNotFound
	}
	return nil
}
