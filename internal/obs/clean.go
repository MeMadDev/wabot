package obs

import (
	"strings"
	"unicode/utf8"
)

// One row with a string Postgres rejects (invalid UTF-8, NUL) fails its whole
// batch insert, so the Writer cleans every string column of every row before the
// flush. Client-controlled values (X-Request-Id, X-Forwarded-For, User-Agent,
// bodies, provider error text) all reach these columns. Each clean() covers the
// string columns of that table's INSERT (bot.PostgresStore, internal/bot/logs.go).

// storableText makes s acceptable to a Postgres text column: each run of invalid
// UTF-8 becomes "?" and NUL bytes are dropped. It never makes s longer.
func storableText(s string) string {
	if utf8.ValidString(s) && !strings.ContainsRune(s, 0) {
		return s
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, "?"), "\x00", "")
}

func cleanAll(fields ...*string) {
	for _, f := range fields {
		*f = storableText(*f)
	}
}

func (r *RequestLog) clean() {
	cleanAll(&r.RequestID, &r.Kind, &r.Method, &r.Path, &r.IP, &r.UserAgent, &r.Email,
		&r.OwnerID, &r.WorkspaceID, &r.Source, &r.Error, &r.Body, &r.RespBody)
}

func (o *OutboundLog) clean() {
	cleanAll(&o.RequestID, &o.Provider, &o.Host, &o.Method, &o.Path, &o.Error, &o.ReqBody, &o.RespBody)
}

func (a *AICallLog) clean() {
	cleanAll(&a.RequestID, &a.Provider, &a.Model, &a.Purpose, &a.BotID, &a.WorkspaceID, &a.Error)
}
