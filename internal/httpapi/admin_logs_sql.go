package httpapi

import (
	"sort"
	"strings"
)

// The Ask-AI validator. It is the first guard; the second is the database role
// logs_reader (migration 0066), which can read only the three log tables. The
// validator tokenizes the query and allow-lists every relation it reads, every
// function it calls and every type it casts to.

// askLogTables are the only relations a generated query may read.
var askLogTables = map[string]bool{"request_logs": true, "outbound_logs": true, "ai_call_logs": true}

// askLogColumns are the columns of the three log tables. After a "." only one of
// these (or "*") may follow: `x.f` is also function-call syntax, so any other
// name could call a function without a "(". A DB test keeps this list equal to
// information_schema.
var askLogColumns = map[string]bool{
	"id": true, "ts": true, "request_id": true, "kind": true, "method": true, "path": true,
	"status": true, "latency_ms": true, "bytes_out": true, "ip": true, "user_agent": true,
	"email": true, "owner_id": true, "workspace_id": true, "source": true, "error": true,
	"body": true, "response_body": true, "provider": true, "host": true, "request_body": true,
	"model": true, "purpose": true, "bot_id": true, "prompt_tokens": true,
	"output_tokens": true, "total_tokens": true, "cost_micros": true, "success": true,
}

// askFunctions is the only set of functions a generated query may call. Every
// other identifier followed by "(" is rejected: a deny-list cannot keep up with
// built-ins that run SQL held in a string (ts_rewrite, query_to_xml) or change
// the session (set_config resets the role).
var askFunctions = map[string]bool{
	"count": true, "sum": true, "avg": true, "min": true, "max": true, "round": true,
	"coalesce": true, "nullif": true, "lower": true, "upper": true, "length": true,
	"date_trunc": true, "extract": true, "date_part": true, "now": true,
	"percentile_cont": true, "percentile_disc": true, "to_char": true,
	"greatest": true, "least": true, "cast": true, "substring": true,
	"abs": true, "ceil": true, "floor": true, "generate_series": true,
}

// askTableFunctions may appear as a FROM item: they read no table.
var askTableFunctions = map[string]bool{"generate_series": true}

// askParenKeywords are SQL keywords that may be followed by "(" without being a call.
var askParenKeywords = map[string]bool{
	"select": true, "from": true, "where": true, "and": true, "or": true, "not": true,
	"in": true, "exists": true, "any": true, "all": true, "some": true, "on": true,
	"join": true, "as": true, "filter": true, "over": true, "within": true, "group": true,
	"when": true, "then": true, "else": true, "case": true, "is": true, "between": true,
	"like": true, "ilike": true, "having": true, "by": true, "union": true,
	"intersect": true, "except": true, "lateral": true, "using": true, "distinct": true,
}

// askCastTypes are the only types a value may be cast to (`x::t`, `cast(x as t)`).
var askCastTypes = map[string]bool{
	"text": true, "varchar": true, "char": true, "int": true, "integer": true, "bigint": true,
	"smallint": true, "numeric": true, "decimal": true, "float": true, "real": true,
	"double": true, "date": true, "timestamp": true, "timestamptz": true, "interval": true,
	"boolean": true, "bool": true, "time": true,
}

// askLiteralWords may precede a string literal without being a type name.
var askLiteralWords = map[string]bool{
	"like": true, "ilike": true, "in": true, "and": true, "or": true, "not": true, "is": true,
	"then": true, "else": true, "when": true, "case": true, "select": true, "by": true,
	"between": true, "as": true, "distinct": true, "all": true, "any": true, "some": true,
	"from": true, "where": true, "on": true, "having": true, "escape": true, "similar": true,
	"to": true, "for": true, "end": true, "zone": true,
}

// insideCast reports the innermost frame is a cast( argument list.
func insideCast(frames []sqlFrame) bool {
	return frames[len(frames)-1].cast
}

