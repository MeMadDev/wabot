package marketing

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// phoneHeaders / nameHeaders are the column titles we recognise (case-insensitive)
// when mapping a CSV. Everything else becomes a template-variable attribute.
var phoneHeaders = map[string]bool{
	"phone": true, "mobile": true, "number": true, "whatsapp": true,
	"contact": true, "phone number": true, "mobile number": true,
}
var nameHeaders = map[string]bool{
	"name": true, "customer": true, "customer name": true, "full name": true,
}
var tagHeaders = map[string]bool{"tags": true, "tag": true}

// consentHeaders are column titles (lower case, then consentKey) that look like
// consent. They import as plain attributes: consent comes only from the
// import's consent tick, so the import says so (ConsentColumnNotice).
var consentHeaders = map[string]bool{
	"opt_in_status": true, "status": true, "consent": true, "opted_in": true,
	"opt_in": true, "optin": true, "whatsapp_consent": true, "subscribed": true,
}

// consentKey spells spaces and hyphens as "_" so "Opt-In Status" matches.
var consentKey = strings.NewReplacer(" ", "_", "-", "_")

// maxNamedColumns caps the column names listed in one notice.
const maxNamedColumns = 5

// ConsentColumnNotice is the import warning for a consent-looking column; kept
// is false when the column fell past the MaxAttrPerRow detail columns read.
func ConsentColumnNotice(column string, kept bool) string {
	if kept {
		return fmt.Sprintf("column %q was kept as a contact detail, not as consent: consent comes only from the consent tick on this import", column)
	}
	return fmt.Sprintf("column %q was ignored (only the first %d detail columns are read), and it is not consent: consent comes only from the consent tick on this import", column, MaxAttrPerRow)
}

// IgnoredColumnsNotice reports rows that had values in detail columns past the
// first MaxAttrPerRow; those values were not imported.
func IgnoredColumnsNotice(rows int, columns []string) string {
	named := strings.Join(quoteAll(columns[:min(len(columns), maxNamedColumns)]), ", ")
	if extra := len(columns) - maxNamedColumns; extra > 0 {
		named += fmt.Sprintf(" and %d more", extra)
	}
	return fmt.Sprintf("%s had values in columns past the first %d detail columns (%s); those values were not imported", counted(rows, "row", "rows"), MaxAttrPerRow, named)
}

// MergedRowsNotice reports rows sharing a phone number, merged into contacts.
func MergedRowsNotice(rows, contacts int) string {
	return fmt.Sprintf("%d rows share a phone number and were merged into %s", rows, counted(contacts, "contact", "contacts"))
}

// FullNotice reports new details not added to contacts that already had
// MaxAttrPerRow details.
func FullNotice(contacts, details int) string {
	return fmt.Sprintf("%s not added to %s %d details", counted(details, "new detail was", "new details were"), counted(contacts, "contact that already has", "contacts that already have"), MaxAttrPerRow)
}

// counted is n followed by the singular or plural phrase.
func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func quoteAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

// CSVImport is a parsed contacts CSV. Skips are the per-row warnings for rows
// left out (each one counts as skipped); Notices are file-level warnings that
// skip nothing.
type CSVImport struct {
	Contacts []Contact
	Skips    []string
	Notices  []string
}

// attrColumn is a CSV column read as an attribute.
type attrColumn struct {
	index int
	key   string
}

