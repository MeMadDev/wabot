package bot

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/knowledge"
)

// PostgresStore implements knowledge.Store (migrations 0045, 0046). Every statement is
// scoped by BOTH workspace_id and bot_id, so a caller can only touch rows of a
// bot in its own workspace; a miss is knowledge.ErrNotFound (fail closed).

var _ knowledge.Store = (*PostgresStore)(nil)

func (s *PostgresStore) ListFacts(wsID, botID string) ([]knowledge.Fact, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id, question, answer, topic_key, position, updated_at
		   from bot_knowledge where workspace_id=$1 and bot_id=$2
		  order by position, id`, wsID, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []knowledge.Fact{}
	for rows.Next() {
		var f knowledge.Fact
		var at time.Time
		if err := rows.Scan(&f.ID, &f.Question, &f.Answer, &f.TopicKey, &f.Position, &at); err != nil {
			return nil, err
		}
		f.UpdatedAt = knowledge.FormatTime(at)
		out = append(out, f)
	}
	return out, rows.Err()
}

// SaveFact inserts (ID 0) or updates a fact. Callers pass a knowledge.CleanFact
// result. Inserts beyond knowledge.MaxFacts return ErrTooManyFacts.
func (s *PostgresStore) SaveFact(wsID, botID string, f knowledge.Fact) (knowledge.Fact, error) {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return knowledge.Fact{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	saved, err := saveFact(ctx, tx, wsID, botID, f)
	if err != nil {
		return knowledge.Fact{}, err
	}
	return saved, tx.Commit(ctx)
}

// saveFact must run inside a transaction: an insert locks the bot row so
// concurrent inserts serialize and the MaxFacts cap can't be overshot.
func saveFact(ctx context.Context, tx pgx.Tx, wsID, botID string, f knowledge.Fact) (knowledge.Fact, error) {
	var at time.Time
	if f.ID == 0 {
		// The bot must be in the workspace (the FK alone would accept any bot id).
		// NO KEY UPDATE serializes fact inserts per bot without blocking the FK
		// share locks taken by live message/event inserts for the same bot.
		var one int
		err := tx.QueryRow(ctx,
			`select 1 from bots where id=$2 and workspace_id=$1 for no key update`, wsID, botID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return knowledge.Fact{}, knowledge.ErrNotFound
		}
		if err != nil {
			return knowledge.Fact{}, err
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from bot_knowledge where bot_id=$1`, botID).Scan(&n); err != nil {
			return knowledge.Fact{}, err
		}
		if n >= knowledge.MaxFacts {
			return knowledge.Fact{}, knowledge.ErrTooManyFacts
		}
		err = tx.QueryRow(ctx,
			`insert into bot_knowledge (workspace_id, bot_id, question, answer, topic_key, position)
			 values ($1, $2, $3, $4, $5,
			         coalesce((select max(position)+1 from bot_knowledge where bot_id=$2), 0))
			 returning id, position, updated_at`,
			wsID, botID, f.Question, f.Answer, f.TopicKey).Scan(&f.ID, &f.Position, &at)
		if err != nil {
			return knowledge.Fact{}, err
		}
		f.UpdatedAt = knowledge.FormatTime(at)
		return f, nil
	}
	err := tx.QueryRow(ctx,
		`update bot_knowledge set question=$4, answer=$5, topic_key=$6, updated_at=now()
		  where id=$3 and workspace_id=$1 and bot_id=$2
		 returning position, updated_at`,
		wsID, botID, f.ID, f.Question, f.Answer, f.TopicKey).Scan(&f.Position, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return knowledge.Fact{}, knowledge.ErrNotFound
	}
	if err != nil {
		return knowledge.Fact{}, err
	}
	f.UpdatedAt = knowledge.FormatTime(at)
	return f, nil
}

func (s *PostgresStore) DeleteFact(wsID, botID string, id int64) error {
	tag, err := s.pool.Exec(context.Background(),
		`delete from bot_knowledge where id=$3 and workspace_id=$1 and bot_id=$2`, wsID, botID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return knowledge.ErrNotFound
	}
	return nil
}

