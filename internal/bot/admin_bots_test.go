package bot

import (
	"errors"
	"strings"
	"testing"
)

// The 409 for pausing Meera names her by the one bot-id constant.
func TestPauseRefusedNamesMeera(t *testing.T) {
	err := checkAdminPause(MeeraBotID, true)
	if !errors.Is(err, ErrPauseRefused) {
		t.Fatalf("pause Meera: err=%v, want ErrPauseRefused", err)
	}
	if want := "Meera (" + MeeraBotID + ")"; !strings.Contains(err.Error(), want) {
		t.Fatalf("message %q does not name %q", err.Error(), want)
	}
	if err := checkAdminPause(MeeraBotID, false); err != nil {
		t.Fatalf("resume Meera: err=%v, want nil", err)
	}
}
