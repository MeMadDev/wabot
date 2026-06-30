// Command ticket is the write path for the dev-flow / agent-ticketing board
// (development DEV-001). The HTTP API is read-only by design (monitor, not editor) —
// every mutation (new development, new ticket, status move, comment) happens here.
//
// Run locally with .env sourced so DATABASE_URL is set:
//
//	go run ./cmd/ticket dev new   --slug <slug> --title <title> [--desc <text>]
//	go run ./cmd/ticket new       --dev <slug> --from <agent> --to <agent> --title <title> \
//	                              [--detail <text>] [--stage scope|build|review] \
//	                              [--depends <ticket-id>] [--order <n>]
//	go run ./cmd/ticket move      --id <ticket-id> --status <status>
//	go run ./cmd/ticket reassign  --id <ticket-id> --dev <target-slug>
//	go run ./cmd/ticket comment   --id <ticket-id> --from <agent> --body <text>
//	go run ./cmd/ticket list      --dev <slug>
//
// `dev new`, `new`, and `comment` print the created id to stdout (the orchestrator
// needs ids to move/comment). `list` prints id / stage / from→to / title / status.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/memaddev/wabot/internal/devflow"
)

// dashFlowURL is printed after creating a development as a convenience pointer to the
// admin flow view.
const dashFlowURL = "https://app.smartseller.in/admin/dev-flow"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fatal("DATABASE_URL is required (source your .env first)")
	}

	ctx := context.Background()
	store, err := devflow.NewPostgresStore(ctx, url)
	if err != nil {
		fatal("connect postgres: %v", err)
	}
	defer store.Close()

	// `dev new` is a two-word command; everything else is single-word.
	cmd := os.Args[1]
	args := os.Args[2:]
	if cmd == "dev" {
		if len(args) < 1 || args[0] != "new" {
			fatal("usage: ticket dev new --slug <slug> --title <title> [--desc <text>]")
		}
		cmdDevNew(ctx, store, args[1:])
		return
	}

	switch cmd {
	case "new":
		cmdNew(ctx, store, args)
	case "move":
		cmdMove(ctx, store, args)
	case "reassign":
		cmdReassign(ctx, store, args)
	case "comment":
		cmdComment(ctx, store, args)
	case "list":
		cmdList(ctx, store, args)
	case "-h", "--help", "help":
		usage()
	default:
		fatal("unknown command %q\n\nrun `ticket help` for usage", cmd)
	}
}

func cmdDevNew(ctx context.Context, store devflow.Store, args []string) {
	fs := flag.NewFlagSet("dev new", flag.ExitOnError)
	slug := fs.String("slug", "", "short CLI handle, e.g. 'instagram' (required, unique)")
	title := fs.String("title", "", "development title (required)")
	desc := fs.String("desc", "", "optional description")
	_ = fs.Parse(args)

	if *slug == "" || *title == "" {
		fatal("dev new: --slug and --title are required")
	}
	dev, err := store.CreateDevelopment(ctx, *slug, *title, *desc)
	if err != nil {
		fatal("%v", err)
	}
	fmt.Println(dev.ID)
	fmt.Printf("%s/%s\n", dashFlowURL, dev.ID)
}

func cmdNew(ctx context.Context, store devflow.Store, args []string) {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	dev := fs.String("dev", "", "development slug (required)")
	from := fs.String("from", "", "from agent (required)")
	to := fs.String("to", "", "to agent (required)")
	title := fs.String("title", "", "ticket title (required)")
	detail := fs.String("detail", "", "optional detail/body")
	stage := fs.String("stage", devflow.StageBuild, "stage: scope|build|review")
	depends := fs.String("depends", "", "optional ticket-id this depends on")
	order := fs.Int("order", 0, "optional sort order within the stage")
	_ = fs.Parse(args)

	if *dev == "" || *from == "" || *to == "" || *title == "" {
		fatal("new: --dev, --from, --to and --title are required")
	}
	mustAgent(*from)
	mustAgent(*to)
	if err := devflow.CheckStage(*stage); err != nil {
		fatal("%v", err)
	}

	d, err := store.DevelopmentBySlug(ctx, *dev)
	if err != nil {
		fatal("development %q: %v", *dev, err)
	}
	t, err := store.CreateTicket(ctx, devflow.Ticket{
		DevelopmentID: d.ID,
		FromAgent:     *from,
		ToAgent:       *to,
		Title:         *title,
		Detail:        *detail,
		Status:        devflow.StatusOpen,
		Stage:         *stage,
		SortOrder:     *order,
		DependsOn:     *depends,
	})
	if err != nil {
		if errors.Is(err, devflow.ErrDependsNotFound) {
			fatal("depends-on ticket %s not found", *depends)
		}
		fatal("%v", err)
	}
	fmt.Println(t.ID)
}