// RecordUnanswered upserts an open question for the bot, deduped on the
// normalized text. ask_count counts DISTINCT askers: a repeat from any of the
// last knowledge.MaxRecentAskers customers doesn't bump it, so one person
// re-asking can't make a question look popular. New rows stop at
// knowledge.MaxOpenQuestions per bot (existing ones still count; the CRM shows
// "list is full"), and one peer opens at most MaxNewQuestionsPerPeerPerDay.
func (s *PostgresStore) RecordUnanswered(wsID, botID, peer, channel, question string) error {
	question = knowledge.CleanQuestion(question)
	if question == "" || wsID == "" {
		return nil
	}
	norm := knowledge.Normalize(question)
	ctx := context.Background()
	tag, err := s.pool.Exec(ctx,
		`update unanswered_questions set `+bumpAskerSQL("$4::text", "$6")+`,
		        last_channel = $5
		  where bot_id=$2 and workspace_id=$1 and question_norm=$3 and status='open'`,
		wsID, botID, norm, peer, channel, knowledge.MaxRecentAskers)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`insert into unanswered_questions
		        (workspace_id, bot_id, question, question_norm, last_wa_id, last_channel, recent_peers, first_peer)
		 select $1, b.id, $3, $4, $5, $6, array[$5]::text[], $5 from bots b
		  where b.id=$2 and b.workspace_id=$1
		    and (select count(*) from unanswered_questions where bot_id=b.id and status='open') < $7
		    and ($5 = '' or (select count(*) from unanswered_questions
		                      where bot_id=b.id and first_peer=$5
		                        and first_asked_at > now() - interval '1 day') < $8)
		 on conflict (bot_id, question_norm) where status='open'
		 do update set `+bumpAskerSQL("excluded.last_wa_id", "$9")+`,
		               last_channel = excluded.last_channel`,
		wsID, botID, question, norm, peer, channel, knowledge.MaxOpenQuestions,
		knowledge.MaxNewQuestionsPerPeerPerDay, knowledge.MaxRecentAskers)
	return err
}

// bumpAskerSQL is the SET list recording one more ask by peer (an SQL
// expression): ask_count +1 only for a peer not among recent_peers (or the
// legacy last_wa_id), and recent_peers keeps the last keep (a placeholder)
// distinct askers.
func bumpAskerSQL(peer, keep string) string {
	const t = "unanswered_questions"
	seen := "(" + peer + " = any(" + t + ".recent_peers) or " + t + ".last_wa_id = " + peer + ")"
	appended := "array_append(" + t + ".recent_peers, " + peer + ")"
	return `ask_count = ` + t + `.ask_count + case when ` + seen + ` then 0 else 1 end,
		        recent_peers = case when ` + peer + ` = any(` + t + `.recent_peers) then ` + t + `.recent_peers
		                       else (` + appended + `)[greatest(1, cardinality(` + appended + `) - ` + keep + `::int + 1):] end,
		        last_wa_id = ` + peer + `, last_asked_at = now()`
}

// GetUnanswered returns one question of the bot by id (any status).
func (s *PostgresStore) GetUnanswered(wsID, botID string, id int64) (knowledge.Question, error) {
	var q knowledge.Question
	var first, last time.Time
	err := s.pool.QueryRow(context.Background(),
		`select id, question, ask_count, last_channel, first_asked_at, last_asked_at, status
		   from unanswered_questions where id=$3 and workspace_id=$1 and bot_id=$2`,
		wsID, botID, id).Scan(&q.ID, &q.Question, &q.Count, &q.Channel, &first, &last, &q.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, knowledge.ErrNotFound
	}
	if err != nil {
		return q, err
	}
	q.FirstAskedAt, q.LastAskedAt = knowledge.FormatTime(first), knowledge.FormatTime(last)
	q.SuggestedName = knowledge.SuggestFactName(q.Question)
	return q, nil
}

