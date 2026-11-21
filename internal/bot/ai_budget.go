package bot

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// AI features with a daily per-workspace budget. Limits are generous for real use
// and small enough that a spammed endpoint (or a script with a free signup) can
// only burn a bounded amount of LLM credit per workspace per day.
const (
	AITestChat      = "test_chat"
	AIGenerateBot   = "generate_bot"
	AIImprovePrompt = "improve_prompt"
	AIWebsite       = "website"
	AIImportScan    = "import_scan"
	AIReviewSuggest = "review_suggest"
	AIBrief         = "brief"
	AIAssistant     = "assistant"
)

// aiDailyLimits: [not live, live]. "Live" = an active WhatsApp (or all_access) plan,
// so paying / granted businesses get more room to test.
var aiDailyLimits = map[string][2]int{
	AITestChat:      {100, 500},
	AIGenerateBot:   {10, 20},
	AIImprovePrompt: {30, 60},
	AIWebsite:       {40, 80},
	AIImportScan:    {20, 60},
	AIReviewSuggest: {150, 300},
	AIBrief:         {12, 24},
	AIAssistant:     {60, 200},
}

// AIDailyLimit returns today's allowance for a feature.
func AIDailyLimit(kind string, live bool) int {
	l, ok := aiDailyLimits[kind]
	if !ok {
		return 50
	}
	if live {
		return l[1]
	}
	return l[0]
}

// ReserveAICall atomically takes one call from today's budget for (workspace,
// kind). ok=false means the day's limit is used up and the call must not run.
func (s *PostgresStore) ReserveAICall(wsID, kind string, limit int) (bool, error) {
	if wsID == "" || limit <= 0 {
		return false, errors.New("ai budget: workspace and limit required")
	}
	day := usageMonthDay(time.Now())
	var calls int
	err := s.pool.QueryRow(context.Background(),
		`insert into ai_usage (workspace_id, day, kind, calls) values ($1, $2, $3, 1)
		 on conflict (workspace_id, day, kind) do update set calls = ai_usage.calls + 1
		   where ai_usage.calls < $4
		 returning calls`,
		wsID, day, kind, limit).Scan(&calls)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // at the limit: the conditional update matched nothing
	}
	return err == nil, err
}

// usageMonthDay is today's date in IST (the AI budget resets at Indian midnight).
func usageMonthDay(t time.Time) time.Time {
	t = t.In(ist)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
