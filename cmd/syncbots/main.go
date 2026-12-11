// Command syncbots copies the prompt and templates of named file-based bot
// configs (bots/<id>/) into ONE workspace's bots in Postgres. Bot config lives in
// Postgres; the files are seeds. Use this only to seed or refresh a test
// workspace's unbound bot from a file.
//
//	DATABASE_URL=... go run ./cmd/syncbots -workspace <uuid> -bots demo,barber [-vertical pet_shop] [-dry-run]
//
// Guards (each a hard refusal, never a warning):
//   - Meera (smartseller-assistant) and any self-serve bot are never touched:
//     their config is edited by targeted DB updates only (CLAUDE.md).
//   - A bot bound to a WhatsApp number (phone_number_id set) is live: refused.
//   - The tool never binds a number or writes a token: phone_number_id,
//     access_token and whatsapp_number from the file are ignored.
//   - Only the bots named with -bots are touched; there is no "all".
//   - An existing bot keeps everything but its prompt and templates (name,
//     disabled, public_enabled, mode stay as the owner set them).
//   - A new bot is created in -workspace and -vertical (bots.workspace_id is NOT
//     NULL since 0011, the mode is for life since 0062), and only when that mode
//     has no other (non-self-serve) bot yet: this tool seeds only an empty mode.
//   - It never runs migrations: the server applies them on boot.
//
// A running server caches bots: reload it (or redeploy) to pick up the change.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/ids"
)

// meeraBotID is SmartSeller's own sales bot. Never synced from files.
const meeraBotID = "smartseller-assistant"

// botStore is the slice of bot.PostgresStore this tool uses.
type botStore interface {
	ListByWorkspace(wsID, vertical string) ([]bot.BotConfig, error)
	SaveInWorkspace(cfg bot.BotConfig, wsID string) (bot.BotConfig, error)
}

// fileSource reads one file-based bot config.
type fileSource interface {
	Get(id string) (bot.BotConfig, error)
}

type options struct {
	workspace string
	vertical  string
	ids       []string
	dryRun    bool
}

func parseOptions(args []string) (options, error) {
	fs := flag.NewFlagSet("syncbots", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ws := fs.String("workspace", "", "workspace uuid the bots belong to (required)")
	vertical := fs.String("vertical", "", `the bots' mode: "" = Products, "pet_shop" = Pets`)
	botList := fs.String("bots", "", "comma-separated bot ids under BOTS_DIR (required)")
	dry := fs.Bool("dry-run", false, "print what would change, write nothing")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	o := options{workspace: strings.TrimSpace(*ws), vertical: strings.TrimSpace(*vertical), dryRun: *dry}
	if !ids.ValidUUID(o.workspace) {
		return options{}, errors.New("-workspace <uuid> is required")
	}
	if !bot.IsKnownVertical(o.vertical) {
		return options{}, fmt.Errorf("-vertical %q is not a known mode", o.vertical)
	}
	for _, id := range strings.Split(*botList, ",") {
		if id = strings.TrimSpace(id); id != "" {
			o.ids = append(o.ids, id)
		}
	}
	if len(o.ids) == 0 {
		return options{}, errors.New("-bots id[,id...] is required (there is no sync-all)")
	}
	return o, nil
}

// syncOne copies one file bot into the workspace's mode, or refuses. It returns
// a one-line description of what it did (or would do, on a dry run).
func syncOne(pg botStore, files fileSource, o options, id string) (string, error) {
	if id == meeraBotID {
		return "", fmt.Errorf("%s is Meera: edit it with a targeted DB update, never syncbots", id)
	}
	file, err := files.Get(id)
	if err != nil {
		return "", fmt.Errorf("read file bot: %w", err)
	}
	if file.SelfServe {
		return "", errors.New("self-serve bots are never synced from files")
	}
	inMode, err := pg.ListByWorkspace(o.workspace, o.vertical)
	if err != nil {
		return "", err
	}
	var existing *bot.BotConfig
	var other []string
	for i, b := range inMode {
		switch {
		case b.ID == id:
			existing = &inMode[i]
		case !b.SelfServe:
			other = append(other, b.ID)
		}
	}

	var cfg bot.BotConfig
	var action string
	if existing != nil {
		if existing.SelfServe {
			return "", errors.New("self-serve bots are never synced from files")
		}
		if existing.PhoneNumberID != "" {
			return "", fmt.Errorf("bound to WhatsApp number %s: a bound bot is live, refused", existing.PhoneNumberID)
		}
		cfg = *existing // keep name, flags, mode, display number as the owner set them
		cfg.SystemPrompt, cfg.Templates = file.SystemPrompt, file.Templates
		action = fmt.Sprintf("update prompt + %d templates", len(cfg.Templates))
	} else {
		if len(other) > 0 {
			return "", fmt.Errorf("this mode already has bot %s (this tool seeds only an empty mode): refused", strings.Join(other, ","))
		}
		cfg = file
		cfg.Vertical = o.vertical
		cfg.PublicEnabled = false
		action = fmt.Sprintf("create (mode %q, %d templates)", o.vertical, len(cfg.Templates))
	}
	// Never bind a number or write a token from a file.
	cfg.PhoneNumberID, cfg.AccessToken = "", ""
	if existing == nil {
		cfg.WhatsAppNumber = ""
	}
	if o.dryRun {
		return "dry-run: would " + action, nil
	}
	if _, err := pg.SaveInWorkspace(cfg, o.workspace); err != nil {
		if errors.Is(err, bot.ErrBotIDTaken) {
			return "", fmt.Errorf("id %s belongs to another workspace or mode: refused", id)
		}
		return "", err
	}
	return action, nil
}

// run syncs every named bot and returns how many failed.
func run(pg botStore, files fileSource, o options, logf func(string, ...any)) int {
	failed := 0
	for _, id := range o.ids {
		msg, err := syncOne(pg, files, o, id)
		if err != nil {
			logf("REFUSED %s: %v", id, err)
			failed++
			continue
		}
		logf("%s: %s", id, msg)
	}
	return failed
}

func main() {
	o, err := parseOptions(os.Args[1:])
	if err != nil {
		log.Fatalf("syncbots: %v\nusage: DATABASE_URL=... go run ./cmd/syncbots -workspace <uuid> -bots id[,id] [-vertical pet_shop] [-dry-run]", err)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is required")
	}
	dir := os.Getenv("BOTS_DIR")
	if dir == "" {
		dir = "bots"
	}
	pg, err := bot.NewPostgresStore(context.Background(), url)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pg.Close()
	if n := run(pg, bot.NewFileStore(dir), o, log.Printf); n > 0 {
		pg.Close()
		log.Fatalf("%d bot(s) refused or failed", n)
	}
}