// OpenUnansweredCount counts the bot's open questions.
func (s *PostgresStore) OpenUnansweredCount(wsID, botID string) (int, error) {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`select count(*) from unanswered_questions where workspace_id=$1 and bot_id=$2 and status='open'`,
		wsID, botID).Scan(&n)
	return n, err
}

// ListUnanswered returns the bot's questions with the given status, most-asked
// first, then most recent. limit ≤ 0 means 50.
func (s *PostgresStore) ListUnanswered(wsID, botID, status string, limit int) ([]knowledge.Question, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if status == "" {
		status = knowledge.StatusOpen
	}
	rows, err := s.pool.Query(context.Background(),
		`select id, question, ask_count, last_channel, first_asked_at, last_asked_at, status
		   from unanswered_questions
		  where workspace_id=$1 and bot_id=$2 and status=$3
		  order by ask_count desc, last_asked_at desc
		  limit $4`, wsID, botID, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []knowledge.Question{}
	for rows.Next() {
		var q knowledge.Question
		var first, last time.Time
		if err := rows.Scan(&q.ID, &q.Question, &q.Count, &q.Channel, &first, &last, &q.Status); err != nil {
			return nil, err
		}
		q.FirstAskedAt, q.LastAskedAt = knowledge.FormatTime(first), knowledge.FormatTime(last)
		q.SuggestedName = knowledge.SuggestFactName(q.Question)
		out = append(out, q)
	}
	return out, rows.Err()
}

// AnswerQuestion turns an open question into a fact and resolves the question,
// in one transaction (either both land or neither).
func (s *PostgresStore) AnswerQuestion(wsID, botID string, questionID int64, f knowledge.Fact) (knowledge.Fact, error) {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return knowledge.Fact{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit

	var open bool
	err = tx.QueryRow(ctx,
		`select status='open' from unanswered_questions where id=$3 and workspace_id=$1 and bot_id=$2 for update`,
		wsID, botID, questionID).Scan(&open)
	if errors.Is(err, pgx.ErrNoRows) {
		return knowledge.Fact{}, knowledge.ErrNotFound
	}
	if err != nil {
		return knowledge.Fact{}, err
	}
	if !open {
		return knowledge.Fact{}, knowledge.ErrNotFound
	}
	f.ID = 0
	saved, err := saveFact(ctx, tx, wsID, botID, f)
	if err != nil {
		return knowledge.Fact{}, err
	}
	if _, err := tx.Exec(ctx,
		`update unanswered_questions set status='resolved', resolved_at=now(), knowledge_id=$4
		  where id=$3 and workspace_id=$1 and bot_id=$2`, wsID, botID, questionID, saved.ID); err != nil {
		return knowledge.Fact{}, err
	}
	return saved, tx.Commit(ctx)
}

// SetQuestionStatus sets a question's status (the API only dismisses). Re-opening
// a question that duplicates an already-open one fails on the unique index.
func (s *PostgresStore) SetQuestionStatus(wsID, botID string, questionID int64, status string) error {
	tag, err := s.pool.Exec(context.Background(),
		`update unanswered_questions
		    set status=$4, resolved_at = case when $4='open' then null else now() end
		  where id=$3 and workspace_id=$1 and bot_id=$2`, wsID, botID, questionID, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return knowledge.ErrNotFound
	}
	return nil
}

// BotBusinessType returns the owner-picked industry for the checklist ("" = not picked).
func (s *PostgresStore) BotBusinessType(wsID, botID string) (string, error) {
	var t string
	err := s.pool.QueryRow(context.Background(),
		`select business_type from bots where id=$1 and workspace_id=$2`, botID, wsID).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", knowledge.ErrNotFound
	}
	return t, err
}

// SetBotBusinessType records the owner-picked industry.
func (s *PostgresStore) SetBotBusinessType(wsID, botID, industry string) error {
	tag, err := s.pool.Exec(context.Background(),
		`update bots set business_type=$3 where id=$1 and workspace_id=$2`, botID, wsID, industry)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return knowledge.ErrNotFound
	}
	return nil
}
