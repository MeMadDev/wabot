package marketing

import (
	"fmt"
	"strings"
	"testing"
)

// Import notices count with "1 row" / "2 rows", never "1 rows".
func TestImportNoticesSingularAndPlural(t *testing.T) {
	cols := []string{"extra"}
	for _, tc := range []struct{ got, want string }{
		{IgnoredColumnsNotice(1, cols), fmt.Sprintf(`1 row had values in columns past the first %d detail columns ("extra"); those values were not imported`, MaxAttrPerRow)},
		{IgnoredColumnsNotice(3, cols), fmt.Sprintf(`3 rows had values in columns past the first %d detail columns ("extra"); those values were not imported`, MaxAttrPerRow)},
		{MergedRowsNotice(2, 1), "2 rows share a phone number and were merged into 1 contact"},
		{MergedRowsNotice(5, 2), "5 rows share a phone number and were merged into 2 contacts"},
		{FullNotice(1, 1), fmt.Sprintf("1 new detail was not added to 1 contact that already has %d details", MaxAttrPerRow)},
		{FullNotice(2, 3), fmt.Sprintf("3 new details were not added to 2 contacts that already have %d details", MaxAttrPerRow)},
		{FullNotice(1, 4), fmt.Sprintf("4 new details were not added to 1 contact that already has %d details", MaxAttrPerRow)},
	} {
		if tc.got != tc.want {
			t.Errorf("got  %q\nwant %q", tc.got, tc.want)
		}
	}
}

// A file whose only repeated phone appears twice reads "merged into 1 contact".
func TestReadContactsCSVMergedIntoOneContact(t *testing.T) {
	p, err := ReadContactsCSV(strings.NewReader("phone\n9822210071\n9822210071\n"), SourceImport, OptInUnknown)
	if err != nil {
		t.Fatal(err)
	}
	want := "2 rows share a phone number and were merged into 1 contact"
	if len(p.Notices) != 1 || p.Notices[0] != want {
		t.Fatalf("notices = %q, want [%q]", p.Notices, want)
	}
}
