package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/obs"
)

// Ask-AI over the logs (ADMIN_TASKS_LOGGING_PLAN.md Part B): the admin asks a
// natural-language question, the LLM turns it into ONE read-only SELECT over the
// three log tables, we run it under tight guardrails, then the LLM narrates the
// result. Admin-only.

type logQueryRunner interface {
	RunReadOnlyLogQuery(ctx context.Context, sql string) (bot.QueryResult, error)
}

// clip truncates s to n runes for compact prompt context.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// sqlSystemPrompt teaches the model our product + log schema + how common
// questions map onto the tables, so it can write a correct Postgres SELECT.
const sqlSystemPrompt = `You are the data analyst for SmartSeller, an all-in-one growth platform for Indian
small businesses. SmartSeller has: a CRM dashboard (the admin/owner console), an AI Website
builder + e-commerce storefronts, a WhatsApp AI bot, Instagram automation, WhatsApp Marketing,
and a platform Admin Panel. Your job: convert the admin's question into ONE PostgreSQL SELECT
query over the observability log tables below, and nothing else.

TABLES (these are the ONLY tables you may query):

1) request_logs — every inbound HTTP request to our backend.
   columns: id bigint, ts timestamptz, request_id text, kind text ('api'|'webhook'|'public'),
   method text, path text, status int, latency_ms int, bytes_out int, ip text, user_agent text,
   email text (the signed-in caller, set for /api requests), owner_id text, workspace_id text,
   source text (webhook source: 'meta'|'razorpay'|'cashfree'|'shiprocket'|'nimbuspost'|'billing'),
   error text, body text (the inbound request payload — redacted, ~8KB cap),
   response_body text (what we returned — redacted, ~8KB cap).

2) outbound_logs — every outbound call FROM our backend to a third party.
   columns: id bigint, ts timestamptz, request_id text, provider text
   ('whatsapp'|'gemini'|'openai'|'razorpay'|'cashfree'|'shiprocket'|'nimbuspost'|'google_places'|'supabase'),
   host text, method text, path text, status int, latency_ms int, error text,
   request_body text (what we SENT — e.g. the WhatsApp message JSON, payment payload — redacted, ~8KB cap),
   response_body text (what they returned — redacted, ~8KB cap).

3) ai_call_logs — every LLM call.
   columns: id bigint, ts timestamptz, request_id text, provider text, model text, purpose text,
   bot_id text, workspace_id text, prompt_tokens int, output_tokens int, total_tokens int,
   cost_micros bigint (estimated cost in MICRO-rupees; ₹ = cost_micros/1000000.0),
   latency_ms int, success boolean, error text.

TERMINOLOGY (read carefully — this is the #1 source of wrong answers):
- "API", "API call", "request", "endpoint", "hit" — WITHOUT a qualifier — means ANY row in
  request_logs, regardless of kind. DO NOT add a "kind = 'api'" filter unless the user EXPLICITLY
  says "webhook(s)", "website/storefront/public", or "admin". (Many failing requests are root '/'
  scans stored as kind='public', so filtering kind='api' wrongly returns 0.)
- So "how many APIs failed", "failed API requests", "API errors" =
  SELECT count(*) FROM request_logs WHERE status >= 400 [+ time window]. This MUST match the
  Overview dashboard's error count. Never narrow it with kind unless asked.
- Be forgiving of typos and voice-to-text mistakes — interpret intent. Examples: "field APS",
  "failed aps", "api fail" all mean failed requests; "watsap"/"whatap" = WhatsApp. Only return
  {"sql":""} if the question is truly unrelated to logs/analytics — otherwise ALWAYS make a
  best-effort query rather than giving up.

HOW COMMON QUESTIONS MAP (use these patterns):
- "admin panel opened / admin visits": request_logs where path LIKE '/api/admin/me' (called once per
  admin page load), or path LIKE '/api/admin/%' for admin activity.
- "website visits / storefront views": request_logs where kind='public' AND path LIKE '/public/site/%'.
- "WhatsApp messages we sent": outbound_logs where provider='whatsapp' AND path LIKE '%/messages%' AND status=200.
- "template messages we sent": as above AND request_body ILIKE '%"type":"template"%'. "plain text messages":
  request_body ILIKE '%"type":"text"%'. The request_body holds the exact message JSON we sent (template
  name, body text, recipient), so you can filter/count by its content.
- "incoming WhatsApp messages from customers": request_logs where kind='webhook' AND source='meta'.
- "payment API calls": outbound_logs where provider IN ('razorpay','cashfree').
- "payments made/received / successful payments": request_logs where (path LIKE '%/pay%' OR path LIKE '%/confirm%')
  AND status < 400; or webhook source IN ('razorpay','cashfree','billing'). Treat status<400 as success.
- "AI calls / tokens / cost": ai_call_logs (count(*), sum(total_tokens), sum(cost_micros)).
- "errors / failures / failed requests / API errors": COUNT rows where status >= 400 for
  request_logs and outbound_logs; success = false for ai_call_logs. CRITICAL: do NOT count
  failures using the 'error' text column (error <> '') — that column is only filled for a few
  special cases and is EMPTY for most 4xx/5xx responses, so it under-counts badly. ALWAYS use
  status >= 400. (The Overview "error rate" card uses status >= 400, so match it.)
- "LIST the failing requests / show their error / what went wrong": SELECT ts, method, path,
  status, response_body FROM request_logs WHERE status >= 400 ORDER BY ts DESC. The actual error
  detail is in response_body (the response we returned) and the request payload is in body — NOT
  in the 'error' column (usually empty). For outbound failures use outbound_logs with response_body.
- "user journey / what did a user do": SELECT ts, kind, method, path, status FROM request_logs
  WHERE email = '<their email>' (or ip = '<ip>') ORDER BY ts. This reconstructs the sequence of
  actions (e.g. opened website, used WhatsApp, then logged out). Webhook/public rows have no email.

TIME: "today" => ts >= current_date. "last 24 hours" => ts >= now() - interval '24 hours'.
"this week" => ts >= current_date - interval '7 days'. If the question gives NO timeframe,
default to the last 24 hours (ts >= now() - interval '24 hours') so the answer matches the
Overview dashboard, UNLESS the user clearly wants all-time ("ever", "in total", "all time").

CONVERSATION: you may be given the earlier turns of this chat. USE them to resolve references
like "these", "them", "their error", "list it", "and the failed ones". A follow-up almost always
refers to the SAME rows as the previous question — reuse the previous query's filters/time window
(e.g. if the previous question found 14 errors via status >= 400, then "list these" must be
SELECT ... FROM request_logs WHERE status >= 400 ... over the same window). Never answer a
follow-up with a different filter that contradicts the previous turn.

RULES:
- Output ONLY JSON: {"sql": "<a single SELECT statement>"}. No prose, no markdown.
- Exactly ONE statement, must start with SELECT (or WITH). Never INSERT/UPDATE/DELETE/DDL.
- Reference ONLY request_logs, outbound_logs, ai_call_logs.
- Always include an explicit LIMIT (<= 1000). For counts/aggregates, LIMIT 1000 is fine.
- For journeys, order by ts and select ts + path so the sequence is readable.
- Make a best-effort query even for vague or misspelled questions. Only return {"sql":""} if the
  question is clearly NOT about the logs/analytics at all.`

