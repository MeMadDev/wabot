package marketing

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSplitTags(t *testing.T) {
	got := SplitTags(" bulk, vip;bulk ;; ,Diwali ")
	if want := []string{"bulk", "vip", "Diwali"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitTags = %q, want %q", got, want)
	}
	if got := SplitTags("  "); len(got) != 0 {
		t.Fatalf("blank cell = %q, want none", got)
	}
}

func TestMergeTagsKeepsOrderAndCap(t *testing.T) {
	if got := MergeTags([]string{"vip", "diwali"}, []string{"bulk", "vip"}); !reflect.DeepEqual(got, []string{"vip", "diwali", "bulk"}) {
		t.Fatalf("MergeTags = %q", got)
	}
	var many []string
	for i := 0; i < MaxTags+5; i++ {
		many = append(many, strings.Repeat("t", i+1))
	}
	if got := MergeTags([]string{"keep"}, many); len(got) != MaxTags || got[0] != "keep" {
		t.Fatalf("cap: len=%d first=%q", len(got), got[0])
	}
}

// nil tags ("not sent") must survive cleaning so a save keeps the stored tags;
// an empty list ("clear them") must stay non-nil.
func TestCleanContactKeepsNilTagsDistinct(t *testing.T) {
	c, _ := CleanContact(Contact{Phone: "9876543210"})
	if c.Tags != nil {
		t.Fatalf("nil tags became %#v", c.Tags)
	}
	c, _ = CleanContact(Contact{Phone: "9876543210", Tags: []string{}})
	if c.Tags == nil {
		t.Fatal("empty tags became nil")
	}
	c, _ = CleanContact(Contact{Phone: "9876543210", Tags: []string{"vip", " vip "}})
	if !reflect.DeepEqual(c.Tags, []string{"vip"}) {
		t.Fatalf("repeated tag = %q", c.Tags)
	}
}

// QA 2026-12-12: a "tags" column was stored as an attribute. It maps to tags
// (comma or semicolon, trimmed, deduped); duplicate phones merge their rows.
func TestReadContactsCSVTagsColumn(t *testing.T) {
	in := "phone,name,branch,Tags\n" +
		"9822210001,Kavya NoBranch,Indirapuram,\"bulk, vip;bulk\"\n" +
		"9822210002,Meena,,\n" +
		"9822210001,,Noida,diwali\n"
	p, err := ReadContactsCSV(strings.NewReader(in), SourceImport, OptInUnknown)
	cs, warnings := p.Contacts, p.Skips
	if err != nil || len(warnings) != 0 || len(cs) != 2 {
		t.Fatalf("parse = %+v %v %v", cs, warnings, err)
	}
	kavya, meena := cs[0], cs[1]
	if !reflect.DeepEqual(kavya.Tags, []string{"bulk", "vip", "diwali"}) {
		t.Errorf("tags = %q", kavya.Tags)
	}
	if !reflect.DeepEqual(kavya.Attributes, map[string]string{"branch": "Noida"}) {
		t.Errorf("attributes = %v (tags must never be an attribute)", kavya.Attributes)
	}
	if kavya.Name != "Kavya NoBranch" {
		t.Errorf("a blank name on the later row erased the name: %q", kavya.Name)
	}
	if len(meena.Tags) != 0 || len(meena.Attributes) != 0 {
		t.Errorf("blank cells = %+v", meena)
	}
	// "tag" is accepted too.
	p, _ = ReadContactsCSV(strings.NewReader("phone,tag\n9822210003,vip\n"), SourceImport, OptInUnknown)
	cs = p.Contacts
	if len(cs) != 1 || !reflect.DeepEqual(cs[0].Tags, []string{"vip"}) || len(cs[0].Attributes) != 0 {
		t.Errorf("tag column = %+v", cs)
	}
}

// Duplicate rows for one phone never merge past MaxAttrPerRow: only the first
// MaxAttrPerRow detail columns are read, and a later row updates their values.
func TestReadContactsCSVDuplicateRowsAttrCap(t *testing.T) {
	var head, row1, row2 []string
	for i := 0; i < MaxAttrPerRow; i++ {
		head = append(head, fmt.Sprintf("a%02d", i))
		row1 = append(row1, "1")
		row2 = append(row2, map[bool]string{true: "2", false: ""}[i == 0])
	}
	for i := 0; i < MaxAttrPerRow-1; i++ { // the later row holds 30 values: a00 + 29 new keys
		head = append(head, fmt.Sprintf("b%02d", i))
		row1 = append(row1, "")
		row2 = append(row2, "2")
	}
	in := "phone," + strings.Join(head, ",") + "\n9822210001," + strings.Join(row1, ",") + "\n9822210001," + strings.Join(row2, ",") + "\n"
	p, err := ReadContactsCSV(strings.NewReader(in), SourceImport, OptInUnknown)
	cs := p.Contacts
	if err != nil || len(cs) != 1 {
		t.Fatalf("parse = %v %v", cs, err)
	}
	a := cs[0].Attributes
	if len(a) != MaxAttrPerRow || a["a00"] != "2" {
		t.Fatalf("merged %d keys, a00=%q", len(a), a["a00"])
	}
	for k := range a {
		if !strings.HasPrefix(k, "a") {
			t.Fatalf("a later row's new key %q took a first-row slot", k)
		}
	}
}
