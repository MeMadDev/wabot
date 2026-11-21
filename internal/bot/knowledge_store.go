package bot

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/knowledge"
)

// PostgresStore implements knowledge.Store (migration 0045). Every statement is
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
	return saveFact(context.Background(), s.pool, wsID, botID, f)
}

// querier is the pgx surface shared by the pool and a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func saveFact(ctx context.Context, q querier, wsID, botID string, f knowledge.Fact) (knowledge.Fact, error) {
	var at time.Time
	if f.ID == 0 {
		// The bot must be in the workspace (the FK alone would accept any bot id),
		// and the per-bot cap is checked in the same statement.
		err := q.QueryRow(ctx,
			`insert into bot_knowledge (workspace_id, bot_id, question, answer, topic_key, position)
			 select $1, b.id, $3, $4, $5,
			        coalesce((select max(position)+1 from bot_knowledge where bot_id=b.id), 0)
			   from bots b
			  where b.id=$2 and b.workspace_id=$1
			    and (select count(*) from bot_knowledge where bot_id=b.id) < $6
			 returning id, position, updated_at`,
			wsID, botID, f.Question, f.Answer, f.TopicKey, knowledge.MaxFacts).Scan(&f.ID, &f.Position, &at)
		if errors.Is(err, pgx.ErrNoRows) {
			var inWS bool
			_ = q.QueryRow(ctx, `select exists(select 1 from bots where id=$1 and workspace_id=$2)`, botID, wsID).Scan(&inWS)
			if inWS {
				return knowledge.Fact{}, knowledge.ErrTooManyFacts
			}
			return knowledge.Fact{}, knowledge.ErrNotFound
		}
		if err != nil {
			return knowledge.Fact{}, err
		}
		f.UpdatedAt = knowledge.FormatTime(at)
		return f, nil
	}
	err := q.QueryRow(ctx,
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
// normalized text. A repeat from the SAME customer as the last ask doesn't bump
// the count, so one person re-asking can't make a question look popular. New
// rows stop at knowledge.MaxOpenQuestions per bot (existing ones still count).
func (s *PostgresStore) RecordUnanswered(wsID, botID, peer, channel, question string) error {
	question = knowledge.CleanQuestion(question)
	if question == "" || wsID == "" {
		return nil
	}
	norm := knowledge.Normalize(question)
	ctx := context.Background()
	tag, err := s.pool.Exec(ctx,
		`update unanswered_questions
		    set ask_count = ask_count + case when last_wa_id = $4 then 0 else 1 end,
		        last_wa_id = $4, last_channel = $5, last_asked_at = now()
		  where bot_id=$2 and workspace_id=$1 and question_norm=$3 and status='open'`,
		wsID, botID, norm, peer, channel)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`insert into unanswered_questions (workspace_id, bot_id, question, question_norm, last_wa_id, last_channel)
		 select $1, b.id, $3, $4, $5, $6 from bots b
		  where b.id=$2 and b.workspace_id=$1
		    and (select count(*) from unanswered_questions where bot_id=b.id and status='open') < $7
		 on conflict (bot_id, question_norm) where status='open'
		 do update set ask_count = unanswered_questions.ask_count
		                 + case when unanswered_questions.last_wa_id = excluded.last_wa_id then 0 else 1 end,
		               last_wa_id = excluded.last_wa_id, last_channel = excluded.last_channel,
		               last_asked_at = now()`,
		wsID, botID, question, norm, peer, channel, knowledge.MaxOpenQuestions)
	return err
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
