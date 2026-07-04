// Package devflow is the agent-ticketing / dev-flow aggregate (development DEV-001).
//
// A "development" is one "build the X" effort; it holds an ordered set of tickets
// that move through stages (scope|build|review) and statuses; each ticket carries an
// append-only comment trail for the review/update history.
//
// This package is platform-internal (NOT workspace-scoped) — the same way the admin
// task board is. It owns its own storage (devflow.PostgresStore) so the write-path CLI
// (cmd/ticket) can use it without pulling in the whole bot store (R2: its own aggregate).
//
// The domain types and the allowed-value vocabularies + validators live here as the
// single source of truth (R1): the CLI, the HTTP read API, and the frontend all agree
// on the same agent names / statuses / stages because they flow from this file.
package devflow

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Agent names — the fixed roster of the seven SmartSeller build agents. This slice is
// the single source of truth (R1); validators and any UI list derive from it.
const (
	AgentPMTechLead       = "pm-tech-lead"
	AgentProductDesigner  = "product-designer"
	AgentDBArchitect      = "db-architect"
	AgentBackendEngineer  = "backend-engineer"
	AgentFrontendEngineer = "frontend-engineer"
	AgentSecurityAuditor  = "security-auditor"
	AgentQABlackbox       = "qa-blackbox"
)

// Agents is the ordered roster. Order is meaningful (scope→build→review flow;
// the designer specs right after the PM scopes).
var Agents = []string{
	AgentPMTechLead,
	AgentProductDesigner,
	AgentDBArchitect,
	AgentBackendEngineer,
	AgentFrontendEngineer,
	AgentSecurityAuditor,
	AgentQABlackbox,
}

// Ticket statuses — the lifecycle a work item moves through.
const (
	StatusOpen       = "open"
	StatusInProgress = "in_progress"
	StatusInReview   = "in_review"
	StatusDone       = "done"
	StatusBlocked    = "blocked"
)

// Statuses is the ordered status vocabulary.
var Statuses = []string{StatusOpen, StatusInProgress, StatusInReview, StatusDone, StatusBlocked}

// Stages — the phase of the development a ticket belongs to.
const (
	StageScope  = "scope"
	StageBuild  = "build"
	StageReview = "review"
)

// Stages is the ordered stage vocabulary.
var Stages = []string{StageScope, StageBuild, StageReview}

// Development statuses (the development row's own lifecycle).
const (
	DevStatusActive = "active"
	DevStatusDone   = "done"
	DevStatusPaused = "paused"
)

// DevStatuses is the ordered development-status vocabulary.
var DevStatuses = []string{DevStatusActive, DevStatusDone, DevStatusPaused}

// membership sets built from the ordered slices (kept in sync — the slice is the
// source, these are just O(1) lookups for the validators).
var (
	agentSet     = toSet(Agents)
	statusSet    = toSet(Statuses)
	stageSet     = toSet(Stages)
	devStatusSet = toSet(DevStatuses)
)

func toSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// ValidAgent reports whether name is one of the seven known agents.
func ValidAgent(name string) bool { return agentSet[name] }

// ValidStatus reports whether s is an allowed ticket status.
func ValidStatus(s string) bool { return statusSet[s] }

// ValidStage reports whether s is an allowed stage.
func ValidStage(s string) bool { return stageSet[s] }

// ValidDevStatus reports whether s is an allowed development status.
func ValidDevStatus(s string) bool { return devStatusSet[s] }

// CheckAgent returns a clear error if name is not a known agent.
func CheckAgent(name string) error {
	if !ValidAgent(name) {
		return fmt.Errorf("unknown agent %q (allowed: %s)", name, strings.Join(Agents, ", "))
	}
	return nil
}

// CheckStatus returns a clear error if s is not an allowed status.
func CheckStatus(s string) error {
	if !ValidStatus(s) {
		return fmt.Errorf("invalid status %q (allowed: %s)", s, strings.Join(Statuses, ", "))
	}
	return nil
}

// CheckStage returns a clear error if s is not an allowed stage.
func CheckStage(s string) error {
	if !ValidStage(s) {
		return fmt.Errorf("invalid stage %q (allowed: %s)", s, strings.Join(Stages, ", "))
	}
	return nil
}

// ValidUUID reports whether s is a canonical 8-4-4-4-12 hex UUID (the form Postgres
// uses for development/ticket ids). It lets callers reject a malformed id *before*
// hitting the DB, so a bad path param yields a clean 400 instead of a Postgres 22P02
// surfacing as a 500. We hand-roll it (no google/uuid dependency in this codebase).
func ValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			isHex := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
			if !isHex {
				return false
			}
		}
	}
	return true
}

// Development is one "build the X" effort. On a detail read it carries its nested
// tickets (each with its comments); on a list read Tickets is nil.
type Development struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Tickets     []Ticket  `json:"tickets,omitempty"`
}

// Ticket is one work item inside a development. On a detail read it carries its
// append-only comment trail; on a flat list Comments is nil.
type Ticket struct {
	ID            string    `json:"id"`
	DevelopmentID string    `json:"development_id"`
	FromAgent     string    `json:"from_agent"`
	ToAgent       string    `json:"to_agent"`
	Title         string    `json:"title"`
	Detail        string    `json:"detail"`
	Status        string    `json:"status"`
	Stage         string    `json:"stage"`
	SortOrder     int       `json:"sort_order"`
	DependsOn     string    `json:"depends_on,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	Comments      []Comment `json:"comments,omitempty"`
}

// Comment is one entry on a ticket's review/update trail.
type Comment struct {
	ID        string    `json:"id"`
	TicketID  string    `json:"ticket_id"`
	FromAgent string    `json:"from_agent"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// Store is the set of dev-flow operations. The write methods are used by cmd/ticket;
// the read methods (ListDevelopments / GetDevelopment / ListTickets) back the admin
// read API. Implemented by PostgresStore.
type Store interface {
	CreateDevelopment(ctx context.Context, slug, title, desc string) (Development, error)
	ListDevelopments(ctx context.Context) ([]Development, error)
	// GetDevelopment returns the development plus its tickets, each with its comments,
	// nested. Returns ErrNotFound if no development has that id.
	GetDevelopment(ctx context.Context, id string) (Development, error)

	CreateTicket(ctx context.Context, t Ticket) (Ticket, error)
	UpdateTicketStatus(ctx context.Context, id, status string) error
	// ReassignTicket moves a ticket to a different development (resolved by its slug).
	// Returns ErrNotFound if either the target slug or the ticket id is unknown.
	ReassignTicket(ctx context.Context, ticketID, targetDevSlug string) error
	ListTickets(ctx context.Context, devID string) ([]Ticket, error)

	CreateComment(ctx context.Context, ticketID, fromAgent, body string) (Comment, error)

	// DevelopmentBySlug resolves a slug to its id (the CLI takes --dev <slug>).
	DevelopmentBySlug(ctx context.Context, slug string) (Development, error)
}

// sortTickets orders tickets for stable display: by stage (scope→build→review), then
// sort_order, then creation time. Used after a DB read so the API/CLI output is stable.
func sortTickets(ts []Ticket) {
	rank := map[string]int{StageScope: 0, StageBuild: 1, StageReview: 2}
	sort.SliceStable(ts, func(i, j int) bool {
		ri, rj := rank[ts[i].Stage], rank[ts[j].Stage]
		if ri != rj {
			return ri < rj
		}
		if ts[i].SortOrder != ts[j].SortOrder {
			return ts[i].SortOrder < ts[j].SortOrder
		}
		return ts[i].CreatedAt.Before(ts[j].CreatedAt)
	})
}
