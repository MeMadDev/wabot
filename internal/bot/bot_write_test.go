package bot

import (
	"errors"
	"strings"
	"testing"
)

// Embedded Signup's final write sets only the number (and enables the bot):
// an edit saved while the Meta calls ran is kept; another mode's bot is not
// found; a number held by another bot is refused with the generic error; a
// token pasted for the old number is cleared (ES bots use the global token).
func TestConnectBotNumber(t *testing.T) {
	s := knowledgeTestStore(t)
	if err := SetEncryptionKey(strings.Repeat("ef", 32)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = SetEncryptionKey("") })
	ws, botID := knowledgeWorkspace(t, s, "connect")
	edited := BotConfig{ID: botID, Name: "Edited name", SystemPrompt: "edited during connect", Disabled: true, AccessToken: "old-number-token"}
	if _, err := s.SaveInWorkspace(edited, ws); err != nil {
		t.Fatal(err)
	}
	pn := "pn-connect-" + ws[:8]
	if err := s.ConnectBotNumber(ws, VerticalNone, botID, pn); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetInWorkspace(botID, ws)
	if err != nil || got.PhoneNumberID != pn || got.Disabled || got.Name != "Edited name" || got.SystemPrompt != "edited during connect" {
		t.Fatalf("after connect = %+v, %v", got, err)
	}
	if tok, err := s.BotAccessToken(botID); err != nil || tok != "" {
		t.Fatalf("token after ES connect = %q, %v; want cleared", tok, err)
	}
	if err := s.ConnectBotNumber(ws, VerticalPetShop, botID, pn+"-x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other-mode connect = %v, want ErrNotFound", err)
	}
	ws2, bot2 := knowledgeWorkspace(t, s, "connect2")
	if err := s.ConnectBotNumber(ws2, VerticalNone, bot2, pn); !errors.Is(err, ErrNumberUnavailable) {
		t.Fatalf("number held by another workspace's bot = %v, want ErrNumberUnavailable", err)
	}
	if _, err := s.SaveInWorkspace(BotConfig{ID: bot2, Name: "connect2", SystemPrompt: "x", PhoneNumberID: pn}, ws2); !errors.Is(err, ErrNumberUnavailable) {
		t.Fatalf("save with a held number = %v, want ErrNumberUnavailable", err)
	}
}
