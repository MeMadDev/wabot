package payment

import (
	"context"
	"testing"
)

func TestDummyCreateIntent(t *testing.T) {
	in, err := Dummy{}.CreateIntent(context.Background(), Order{Ref: "abc", Amount: 50000, Currency: "INR"})
	if err != nil {
		t.Fatal(err)
	}
	if in.Provider != "dummy" || in.Ref != "abc" || in.Amount != 50000 {
		t.Errorf("unexpected intent: %+v", in)
	}
}

func TestDummyVerify(t *testing.T) {
	ok, _ := Dummy{}.Verify(context.Background(), "abc", map[string]any{"outcome": "success"})
	if !ok.Paid {
		t.Error("success outcome should be paid")
	}
	fail, _ := Dummy{}.Verify(context.Background(), "abc", map[string]any{"outcome": "fail"})
	if fail.Paid {
		t.Error("fail outcome should not be paid")
	}
	// Default (no outcome) is treated as success.
	def, _ := Dummy{}.Verify(context.Background(), "abc", nil)
	if !def.Paid {
		t.Error("default should be paid")
	}
}

func TestNewFallsBackToDummy(t *testing.T) {
	if New("nonexistent").Name() != "dummy" {
		t.Error("unknown provider should fall back to dummy")
	}
}
