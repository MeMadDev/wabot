// Package migrations embeds the SQL schema files and exposes them in sorted
// order. 0001_init.sql is the single source-of-truth baseline; later additive
// changes are new files (0002+) applied after it. The server runs them all on
// boot (each statement is idempotent), so this is the ONLY place the schema is
// defined — no hand-mirrored Go constant to drift from (ARCHITECTURE_AUDIT.md §1).
package migrations

import (
	"embed"
	"io/fs"
	"sort"
)

//go:embed *.sql
var files embed.FS

// File is one embedded migration: its name and SQL body.
type File struct {
	Name string
	SQL  string
}

// All returns every embedded .sql file ordered by filename (so the numeric
// prefixes apply in sequence).
func All() ([]File, error) {
	entries, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(entries)
	out := make([]File, 0, len(entries))
	for _, name := range entries {
		b, err := files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		out = append(out, File{Name: name, SQL: string(b)})
	}
	return out, nil
}