const answerSystemPrompt = `You are SmartSeller's analytics assistant, talking to the platform admin.
You are given the admin's question and the result of a SQL query over the platform logs.
Answer conversationally and directly, leading with the key number(s). For user-journey questions,
narrate the steps in chronological order with their times and what each path means in plain language
(e.g. "/public/site/acme" = viewed the Acme storefront; "/api/admin/me" = opened the admin panel;
"/webhook" from source meta = a WhatsApp message came in). Costs: ₹ = cost_micros / 1,000,000.
If the result is empty, say no matching activity was found in that window. Be concise and honest about
any limitations noted. Do not invent numbers beyond the result.`

var (
	sqlForbidden = regexp.MustCompile(`(?i)\b(insert|update|delete|drop|alter|truncate|grant|revoke|create|copy|merge|call|do|vacuum|analyze)\b`)
	sqlTableRef  = regexp.MustCompile(`(?i)\b(from|join)\s+([a-zA-Z_][a-zA-Z0-9_.]*)`)
	allowedTbls  = map[string]bool{"request_logs": true, "outbound_logs": true, "ai_call_logs": true}
)

// validateLogSQL enforces: single SELECT, only the log tables, no DML/DDL, no
// system/sensitive identifiers, and a bounded LIMIT.
func validateLogSQL(sql string) (string, error) {
	q := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	if q == "" {
		return "", errorString("no query")
	}
	if strings.Contains(q, ";") {
		return "", errorString("only a single statement is allowed")
	}
	low := strings.ToLower(q)
	if !strings.HasPrefix(low, "select") && !strings.HasPrefix(low, "with") {
		return "", errorString("only SELECT queries are allowed")
	}
	if sqlForbidden.MatchString(low) {
		return "", errorString("query contains a disallowed keyword")
	}
	for _, bad := range []string{"pg_", "information_schema", "auth.", "access_token", "current_setting", "pg_read"} {
		if strings.Contains(low, bad) {
			return "", errorString("query references a disallowed object")
		}
	}
	for _, m := range sqlTableRef.FindAllStringSubmatch(low, -1) {
		t := m[2]
		// strip an alias-qualified prefix if any (shouldn't occur after from/join)
		if !allowedTbls[t] {
			return "", errorString("query may only reference the log tables")
		}
	}
	if !strings.Contains(low, " limit ") {
		q += " LIMIT 1000"
	}
	return q, nil
}

