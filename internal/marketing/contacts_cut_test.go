package marketing

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// A contact with more than MaxAttrPerRow attributes keeps the same keys every
// time: the first MaxAttrPerRow in sorted key order.
func TestBoundAttrsCutIsSorted(t *testing.T) {
	in := map[string]string{}
	want := map[string]string{}
	for i := 0; i < MaxAttrPerRow+15; i++ {
		k := fmt.Sprintf("k%02d", i)
		in[k] = "v"
		if i < MaxAttrPerRow {
			want[k] = "v"
		}
	}
	for run := 0; run < 50; run++ {
		if got := boundAttrs(in); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d kept %d keys, not k00..k%02d: %v", run, len(got), MaxAttrPerRow-1, got)
		}
	}
	// Blank keys and values do not take a slot.
	in[""] = "v"
	in["a_blank"] = "  "
	if got := boundAttrs(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("blanks took a slot: %v", got)
	}
}

// A CSV import reads the first MaxAttrPerRow detail columns in column order:
// with columns named in reverse, the first columns are kept, not the first in
// sorted order, and a read column left blank on a row still holds its slot.
func TestReadContactsCSVCutsInColumnOrder(t *testing.T) {
	n := MaxAttrPerRow + 5
	header, row := []string{"phone", "skipme"}, []string{"9822210041", ""}
	want := map[string]string{}
	for i := n - 1; i >= 0; i-- {
		k := fmt.Sprintf("c%02d", i)
		header, row = append(header, k), append(row, "v")
		if len(want) < MaxAttrPerRow-1 { // "skipme" is the first read column
			want[k] = "v"
		}
	}
	csv := strings.Join(header, ",") + "\n" + strings.Join(row, ",") + "\n"
	for run := 0; run < 20; run++ {
		p, err := ReadContactsCSV(strings.NewReader(csv), SourceImport, OptInUnknown)
		cs := p.Contacts
		if err != nil || len(cs) != 1 {
			t.Fatalf("parse = %v %v", cs, err)
		}
		if !reflect.DeepEqual(cs[0].Attributes, want) {
			t.Fatalf("run %d kept %v", run, cs[0].Attributes)
		}
	}
}

func TestReadContactsCSVConsentColumnNotice(t *testing.T) {
	in := "Phone,Opt-In Status,consent,STATUS,opted in,opt in,OptIn,WhatsApp Consent,subscribed,notes,order_status\n" +
		"9822210051,yes,yes,active,yes,y,y,y,y,x,paid\n"
	p, err := ReadContactsCSV(strings.NewReader(in), SourceImport, OptInUnknown)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, col := range []string{"Opt-In Status", "consent", "STATUS", "opted in", "opt in", "OptIn", "WhatsApp Consent", "subscribed"} {
		want = append(want, ConsentColumnNotice(col, true))
	}
	if !reflect.DeepEqual(p.Notices, want) || len(p.Skips) != 0 {
		t.Fatalf("notices = %q, skips = %q", p.Notices, p.Skips)
	}
	c := p.Contacts[0]
	if c.OptInStatus != OptInUnknown || c.Attributes["STATUS"] != "active" || c.Attributes["consent"] != "yes" {
		t.Fatalf("contact = %+v", c)
	}
	if got := ConsentColumnNotice("Status", true); got != `column "Status" was kept as a contact detail, not as consent: consent comes only from the consent tick on this import` {
		t.Fatalf("kept notice = %q", got)
	}
	p, _ = ReadContactsCSV(strings.NewReader("phone,notes\n9822210051,x\n"), SourceImport, OptInUnknown)
	if len(p.Notices) != 0 {
		t.Fatalf("notices without a consent column = %q", p.Notices)
	}
}

// detailHeader is "phone" then n detail columns d00.. and the extra columns.
func detailCSV(n int, extra []string, rows ...[]string) string {
	head := []string{"phone"}
	for i := 0; i < n; i++ {
		head = append(head, fmt.Sprintf("d%02d", i))
	}
	lines := []string{strings.Join(append(head, extra...), ",")}
	for _, r := range rows {
		lines = append(lines, strings.Join(r, ","))
	}
	return strings.Join(lines, "\n") + "\n"
}

// row is a phone, n "v" detail cells, then the extra cells.
func detailRow(phone string, n int, extra ...string) []string {
	r := []string{phone}
	for i := 0; i < n; i++ {
		r = append(r, "v")
	}
	return append(r, extra...)
}

// A consent column past the first MaxAttrPerRow detail columns is ignored, and
// the notice says so; rows with values in ignored columns are reported once.
func TestReadContactsCSVIgnoredColumns(t *testing.T) {
	extra := []string{"Status", "e1", "e2", "e3", "e4", "e5", "e6"}
	in := detailCSV(MaxAttrPerRow, extra,
		detailRow("9822210061", MaxAttrPerRow, "yes", "", "", "", "", "", ""),
		detailRow("9822210062", MaxAttrPerRow, "", "", "", "", "", "", "x"),
		detailRow("9822210063", MaxAttrPerRow, "", "", "", "", "", "", ""),
		detailRow("12", MaxAttrPerRow, "yes", "", "", "", "", "", ""))
	p, err := ReadContactsCSV(strings.NewReader(in), SourceImport, OptInUnknown)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{ConsentColumnNotice("Status", false), IgnoredColumnsNotice(2, extra)}
	if !reflect.DeepEqual(p.Notices, want) || len(p.Skips) != 1 {
		t.Fatalf("notices = %q skips = %q", p.Notices, p.Skips)
	}
	if !strings.Contains(want[1], `"e4" and 2 more`) || strings.Contains(want[1], `"e5"`) ||
		!strings.HasPrefix(want[1], "2 rows had values") || !strings.Contains(want[0], "was ignored") {
		t.Fatalf("notice text = %q", want)
	}
	for _, c := range p.Contacts {
		if len(c.Attributes) != MaxAttrPerRow || c.Attributes["Status"] != "" {
			t.Fatalf("contact %s attributes = %v", c.Phone, c.Attributes)
		}
	}
	// No value past the cut: no ignored-columns notice, only the consent one.
	p, _ = ReadContactsCSV(strings.NewReader(detailCSV(MaxAttrPerRow, extra[:1],
		detailRow("9822210061", MaxAttrPerRow, ""))), SourceImport, OptInUnknown)
	if !reflect.DeepEqual(p.Notices, want[:1]) {
		t.Fatalf("blank ignored cells: notices = %q", p.Notices)
	}
}

// Rows sharing a phone are reported as "N rows merged into M contacts".
func TestReadContactsCSVMergedRowsNotice(t *testing.T) {
	in := "phone,name\n9822210071,A\n+91 98222 10071,A2\n9822210072,B\n9822210071,A3\n9822210072,B2\n9822210073,C\n"
	p, err := ReadContactsCSV(strings.NewReader(in), SourceImport, OptInUnknown)
	if err != nil || len(p.Contacts) != 3 {
		t.Fatalf("parse = %v %v", p.Contacts, err)
	}
	if want := []string{MergedRowsNotice(5, 2)}; !reflect.DeepEqual(p.Notices, want) {
		t.Fatalf("notices = %q, want %q", p.Notices, want)
	}
	p, _ = ReadContactsCSV(strings.NewReader("phone\n9822210071\n9822210072\n"), SourceImport, OptInUnknown)
	if len(p.Notices) != 0 {
		t.Fatalf("no repeats: notices = %q", p.Notices)
	}
}