func cmdMove(ctx context.Context, store devflow.Store, args []string) {
	fs := flag.NewFlagSet("move", flag.ExitOnError)
	id := fs.String("id", "", "ticket id (required)")
	status := fs.String("status", "", "new status: open|in_progress|in_review|done|blocked (required)")
	_ = fs.Parse(args)

	if *id == "" || *status == "" {
		fatal("move: --id and --status are required")
	}
	if err := devflow.CheckStatus(*status); err != nil {
		fatal("%v", err)
	}
	if err := store.UpdateTicketStatus(ctx, *id, *status); err != nil {
		fatal("%v", err)
	}
	fmt.Printf("moved %s -> %s\n", *id, *status)
}

func cmdReassign(ctx context.Context, store devflow.Store, args []string) {
	fs := flag.NewFlagSet("reassign", flag.ExitOnError)
	id := fs.String("id", "", "ticket id (required)")
	dev := fs.String("dev", "", "target development slug (required)")
	_ = fs.Parse(args)

	if *id == "" || *dev == "" {
		fatal("reassign: --id and --dev are required")
	}
	if err := store.ReassignTicket(ctx, *id, *dev); err != nil {
		fatal("%v", err)
	}
	fmt.Printf("reassigned %s -> %s\n", *id, *dev)
}

func cmdComment(ctx context.Context, store devflow.Store, args []string) {
	fs := flag.NewFlagSet("comment", flag.ExitOnError)
	id := fs.String("id", "", "ticket id (required)")
	from := fs.String("from", "", "from agent (required)")
	body := fs.String("body", "", "comment body (required)")
	_ = fs.Parse(args)

	if *id == "" || *from == "" || *body == "" {
		fatal("comment: --id, --from and --body are required")
	}
	mustAgent(*from)
	c, err := store.CreateComment(ctx, *id, *from, *body)
	if err != nil {
		fatal("%v", err)
	}
	fmt.Println(c.ID)
}

func cmdList(ctx context.Context, store devflow.Store, args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	dev := fs.String("dev", "", "development slug (required)")
	_ = fs.Parse(args)

	if *dev == "" {
		fatal("list: --dev is required")
	}
	d, err := store.DevelopmentBySlug(ctx, *dev)
	if err != nil {
		fatal("development %q: %v", *dev, err)
	}
	tickets, err := store.ListTickets(ctx, d.ID)
	if err != nil {
		fatal("%v", err)
	}
	if len(tickets) == 0 {
		fmt.Printf("%s (%s): no tickets\n", d.Slug, d.Title)
		return
	}
	fmt.Printf("%s — %s\n", d.Slug, d.Title)
	for _, t := range tickets {
		fmt.Printf("  %s  [%s]  %s -> %s  %q  (%s)\n",
			t.ID, t.Stage, t.FromAgent, t.ToAgent, t.Title, t.Status)
	}
}

// mustAgent exits with a clear message if name is not a known agent.
func mustAgent(name string) {
	if err := devflow.CheckAgent(name); err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "ticket: "+format+"\n", a...)
	os.Exit(1)
}

func usage() {
	fmt.Fprint(os.Stderr, `ticket — dev-flow / agent-ticketing CLI (write path)

usage:
  ticket dev new  --slug <slug> --title <title> [--desc <text>]
  ticket new      --dev <slug> --from <agent> --to <agent> --title <title> \
                  [--detail <text>] [--stage scope|build|review] \
                  [--depends <ticket-id>] [--order <n>]
  ticket move     --id <ticket-id> --status <open|in_progress|in_review|done|blocked>
  ticket reassign --id <ticket-id> --dev <target-slug>
  ticket comment  --id <ticket-id> --from <agent> --body <text>
  ticket list     --dev <slug>

agents: pm-tech-lead, db-architect, backend-engineer, frontend-engineer, security-auditor, qa-blackbox

DATABASE_URL must be set (source your .env first).
`)
}