// askForbiddenWords are keywords and niladic functions that never belong in a
// read of the logs.
var askForbiddenWords = map[string]bool{
	"insert": true, "update": true, "delete": true, "drop": true, "alter": true, "truncate": true,
	"grant": true, "revoke": true, "create": true, "copy": true, "merge": true, "call": true,
	"do": true, "vacuum": true, "analyze": true, "explain": true, "into": true, "lock": true,
	"listen": true, "notify": true, "prepare": true, "execute": true, "set": true, "reset": true,
	"discard": true, "refresh": true, "reindex": true, "cluster": true, "checkpoint": true,
	"load": true, "import": true, "table": true, "security": true, "information_schema": true,
	"recursive": true, "current_user": true, "session_user": true, "current_role": true,
	"user": true, "current_schema": true, "current_catalog": true, "system_user": true,
}

// askFunctionList is the allow-list as prompt text, so the model is told exactly
// what the validator accepts.
func askFunctionList() string {
	names := make([]string, 0, len(askFunctions))
	for f := range askFunctions {
		names = append(names, f)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// askSchemas are schema names; NAME.x is a schema-qualified reference.
var askSchemas = map[string]bool{
	"public": true, "auth": true, "storage": true, "extensions": true, "vault": true,
	"realtime": true, "graphql": true, "graphql_public": true, "net": true, "cron": true,
	"supabase_functions": true, "supabase_migrations": true, "pgbouncer": true, "pgsodium": true,
	"_realtime": true, "pg_catalog": true, "pg_toast": true, "pg_temp": true,
}

// askFromEnders end a FROM list: a comma after them is not another FROM item.
var askFromEnders = map[string]bool{
	"where": true, "group": true, "order": true, "having": true, "limit": true, "offset": true,
	"window": true, "union": true, "intersect": true, "except": true, "fetch": true, "for": true,
}

type sqlTokKind int

const (
	tokIdent sqlTokKind = iota
	tokString
	tokNumber
	tokPunct
)

type sqlTok struct {
	kind sqlTokKind
	text string // identifiers lowercased
}

// askPunct is every character allowed outside a string literal besides letters,
// digits, '_' and whitespace.
const askPunct = "(),.*+-/%<>=!|:[]~^"

// tokenizeSQL splits q into tokens. It rejects what it does not model: quoted
// identifiers, comments, dollar quoting, escape/unicode/bit string prefixes,
// non-ASCII and any other character outside askPunct.
func tokenizeSQL(q string) ([]sqlTok, error) {
	var toks []sqlTok
	isWord := func(c byte) bool {
		return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
	for i := 0; i < len(q); {
		c := q[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '\'':
			if len(toks) > 0 && i > 0 && isWord(q[i-1]) {
				return nil, errorString("string prefixes (E'', B'', X'') are not allowed")
			}
			j := i + 1
			for {
				if j >= len(q) {
					return nil, errorString("unterminated string")
				}
				if q[j] == '\'' {
					if j+1 < len(q) && q[j+1] == '\'' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			toks = append(toks, sqlTok{tokString, q[i+1 : j]})
			i = j + 1
		case c == '"':
			return nil, errorString("quoted identifiers are not allowed")
		case c == '-' && i+1 < len(q) && q[i+1] == '-', c == '/' && i+1 < len(q) && q[i+1] == '*':
			return nil, errorString("comments are not allowed")
		case c >= '0' && c <= '9':
			j := i
			for j < len(q) && (isWord(q[j]) || q[j] == '.') {
				j++
			}
			toks = append(toks, sqlTok{tokNumber, q[i:j]})
			i = j
		case isWord(c):
			j := i
			for j < len(q) && isWord(q[j]) {
				j++
			}
			toks = append(toks, sqlTok{tokIdent, strings.ToLower(q[i:j])})
			i = j
		case strings.IndexByte(askPunct, c) >= 0:
			toks = append(toks, sqlTok{tokPunct, string(c)})
			i++
		default:
			return nil, errorString("query contains a character that is not allowed")
		}
	}
	return toks, nil
}

func isPunct(toks []sqlTok, i int, p string) bool {
	return i >= 0 && i < len(toks) && toks[i].kind == tokPunct && toks[i].text == p
}

func isIdent(toks []sqlTok, i int, w string) bool {
	return i >= 0 && i < len(toks) && toks[i].kind == tokIdent && toks[i].text == w
}

// topLevelCTEs maps each name defined by a leading WITH (`name AS (` at depth
// 0) to the token index that closes its body. A name is usable only after that
// index: a CTE body cannot hide a real table behind its own name or a later one.
// A nested WITH's names are not collected, so a FROM on them is rejected.
func topLevelCTEs(toks []sqlTok) map[string]int {
	ctes := map[string]int{}
	if !isIdent(toks, 0, "with") {
		return ctes
	}
	depth := 0
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case isPunct(toks, i, "("):
			depth++
		case isPunct(toks, i, ")"):
			depth--
		case depth == 0 && isIdent(toks, i, "select"):
			return ctes // the main query has started
		case depth == 0 && t.kind == tokIdent && isIdent(toks, i+1, "as"):
			open := i + 2
			if isIdent(toks, open, "not") {
				open++
			}
			if isIdent(toks, open, "materialized") {
				open++
			}
			if !isPunct(toks, open, "(") {
				continue
			}
			end := matchingParen(toks, open)
			if end < 0 {
				return ctes
			}
			if _, dup := ctes[t.text]; !dup {
				ctes[t.text] = end
			}
			i = end
		}
	}
	return ctes
}

// matchingParen returns the index of the ")" closing the "(" at open, or -1.
func matchingParen(toks []sqlTok, open int) int {
	depth := 0
	for i := open; i < len(toks); i++ {
		switch {
		case isPunct(toks, i, "("):
			depth++
		case isPunct(toks, i, ")"):
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// sqlFrame is one parenthesis level. sawSelect tells a query level apart from a
// function argument list (`extract(epoch from ts)` has a FROM but no SELECT).
// fromItem marks a "(" opened where a relation was expected: a subquery if it
// starts with SELECT or WITH, otherwise a join tree whose items are relations.
type sqlFrame struct {
	sawSelect bool
	inFrom    bool // in a FROM list: JOIN and comma add a relation
	expectRel bool
	fromItem  bool
	cast      bool // the argument list of cast(x as type)
}

// checkLogSQLTokens enforces the relation, function and cast allow-lists.
func checkLogSQLTokens(toks []sqlTok) error {
	if len(toks) == 0 {
		return errorString("no query")
	}
	if !isIdent(toks, 0, "select") && !isIdent(toks, 0, "with") {
		return errorString("only SELECT queries are allowed")
	}
	ctes := topLevelCTEs(toks)
	frames := []sqlFrame{{}}
	for i, t := range toks {
		f := &frames[len(frames)-1]
		if f.fromItem {
			f.fromItem = false
			if !isIdent(toks, i, "select") && !isIdent(toks, i, "with") {
				f.inFrom, f.expectRel = true, true
			}
		}
		if t.kind == tokPunct {
			if err := checkLogSQLPunct(toks, i, &frames); err != nil {
				return err
			}
			continue
		}
		if t.kind != tokIdent {
			if f.expectRel {
				return errorString("query may only read the log tables")
			}
			continue
		}
		w := t.text
		if askForbiddenWords[w] {
			return errorString("query references a disallowed keyword or function")
		}
		if f.expectRel {
			if w == "lateral" || w == "only" {
				continue
			}
			if isPunct(toks, i+1, ".") {
				return errorString("schema-qualified names are not allowed")
			}
			if isPunct(toks, i+1, "(") {
				if !askTableFunctions[w] {
					return errorString("query may only read the log tables")
				}
			} else if end, ok := ctes[w]; !askLogTables[w] && !(ok && end < i) {
				return errorString("query may only read the log tables")
			}
			f.expectRel = false
			continue
		}
		if isPunct(toks, i+1, "(") && !askParenKeywords[w] && !askFunctions[w] {
			castType := (isIdent(toks, i-1, "as") || isPunct(toks, i-1, ":")) && askCastTypes[w]
			if !castType {
				return errorString("query calls a function that is not allowed")
			}
		}
		if i+1 < len(toks) && toks[i+1].kind == tokString && !askCastTypes[w] && !askLiteralWords[w] {
			return errorString("query casts to a type that is not allowed")
		}
		if isIdent(toks, i-1, "as") && insideCast(frames) && !askCastTypes[w] {
			return errorString("query casts to a type that is not allowed")
		}
		switch {
		case w == "select":
			f.sawSelect = true
		case w == "from" && f.sawSelect, w == "join" && (f.sawSelect || f.inFrom):
			f.inFrom, f.expectRel = true, true
		case askFromEnders[w]:
			f.inFrom = false
		}
	}
	if len(frames) != 1 {
		return errorString("unbalanced parentheses")
	}
	if frames[0].expectRel {
		return errorString("query may only read the log tables")
	}
	return nil
}

// checkLogSQLPunct handles parentheses (frames), commas in a FROM list, "::"
// casts and qualified names.
func checkLogSQLPunct(toks []sqlTok, i int, frames *[]sqlFrame) error {
	f := &(*frames)[len(*frames)-1]
	switch toks[i].text {
	case "(":
		fromItem := f.expectRel
		f.expectRel = false
		*frames = append(*frames, sqlFrame{fromItem: fromItem, cast: isIdent(toks, i-1, "cast")})
	case ")":
		if len(*frames) == 1 {
			return errorString("unbalanced parentheses")
		}
		*frames = (*frames)[:len(*frames)-1]
	case ",":
		if f.inFrom {
			f.expectRel = true
		}
	case ":":
		if isPunct(toks, i+1, ":") {
			next := i + 2
			if next >= len(toks) || toks[next].kind != tokIdent || !askCastTypes[toks[next].text] {
				return errorString("query casts to a type that is not allowed")
			}
		}
	case ".":
		// schema.x, a.b.c and qualified.function( are all schema-qualified.
		prevSchema := i > 0 && toks[i-1].kind == tokIdent && askSchemas[toks[i-1].text]
		if prevSchema || isPunct(toks, i+2, ".") || isPunct(toks, i+2, "(") {
			return errorString("schema-qualified names are not allowed")
		}
		// x.f is also f(x): only alias.column or alias.* may follow a "." and
		// only an alias may precede it, never "(expr)".
		if i == 0 || toks[i-1].kind != tokIdent {
			return errorString("field selection on an expression is not allowed")
		}
		next := i + 1
		col := next < len(toks) && toks[next].kind == tokIdent && askLogColumns[toks[next].text]
		if !col && !isPunct(toks, next, "*") {
			return errorString("only a log-table column may follow a \".\"")
		}
	}
	return nil
}

// validateLogSQL enforces: one SELECT, only the log tables (every relation
// allow-listed), no DML/DDL, no quoted or schema-qualified names, only
// allow-listed functions and casts, and a LIMIT.
func validateLogSQL(sql string) (string, error) {
	q := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	if q == "" {
		return "", errorString("no query")
	}
	toks, err := tokenizeSQL(q)
	if err != nil {
		return "", err
	}
	if err := checkLogSQLTokens(toks); err != nil {
		return "", err
	}
	hasLimit := false
	depth := 0
	for i := range toks {
		switch {
		case isPunct(toks, i, "("):
			depth++
		case isPunct(toks, i, ")"):
			depth--
		case depth == 0 && isIdent(toks, i, "limit"):
			hasLimit = true
		}
	}
	if !hasLimit {
		q += " LIMIT 1000"
	}
	return q, nil
}