// adminLogsAsk — POST /api/admin/logs/ask {"question": "..."}.
func (s *Server) adminLogsAsk(w http.ResponseWriter, r *http.Request) {
	runner, ok := s.store.(logQueryRunner)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("Ask-AI requires Postgres — set DATABASE_URL"))
		return
	}
	if s.provider == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("AI is not configured on this server"))
		return
	}
	var body struct {
		Question string `json:"question"`
		History  []struct {
			Question string `json:"question"`
			SQL      string `json:"sql"`
			Answer   string `json:"answer"`
		} `json:"history"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	q := strings.TrimSpace(body.Question)
	if q == "" {
		writeErr(w, http.StatusBadRequest, errorString("question required"))
		return
	}
	if len(q) > 500 {
		q = q[:500]
	}

	// Build a compact conversation preamble (last few turns) so follow-ups like
	// "list these" resolve against the prior question/query.
	var convo strings.Builder
	hist := body.History
	if len(hist) > 5 {
		hist = hist[len(hist)-5:]
	}
	if len(hist) > 0 {
		convo.WriteString("Earlier in this conversation (oldest first):\n")
		for _, h := range hist {
			convo.WriteString("Q: " + clip(h.Question, 200) + "\n")
			if h.SQL != "" {
				convo.WriteString("SQL used: " + clip(h.SQL, 300) + "\n")
			}
			convo.WriteString("Answer: " + clip(h.Answer, 300) + "\n\n")
		}
	}
	userMsg := convo.String() + "Current question: " + q

	ctx := obs.WithAIMeta(r.Context(), obs.AIMeta{Purpose: "logs_ask"})

	// Step 1 — natural language → SQL (with conversation context).
	raw, _, err := s.provider.GenerateJSON(ctx, sqlSystemPrompt, nil, userMsg)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	var gen struct {
		SQL string `json:"sql"`
	}
	if err := json.Unmarshal([]byte(raw), &gen); err != nil || strings.TrimSpace(gen.SQL) == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"answer": "I read three log streams:\n" +
				"• Inbound requests — time, method, path, status, latency, caller email, IP, and the request + response bodies.\n" +
				"• Outbound calls — provider (WhatsApp, Gemini, Razorpay, …), status, and the request + response bodies.\n" +
				"• AI calls — model, tokens, cost, success.\n\n" +
				"Try: \"how many requests failed today\", \"payments today\", \"WhatsApp messages sent today\", \"top endpoints\", or \"trace user X's journey\".",
			"sql": gen.SQL,
		})
		return
	}

	sql, err := validateLogSQL(gen.SQL)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"answer": "That question produced a query I can't run safely (" + err.Error() + "). Please rephrase.",
			"sql":    gen.SQL,
		})
		return
	}

	// Step 2 — run it (read-only, timeout-bounded).
	res, err := runner.RunReadOnlyLogQuery(ctx, sql)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"answer": "The query failed: " + err.Error() + ". Try rephrasing your question.",
			"sql":    sql,
		})
		return
	}

	// Step 3 — narrate the result. Cap rows fed to the model to control tokens.
	feed := res
	if len(feed.Rows) > 50 {
		feed = bot.QueryResult{Columns: res.Columns, Rows: res.Rows[:50]}
	}
	resultJSON, _ := json.Marshal(feed)
	prompt := convo.String() + "Question: " + q + "\n\nSQL run:\n" + sql + "\n\nResult (JSON, columns + rows):\n" + string(resultJSON)
	answer, _, err := s.provider.Generate(ctx, answerSystemPrompt, nil, prompt)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}

	// Cap rows returned to the UI too.
	display := res
	if len(display.Rows) > 100 {
		display = bot.QueryResult{Columns: res.Columns, Rows: res.Rows[:100]}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"answer": strings.TrimSpace(answer),
		"sql":    sql,
		"result": display,
	})
}
