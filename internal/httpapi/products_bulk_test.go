package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

// countingStore wraps fakeStore to record bulk writes — proving all-or-nothing
// validation never lets a partial batch reach the data layer.
type countingStore struct {
	*fakeStore
	saved []bot.Product
}

func (c *countingStore) SaveProductInWorkspace(wsID, _ string, p bot.Product) (bot.Product, error) {
	c.saved = append(c.saved, p)
	p.ID = int64(len(c.saved))
	return p, nil
}

func bulkReq(t *testing.T, wsID, body string) (*Server, *countingStore, *httptest.ResponseRecorder) {
	t.Helper()
	cs := &countingStore{fakeStore: &fakeStore{}}
	s := quietServer(cs.fakeStore)
	s.store = cs
	w := httptest.NewRecorder()
	s.bulkSaveProducts(w, reqWithParams(http.MethodPost, nil, wsID, body))
	return s, cs, w
}

func TestBulkProductsHappyPath(t *testing.T) {
	body := `{"products":[
		{"name":"Paneer Tikka","price":"₹249","category":"Starters","description":"Smoky","kind":"product"},
		{"name":"Hair Spa","price":"","kind":"service","id":999},
		{"name":"Chai","price":"From ₹20","kind":"weird"}
	]}`
	_, cs, w := bulkReq(t, "wsA", body)
	if w.Code != http.StatusOK {
		t.Fatalf("= %d, want 200 (%s)", w.Code, w.Body.String())
	}
	if len(cs.saved) != 3 {
		t.Fatalf("want 3 rows written, got %d", len(cs.saved))
	}
	// The owner's FINAL strings are stored verbatim — including an empty price
	// (unreadable → owner left it blank) and a free-form "From ₹20".
	if cs.saved[0].Price != "₹249" || cs.saved[1].Price != "" || cs.saved[2].Price != "From ₹20" {
		t.Errorf("prices must be stored as the owner's strings: %+v", cs.saved)
	}
	// Insert-only: a client-sent id must never turn into an update.
	if cs.saved[1].ID != 0 {
		t.Errorf("bulk row reached the store with id %d — must be 0 (insert)", cs.saved[1].ID)
	}
	// Kind normalized; rows forced active.
	if cs.saved[1].Kind != "service" || cs.saved[2].Kind != "product" || !cs.saved[0].Active {
		t.Errorf("kind/active normalization wrong: %+v", cs.saved)
	}
	var resp struct {
		Count    int           `json:"count"`
		Products []bot.Product `json:"products"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Count != 3 || len(resp.Products) != 3 {
		t.Errorf("response shape wrong: %s (err=%v)", w.Body.String(), err)
	}
}

// TestBulkProductsSanitizesFields: defense-in-depth — angle brackets and control
// chars are stripped at the WRITE (not just at scan ingest), and the price is
// never altered into a different value.
func TestBulkProductsSanitizesFields(t *testing.T) {
	body := "{\"products\":[{\"name\":\"  <script>alert(1)</script>Kurti  \",\"price\":\"\\u0007₹1,299\",\"category\":\"<b>Sale</b>\",\"description\":\"line1\\nline2<img>\"}]}"
	_, cs, w := bulkReq(t, "wsA", body)
	if w.Code != http.StatusOK {
		t.Fatalf("= %d, want 200 (%s)", w.Code, w.Body.String())
	}
	if len(cs.saved) != 1 {
		t.Fatalf("want 1 row, got %d", len(cs.saved))
	}
	p := cs.saved[0]
	if strings.ContainsAny(p.Name+p.Category+p.Description, "<>") {
		t.Errorf("angle brackets not stripped: %+v", p)
	}
	if p.Name != "scriptalert(1)/scriptKurti" {
		t.Errorf("name sanitize/trim wrong: %q", p.Name)
	}
	// Price: control char removed, the number itself is untouched (no fabrication).
	if p.Price != "₹1,299" {
		t.Errorf("price must keep its exact value after control-char strip: %q", p.Price)
	}
	if p.Description != "line1\nline2img" { // newline kept, tags stripped
		t.Errorf("description sanitize wrong: %q", p.Description)
	}
}

// TestBulkProductsAllOrNothing: one bad row rejects the whole batch with the
// failing indexes, and NOTHING is written.
func TestBulkProductsAllOrNothing(t *testing.T) {
	body := fmt.Sprintf(`{"products":[
		{"name":"Good","price":"₹10"},
		{"name":"","price":"₹20"},
		{"name":%q,"price":"₹30"}
	]}`, strings.Repeat("n", 300))
	_, cs, w := bulkReq(t, "wsA", body)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("= %d, want 400 (%s)", w.Code, w.Body.String())
	}
	if len(cs.saved) != 0 {
		t.Fatalf("invalid batch must write NOTHING, wrote %d", len(cs.saved))
	}
	var resp struct {
		Rows []bulkRowError `json:"rows"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || len(resp.Rows) != 2 {
		t.Fatalf("want 2 row errors, got %s", w.Body.String())
	}
	if resp.Rows[0].Index != 1 || resp.Rows[1].Index != 2 {
		t.Errorf("row error indexes wrong: %+v", resp.Rows)
	}
}

func TestBulkProductsLimits(t *testing.T) {
	t.Run("empty batch", func(t *testing.T) {
		_, _, w := bulkReq(t, "wsA", `{"products":[]}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("= %d, want 400", w.Code)
		}
	})
	t.Run("batch cap", func(t *testing.T) {
		rows := make([]string, maxBulkProducts+1)
		for i := range rows {
			rows[i] = fmt.Sprintf(`{"name":"p%d"}`, i)
		}
		_, cs, w := bulkReq(t, "wsA", `{"products":[`+strings.Join(rows, ",")+`]}`)
		if w.Code != http.StatusBadRequest || len(cs.saved) != 0 {
			t.Fatalf("over-cap batch = %d (saved %d), want 400 and 0 writes", w.Code, len(cs.saved))
		}
	})
	t.Run("no workspace", func(t *testing.T) {
		_, _, w := bulkReq(t, "", `{"products":[{"name":"x"}]}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("= %d, want 400", w.Code)
		}
	})
	t.Run("field caps", func(t *testing.T) {
		long := strings.Repeat("d", maxBulkDescriptionRunes+1)
		_, cs, w := bulkReq(t, "wsA", `{"products":[{"name":"x","description":"`+long+`"}]}`)
		if w.Code != http.StatusBadRequest || len(cs.saved) != 0 {
			t.Fatalf("over-long description = %d (saved %d), want 400 and 0 writes", w.Code, len(cs.saved))
		}
	})
}
