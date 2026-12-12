package marketing

import "strings"

// SplitTags reads one CSV "tags" cell: comma or semicolon separated, each tag
// trimmed and capped, blanks and repeats dropped, at most MaxTags.
func SplitTags(cell string) []string {
	return MergeTags(nil, strings.FieldsFunc(cell, func(r rune) bool { return r == ',' || r == ';' }))
}

// MergeTags is have plus every tag of add not already in it, in first-seen
// order, each trimmed and capped, blanks dropped, at most MaxTags. Tags match
// exactly (the audience filter compares them exactly).
func MergeTags(have, add []string) []string {
	out := make([]string, 0, len(have)+len(add))
	seen := make(map[string]bool, len(have)+len(add))
	for _, t := range append(append([]string{}, have...), add...) {
		t = capString(strings.TrimSpace(t), MaxTag)
		if t == "" || seen[t] {
			continue
		}
		if len(out) >= MaxTags {
			break
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// boundTags cleans a contact's tags like MergeTags, but keeps nil as nil: "no
// tags sent" must stay distinct from "clear them".
func boundTags(in []string) []string {
	if in == nil {
		return nil
	}
	return MergeTags(nil, in)
}