// ReadContactsCSV maps an uploaded CSV into contacts. The header row is required;
// one column must be a recognised phone column. The name and tags columns are
// optional (tags: comma or semicolon separated); every OTHER column becomes an
// attribute (e.g. "first_name", "order_id") available as a template variable,
// up to the first MaxAttrPerRow detail columns (see Contact). Each row's phone is
// normalized — invalid/blank phones are skipped with a warning (never silently
// dropped). Duplicate phones within the file merge into one contact (later
// non-empty values win, tags add up). defaultStatus is the opt-in status applied
// to every imported row (Unknown unless the seller attests consent). Notices
// report consent-looking columns, ignored column values and merged rows.
//
// Pure function (no DB) so it's fully unit-tested. The caller persists the result
// via Store.ImportMarketingContacts.
func ReadContactsCSV(r io.Reader, source string, defaultStatus OptInStatus) (CSVImport, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1 // tolerate ragged rows (short rows are handled per-cell)
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return CSVImport{}, fmt.Errorf("could not read CSV: %w", err)
	}
	if len(rows) == 0 {
		return CSVImport{}, errors.New("the file is empty")
	}
	header := rows[0]
	phoneCol, nameCol, tagCol := -1, -1, -1
	for i, h := range header {
		key := strings.ToLower(strings.TrimSpace(h))
		switch {
		case phoneCol < 0 && phoneHeaders[key]:
			phoneCol = i
		case nameCol < 0 && nameHeaders[key]:
			nameCol = i
		case tagCol < 0 && tagHeaders[key]:
			tagCol = i
		}
	}
	if phoneCol < 0 {
		return CSVImport{}, errors.New(`no phone column found — add a header named "phone" (or "mobile"/"number")`)
	}
	if !defaultStatus.Valid() {
		defaultStatus = OptInUnknown
	}

	// The detail columns read: the first MaxAttrPerRow distinct keys, in column order.
	var notices, ignoredNames []string
	var read, ignored []attrColumn
	keys := map[string]bool{}
	for i, h := range header {
		key, _, _ := cleanAttr(h, "")
		if i == phoneCol || i == nameCol || i == tagCol || key == "" {
			continue
		}
		kept := keys[key] || len(keys) < MaxAttrPerRow
		if kept {
			keys[key] = true
			read = append(read, attrColumn{i, key})
		} else {
			ignored = append(ignored, attrColumn{i, key})
			ignoredNames = append(ignoredNames, strings.TrimSpace(h))
		}
		if consentHeaders[consentKey.Replace(strings.ToLower(key))] {
			notices = append(notices, ConsentColumnNotice(strings.TrimSpace(h), kept))
		}
	}

	out := make([]Contact, 0, len(rows)-1)
	seen := make(map[string]int, len(rows)-1) // normalized phone -> index in out
	rowsPerPhone := make(map[string]int, len(rows)-1)
	var warnings []string
	cutRows := 0
	for ri, row := range rows[1:] {
		lineNo := ri + 2 // 1-based, +1 for the header row
		if len(out) >= MaxImportRows {
			warnings = append(warnings, fmt.Sprintf("stopped at the %d-row import limit", MaxImportRows))
			break
		}
		rawPhone := ""
		if phoneCol < len(row) {
			rawPhone = row[phoneCol]
		}
		if strings.TrimSpace(rawPhone) == "" {
			continue // a fully blank phone cell is a blank row — skip quietly
		}
		c := Contact{
			Phone:       rawPhone, // CleanContact normalizes
			OptInStatus: defaultStatus,
			OptInSource: source,
			Attributes:  map[string]string{},
		}
		if nameCol >= 0 && nameCol < len(row) {
			c.Name = row[nameCol]
		}
		if tagCol >= 0 && tagCol < len(row) {
			c.Tags = SplitTags(row[tagCol])
		}
		for _, col := range read {
			if col.index < len(row) {
				if _, val, ok := cleanAttr(col.key, row[col.index]); ok {
					c.Attributes[col.key] = val
				}
			}
		}
		clean, ok := CleanContact(c)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("row %d: skipped — %q is not a valid phone number", lineNo, strings.TrimSpace(rawPhone)))
			continue
		}
		if hasValue(row, ignored) {
			cutRows++
		}
		rowsPerPhone[clean.Phone]++
		if idx, dup := seen[clean.Phone]; dup {
			out[idx] = mergeContact(out[idx], clean)
			continue
		}
		seen[clean.Phone] = len(out)
		out = append(out, clean)
	}
	if cutRows > 0 {
		notices = append(notices, IgnoredColumnsNotice(cutRows, ignoredNames))
	}
	mergedRows, mergedInto := 0, 0
	for _, n := range rowsPerPhone {
		if n > 1 {
			mergedRows += n
			mergedInto++
		}
	}
	if mergedInto > 0 {
		notices = append(notices, MergedRowsNotice(mergedRows, mergedInto))
	}
	return CSVImport{Contacts: out, Skips: warnings, Notices: notices}, nil
}

// hasValue is true when the row has a non-blank cell in any of cols.
func hasValue(row []string, cols []attrColumn) bool {
	for _, col := range cols {
		if col.index < len(row) && strings.TrimSpace(row[col.index]) != "" {
			return true
		}
	}
	return false
}

// mergeContact folds a later CSV row for the same phone into an earlier one: a
// non-empty name and attribute values win, tags add up. Both rows hold only the
// columns ReadContactsCSV reads, so the union stays within MaxAttrPerRow.
func mergeContact(prev, next Contact) Contact {
	if next.Name != "" {
		prev.Name = next.Name
	}
	for k, v := range next.Attributes {
		prev.Attributes[k] = v
	}
	if next.Tags != nil {
		prev.Tags = MergeTags(prev.Tags, next.Tags)
	}
	return prev
}
