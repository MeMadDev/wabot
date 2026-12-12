package marketing

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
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

// ParseContactsCSV maps an uploaded CSV into contacts. The header row is required;
// one column must be a recognised phone column. The name and tags columns are
// optional (tags: comma or semicolon separated); every OTHER column becomes an
// attribute (e.g. "first_name", "order_id") available as a template variable.
// Each row's phone is normalized — invalid/blank phones are skipped with a warning
// (never silently dropped). Duplicate phones within the file merge into one
// contact (later non-empty values win, tags add up). defaultStatus is the opt-in
// status applied to every imported row (Unknown unless the seller attests consent).
//
// Pure function (no DB) so it's fully unit-tested. The caller persists the result
// via Store.ImportMarketingContacts.
func ParseContactsCSV(r io.Reader, source string, defaultStatus OptInStatus) ([]Contact, []string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1 // tolerate ragged rows (short rows are handled per-cell)
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("could not read CSV: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil, errors.New("the file is empty")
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
		return nil, nil, errors.New(`no phone column found — add a header named "phone" (or "mobile"/"number")`)
	}
	if !defaultStatus.Valid() {
		defaultStatus = OptInUnknown
	}

	out := make([]Contact, 0, len(rows)-1)
	seen := make(map[string]int, len(rows)-1) // normalized phone -> index in out
	var warnings []string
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
		for i, h := range header {
			if i == phoneCol || i == nameCol || i == tagCol || i >= len(row) {
				continue
			}
			key := strings.TrimSpace(h)
			val := strings.TrimSpace(row[i])
			if key == "" || val == "" {
				continue
			}
			c.Attributes[key] = val
		}
		clean, ok := CleanContact(c)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("row %d: skipped — %q is not a valid phone number", lineNo, strings.TrimSpace(rawPhone)))
			continue
		}
		if idx, dup := seen[clean.Phone]; dup {
			out[idx] = mergeContact(out[idx], clean)
			continue
		}
		seen[clean.Phone] = len(out)
		out = append(out, clean)
	}
	return out, warnings, nil
}

// mergeContact folds a later CSV row for the same phone into an earlier one: a
// non-empty name and attribute values win, tags add up. New attribute keys (in
// key order) only fill the slots left under MaxAttrPerRow.
func mergeContact(prev, next Contact) Contact {
	if next.Name != "" {
		prev.Name = next.Name
	}
	keys := make([]string, 0, len(next.Attributes))
	for k := range next.Attributes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, had := prev.Attributes[k]; had || len(prev.Attributes) < MaxAttrPerRow {
			prev.Attributes[k] = next.Attributes[k]
		}
	}
	if next.Tags != nil {
		prev.Tags = MergeTags(prev.Tags, next.Tags)
	}
	return prev
}
