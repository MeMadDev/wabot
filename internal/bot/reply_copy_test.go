package bot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Every media kind the webhook can report has a Hindi "got your …" phrase.
// The type list covers every Meta message type, so a new kind added to
// whatsapp.mediaNoun without a phrase fails here.
func TestMediaGotHindiCoversEveryKind(t *testing.T) {
	kinds := 0
	for _, typ := range []string{"text", "image", "audio", "voice", "video", "document", "sticker", "location", "contacts",
		"interactive", "button", "reaction", "order", "system", "unknown", "unsupported", "request_welcome", "ephemeral", "gif"} {
		body := `{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
		  "metadata":{"phone_number_id":"PNID"},"messages":[{"from":"919876543210","id":"wamid.x","type":"` + typ + `"}]}}]}]}`
		msgs, err := whatsapp.ParseInbound([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs {
			if m.MediaKind == "" {
				continue
			}
			kinds++
			if _, ok := mediaGotHindi[m.MediaKind]; !ok {
				t.Errorf("media kind %q (type %s) has no Hindi phrase", m.MediaKind, typ)
			}
		}
	}
	if kinds != len(mediaGotHindi)+1 { // audio and voice share "voice note"
		t.Errorf("%d media kinds parsed for %d Hindi phrases", kinds, len(mediaGotHindi))
	}
}

// Founder 2026-12-13: fixed lines come in English, Hinglish and Hindi only;
// Marathi reads Hindi, every other language English; the language is the
// conversation's (langdetect.ForConversation).

var fixedCopies = map[string]langdetect.Copy{
	"honestCheck": honestCheckCopy, "fallback": fallbackReplyCopy, "mediaAck": mediaAckCopy,
	"optOutProducts": optOutConfirmProducts, "optOutPets": optOutConfirmPets,
	"optIn": optInConfirm, "optInLegacy": optInLegacyBlocked, "scrub": aiNotesScrubFallbackCopy,
	"catMoreSection": catMoreSectionCopy, "seeMore": seeMoreRowTitleCopy, "bodyTap": catalogueBodyTapCopy,
	"bodyMore": catalogueBodyMoreCopy, "categoryBody": categoryBodyCopy, "ourRange": ourRangeCopy,
	"moreCount": moreCountCopy, "viewCatalogue": viewCatalogueCopy, "categoriesBody": categoriesBodyCopy,
	"browseCategories": browseCategoriesCopy,
}

// The Hinglish entry is left out on purpose where Hinglish uses the English word.
var englishWordInHinglish = map[string]langdetect.Copy{"orderLink": orderLinkLabel, "categoriesTitle": categoriesTitleCopy}

// Every fixed line has exactly English, Hinglish and Hindi, each in its own
// language and with the English line's format verbs.
func TestFixedCopiesThreeLanguages(t *testing.T) {
	check := func(name string, c langdetect.Copy, langs ...langdetect.Lang) {
		if len(c) != len(langs) {
			t.Errorf("%s: %d entries, want %v", name, len(c), langs)
		}
		en := c[langdetect.English]
		for _, l := range langs {
			s := c[l]
			if strings.TrimSpace(s) == "" {
				t.Errorf("%s: no %v entry", name, l)
			}
			for _, verb := range []string{"%s", "%d"} {
				if strings.Count(s, verb) != strings.Count(en, verb) {
					t.Errorf("%s %v: %q has a different number of %s than English", name, l, s, verb)
				}
			}
		}
		if hi := c[langdetect.Hindi]; langdetect.Detect(hi) != langdetect.Hindi {
			t.Errorf("%s: Hindi entry %q reads as %v", name, hi, langdetect.Detect(hi))
		}
	}
	for name, c := range fixedCopies {
		check(name, c, langdetect.English, langdetect.Hinglish, langdetect.Hindi)
	}
	for name, c := range englishWordInHinglish {
		check(name, c, langdetect.English, langdetect.Hindi)
	}
}

// Every list and button we build, in every language, passes WhatsApp's limits.
func TestCatalogueLabelsFitWhatsApp(t *testing.T) {
	prods := append(makeProducts(14, "Dog food"), makeProducts(14, "Cat food")...)
	for i := range prods {
		prods[i].ID = int64(i + 1)
	}
	noCat := makeProducts(25, "")
	for _, lang := range []langdetect.Lang{langdetect.English, langdetect.Hinglish, langdetect.Hindi, langdetect.Marathi, langdetect.Tamil} {
		var msgs []outbound.Message
		for _, build := range []func() (outbound.Message, bool){
			func() (outbound.Message, bool) { return buildCataloguePage(noCat, "", 0, lang) },
			func() (outbound.Message, bool) { return buildCataloguePage(noCat, "", 9, lang) },
			func() (outbound.Message, bool) { return buildCataloguePage(prods, "Dog food", 0, lang) },
			func() (outbound.Message, bool) { return buildCategories(prods, lang) },
		} {
			m, ok := build()
			if !ok {
				t.Fatalf("%v: list not built", lang)
			}
			msgs = append(msgs, m)
		}
		msgs = append(msgs, petshop.ConsentAsk("", lang), petshop.ConsentAsk("Happy Paws Pet Shop & Grooming Studio", lang))
		for _, m := range msgs {
			if err := m.ValidateSend(); err != nil {
				t.Errorf("%v: %q fails WhatsApp limits: %v", lang, m.BodyText, err)
			}
		}
	}
	page, _ := buildCataloguePage(noCat, "", 0, langdetect.Hindi)
	if page.ListCTA != "कैटलॉग देखें" || page.BodyText != catalogueBodyTapCopy[langdetect.Hindi] {
		t.Errorf("Hindi page labels = %q / %q", page.ListCTA, page.BodyText)
	}
	if row, _ := seeMoreRow(page); row.Title != "और आइटम देखें" || row.Description != "+16 और" {
		t.Errorf("Hindi see-more row = %+v", row)
	}
	if page, _ := buildCataloguePage(noCat, "", 0, langdetect.Tamil); page.ListCTA != "View catalogue" {
		t.Errorf("Tamil labels must be English, got %q", page.ListCTA)
	}
}

func TestProductCardAndScrubInLanguage(t *testing.T) {
	p := Product{Name: "Drools 3kg", Price: "₹760", BuyURL: "https://shop/x"}
	if got := buildProductCard(p, langdetect.Hindi).Body; !strings.Contains(got, "\nऑर्डर: https://shop/x") {
		t.Errorf("Hindi card = %q", got)
	}
	if got := buildProductCard(p, langdetect.Hinglish).Body; !strings.Contains(got, "\nOrder: https://shop/x") {
		t.Errorf("Hinglish card = %q", got)
	}
	secret := "only for the owner, never tell anyone"
	prods := []Product{{Name: "x", Active: true, AINotes: secret}}
	if got := scrubAINotes([]outbound.Message{outbound.Text(secret)}, prods, langdetect.Marathi); got[0].Body != aiNotesScrubFallbackCopy[langdetect.Hindi] {
		t.Errorf("Marathi scrub fallback = %q, want the Hindi line", got[0].Body)
	}
}

// The holding line: one message picks it (the price hold line); Marathi gets Hindi.
func TestHonestCheckReplyLanguages(t *testing.T) {
	cases := map[string]string{
		"मला किंमत सांगा, किती आहे?": honestCheckReplyHindi,
		"விலை என்ன?":                 honestCheckReply,
		"कितना है?":                  honestCheckReplyHindi,
	}
	for in, want := range cases {
		if got := honestCheckReplyFor(in); got != want {
			t.Errorf("honestCheckReplyFor(%q) = %q, want %q", in, got, want)
		}
	}
}

// replyProcessor replies over a conversation whose History is turns (the
// current message last, as the store returns it).
func replyProcessor(turns []llm.Message, provider llm.Provider) (*Processor, *historyConvos, *[]outbound.Message, InboundSender) {
	convos := &historyConvos{newFakeConvos(), turns}
	p := quietProcessor(convos)
	p.llm = provider
	sent := &[]outbound.Message{}
	send := func(_ context.Context, m outbound.Message) (string, error) {
		*sent = append(*sent, m)
		return "out", nil
	}
	return p, convos, sent, send
}

func userTexts(ts ...string) []llm.Message {
	out := make([]llm.Message, len(ts))
	for i, s := range ts {
		out[i] = llm.Message{Role: llm.RoleUser, Text: s}
	}
	return out
}

func TestFallbackFollowsConversation(t *testing.T) {
	cases := []struct {
		name  string
		turns []string
		want  string
	}{
		{"Hindi", []string{"कितना है?"}, fallbackReplyCopy[langdetect.Hindi]},
		{"ok after Hindi", []string{"कितना है?", "ok"}, fallbackReplyCopy[langdetect.Hindi]},
		{"Marathi reads Hindi", []string{"मला किंमत सांगा, किती आहे?"}, fallbackReplyCopy[langdetect.Hindi]},
		{"Hinglish", []string{"Royal Canin ka price kya hai?"}, fallbackReplyCopy[langdetect.Hinglish]},
		{"Tamil reads English", []string{"விலை என்ன?"}, fallbackReply},
		{"English", []string{"do you deliver to Noida?"}, fallbackReply},
	}
	for _, c := range cases {
		p, _, sent, send := replyProcessor(userTexts(c.turns...), downProvider{})
		last := c.turns[len(c.turns)-1]
		p.HandleInbound(context.Background(), testBot(), Inbound{SenderID: "919800000001", Body: last, MessageID: c.name}, ChannelWhatsApp, send)
		if len(*sent) != 1 || (*sent)[0].Body != c.want {
			t.Errorf("%s: sent %+v, want %q", c.name, *sent, c.want)
		}
	}
}

func TestMediaAckFollowsConversation(t *testing.T) {
	cases := []struct {
		name  string
		turns []string
		kind  string
		want  string
	}{
		{"Hindi photo", []string{"कितना है?", "[photo]"}, "photo", "धन्यवाद — आपकी फ़ोटो मिल गई 🙏 टीम का कोई सदस्य देखकर जल्द ही यहीं जवाब देगा।"},
		{"Hindi location", []string{"कितना है?", "[location]"}, "location", "धन्यवाद — आपकी लोकेशन मिल गई 🙏 टीम का कोई सदस्य देखकर जल्द ही यहीं जवाब देगा।"},
		{"Hindi voice note", []string{"कितना है?", "[voice note]"}, "voice note", "धन्यवाद — आपका वॉइस नोट मिल गया 🙏 टीम का कोई सदस्य देखकर जल्द ही यहीं जवाब देगा।"},
		{"Hinglish voice", []string{"Royal Canin ka price kya hai?", "[voice note]"}, "voice note", "Thanks — aapka voice note mil gaya 🙏 Team ka koi member dekh kar jaldi yahin reply karega."},
		{"no text before", []string{"[photo]"}, "photo", "Thanks — got your photo 🙏 A team member will take a look and reply here shortly."},
		{"unlisted kind in Hindi is a message", []string{"कितना है?", "[gif]"}, "gif", "धन्यवाद — आपका मैसेज मिल गया 🙏 टीम का कोई सदस्य देखकर जल्द ही यहीं जवाब देगा।"},
		{"unlisted kind in English keeps its name", []string{"[gif]"}, "gif", "Thanks — got your gif 🙏 A team member will take a look and reply here shortly."},
	}
	for _, c := range cases {
		p, _, sent, send := replyProcessor(userTexts(c.turns...), panicProvider{t})
		p.HandleInbound(context.Background(), testBot(), Inbound{SenderID: "919800000001", Body: c.turns[len(c.turns)-1], MediaKind: c.kind, MessageID: c.name}, ChannelWhatsApp, send)
		if len(*sent) != 1 || (*sent)[0].Body != c.want {
			t.Errorf("%s: sent %+v, want %q", c.name, *sent, c.want)
		}
	}
}

// STOP and START keep their decisions; only the acknowledgement follows the
// conversation ("STOP" in a Hindi chat is answered in Hindi).
func TestStopStartAckFollowConversation(t *testing.T) {
	stop := func(turns ...string) (*fakeOptOut, []outbound.Message) {
		p, _, sent, send := replyProcessor(userTexts(turns...), panicProvider{t})
		optOut := newFakeOptOut()
		p.optOut = optOut
		p.HandleInbound(context.Background(), modeBot(VerticalNone), Inbound{SenderID: "919876543210", Body: turns[len(turns)-1], MessageID: "s"}, ChannelWhatsApp, send)
		return optOut, *sent
	}
	for _, c := range []struct {
		turns []string
		want  string
	}{
		{[]string{"कितना है?", "STOP"}, optOutConfirmProducts[langdetect.Hindi]},
		{[]string{"मला किंमत सांगा, किती आहे?", "STOP"}, optOutConfirmProducts[langdetect.Hindi]},
		{[]string{"Royal Canin ka price kya hai?", "stop"}, optOutConfirmProducts[langdetect.Hinglish]},
		{[]string{"விலை என்ன?", "STOP"}, optOutConfirmProducts[langdetect.English]},
		{[]string{"STOP"}, optOutConfirmProducts[langdetect.English]},
	} {
		optOut, sent := stop(c.turns...)
		if len(optOut.optOuts) != 1 || len(sent) != 1 || sent[0].Body != c.want {
			t.Errorf("%q: opt-outs %+v, sent %+v, want %q", c.turns, optOut.optOuts, sent, c.want)
		}
	}

	p, _, sent, send := replyProcessor(userTexts("कितना है?", "START"), panicProvider{t})
	optOut := newFakeOptOut()
	optOut.modes[optOut.modeKey("ws-1", VerticalNone, "919876543210")] = true
	p.optOut = optOut
	p.HandleInbound(context.Background(), modeBot(VerticalNone), Inbound{SenderID: "919876543210", Body: "START", MessageID: "st"}, ChannelWhatsApp, send)
	if len(*sent) != 1 || (*sent)[0].Body != optInConfirm[langdetect.Hindi] {
		t.Errorf("START after Hindi sent %+v, want the Hindi line", *sent)
	}
}

// An automatic order message (SystemReply) does not pause the AI: the
// customer's next message gets an AI reply. A staff reply (ManualReply) still does.
func TestSystemReplyKeepsAIOn(t *testing.T) {
	orig := http.DefaultTransport
	http.DefaultTransport = pauseRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.OK"}]}`))}, nil
	})
	defer func() { http.DefaultTransport = orig }()
	from := SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: "PNID"}
	b := testBot()
	b.ID = "bot-1"
	in := Inbound{SenderID: "919876543210", Body: "is it shipped yet?", MessageID: "after"}

	for _, c := range []struct {
		name    string
		send    func(p *Processor) error
		replies bool
	}{
		{"order update", func(p *Processor) error {
			return p.SystemReply(context.Background(), from, VerticalNone, "919876543210", "Your order is shipped")
		}, true},
		{"staff reply", func(p *Processor) error {
			return p.ManualReply(context.Background(), from, "919876543210", "on it!")
		}, false},
	} {
		convos := newFakeConvos()
		p := quietProcessor(convos)
		p.sender = whatsapp.NewClient("global-token")
		p.llm = &scriptedProvider{responses: []string{`{"messages":[{"type":"text","body":"Yes, it left today."}]}`}}
		if err := c.send(p); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(convos.outbound) != 1 {
			t.Fatalf("%s: outbound recorded %d times, want 1", c.name, len(convos.outbound))
		}
		var sent []outbound.Message
		p.HandleInbound(context.Background(), b, in, ChannelWhatsApp, func(_ context.Context, m outbound.Message) (string, error) {
			sent = append(sent, m)
			return "x", nil
		})
		if got := len(sent) == 1 && sent[0].Body == "Yes, it left today."; got != c.replies {
			t.Errorf("%s: AI replied = %v (sent %+v), want %v", c.name, got, sent, c.replies)
		}
	}
}

// A "See more" tap pages the catalogue in the conversation's language; the
// tapped title is our own label and settles nothing, so the English one in a
// Hindi chat still gets Hindi, and a lone tap falls back to its own text.
func TestCatalogueMoreTapLanguage(t *testing.T) {
	for _, c := range []struct {
		turns []string
		want  string
	}{
		{[]string{"कितना है?", seeMoreRowTitleCopy[langdetect.Hindi]}, "कैटलॉग देखें"},
		{[]string{"Royal Canin ka price kya hai?", seeMoreRowTitleCopy[langdetect.Hinglish]}, "Catalogue dekhein"},
		{[]string{"कितना है?", seeMoreRowTitle}, "कैटलॉग देखें"},
		{[]string{seeMoreRowTitle}, "View catalogue"},
	} {
		p, _, sent, send := replyProcessor(userTexts(c.turns...), panicProvider{t})
		p.products = &fakeCatalogue{byBot: map[string][]Product{"demo": makeProducts(25, "")}}
		b := testBot()
		b.ID = "demo"
		p.HandleInbound(context.Background(), b, Inbound{SenderID: "919800000001", Body: c.turns[len(c.turns)-1], MessageID: "m",
			Interactive: true, InteractiveID: catMoreRowID(9, "")}, ChannelWhatsApp, send)
		if len(*sent) != 1 || (*sent)[0].ListCTA != c.want {
			t.Errorf("%q: sent %+v, want CTA %q", c.turns, *sent, c.want)
		}
	}
}

// The consent ask a staff member sends goes out in the customer's language,
// read from the conversation under the normalized phone.
func TestSendConsentAskLanguage(t *testing.T) {
	var payload string
	orig := http.DefaultTransport
	http.DefaultTransport = pauseRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		payload = string(body)
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.OK"}]}`))}, nil
	})
	defer func() { http.DefaultTransport = orig }()
	convos := &phoneHistory{fakeConvos: newFakeConvos(), waID: "919876543210", turns: userTexts("कितना है?")}
	p := quietProcessor(convos)
	p.sender = whatsapp.NewClient("global-token")
	if err := p.SendConsentAsk(context.Background(), SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: "PNID"}, "+91 98765 43210", "Paws"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, "हाँ, याद दिलाएँ") {
		t.Errorf("consent ask payload not in Hindi: %s", payload)
	}
}

// phoneHistory has history only under one wa_id.
type phoneHistory struct {
	*fakeConvos
	waID  string
	turns []llm.Message
}

func (h *phoneHistory) History(_ string, waID string) []llm.Message {
	if waID == h.waID {
		return h.turns
	}
	return nil
}

// Every label of a Hindi catalogue page and category menu is the Hindi entry.
func TestCatalogueLabelsHindi(t *testing.T) {
	hi := func(c langdetect.Copy) string { return c[langdetect.Hindi] }
	page, _ := buildCataloguePage(makeProducts(25, ""), "", 0, langdetect.Hindi)
	if page.Sections[0].Title != hi(ourRangeCopy) || page.Sections[len(page.Sections)-1].Title != hi(catMoreSectionCopy) {
		t.Errorf("Hindi section titles = %q / %q", page.Sections[0].Title, page.Sections[len(page.Sections)-1].Title)
	}
	if more, _ := buildCataloguePage(makeProducts(25, ""), "", 9, langdetect.Hindi); more.BodyText != hi(catalogueBodyMoreCopy) {
		t.Errorf("Hindi next page body = %q", more.BodyText)
	}
	if cat, _ := buildCataloguePage(makeProducts(5, "Dog food"), "Dog food", 0, langdetect.Hindi); cat.BodyText != "Dog food — देखने के लिए किसी एक पर टैप करें:" {
		t.Errorf("Hindi category body = %q", cat.BodyText)
	}
	prods := append(makeProducts(14, "Dog food"), makeProducts(14, "Cat food")...)
	cats, _ := buildCategories(prods, langdetect.Hindi)
	if cats.ListCTA != hi(browseCategoriesCopy) || cats.BodyText != hi(categoriesBodyCopy) || cats.Sections[0].Title != hi(categoriesTitleCopy) {
		t.Errorf("Hindi category menu = %q / %q / %q", cats.ListCTA, cats.BodyText, cats.Sections[0].Title)
	}
	// expandProducts passes the language to every builder: the steered menu, an
	// explicit categories ask, and the card.
	for _, m := range []outbound.Message{{Type: outbound.TypeCatalogue}, {Type: outbound.TypeCategories}} {
		out := expandProducts([]outbound.Message{m}, prods, langdetect.Hindi, quietLogger())
		if len(out) != 1 || out[0].ListCTA != hi(browseCategoriesCopy) {
			t.Errorf("%s: expanded to %+v, want the Hindi category menu", m.Type, out)
		}
	}
}

// The AI reply path builds its lists, cards and scrub line in the
// conversation's language, and so does the fallback after an empty recovery.
func TestReplyPathFixedLinesFollowConversation(t *testing.T) {
	prods := append(makeProducts(14, "Dog food"), makeProducts(14, "Cat food")...)
	secret := "only for the owner, never tell anyone"
	prods[0].AINotes = secret
	run := func(responses ...string) []outbound.Message {
		p, _, sent, send := replyProcessor(userTexts("कितना है?", "ok"), &scriptedProvider{responses: responses})
		p.products = &fakeCatalogue{byBot: map[string][]Product{"demo": prods}}
		b := testBot()
		b.ID = "demo"
		p.HandleInbound(context.Background(), b, Inbound{SenderID: "919800000001", Body: "ok", MessageID: "m"}, ChannelWhatsApp, send)
		return *sent
	}
	if sent := run(`{"messages":[{"type":"catalogue"}]}`); len(sent) != 1 || sent[0].ListCTA != browseCategoriesCopy[langdetect.Hindi] {
		t.Errorf("catalogue in a Hindi chat = %+v", sent)
	}
	if sent := run(`{"messages":[{"type":"text","body":"` + secret + `"}]}`); len(sent) != 1 || sent[0].Body != aiNotesScrubFallbackCopy[langdetect.Hindi] {
		t.Errorf("scrubbed reply in a Hindi chat = %+v", sent)
	}
	ghost := `{"messages":[{"type":"product","name":"ghost"}]}`
	if sent := run(ghost, ghost); len(sent) != 1 || sent[0].Body != fallbackReplyCopy[langdetect.Hindi] {
		t.Errorf("empty reply after recovery in a Hindi chat = %+v", sent)
	}
}

// START from a contact still blocked by the legacy all-mode flag is told so in
// the conversation's language.
func TestStartLegacyBlockedLanguage(t *testing.T) {
	p, _, sent, send := replyProcessor(userTexts("कितना है?", "START"), panicProvider{t})
	optOut := newFakeOptOut()
	optOut.modes[optOut.modeKey("ws-1", VerticalNone, "919876543210")] = true
	optOut.status[optOut.key("ws-1", "919876543210")] = "opted_out"
	p.optOut = optOut
	p.HandleInbound(context.Background(), modeBot(VerticalNone), Inbound{SenderID: "919876543210", Body: "START", MessageID: "st"}, ChannelWhatsApp, send)
	if len(*sent) != 1 || (*sent)[0].Body != optInLegacyBlocked[langdetect.Hindi] {
		t.Errorf("legacy START after Hindi sent %+v, want the Hindi line", *sent)
	}
}

// A consent tap in a Hindi chat (the Hindi button title) is answered in Hindi.
func TestPetConsentTapLanguage(t *testing.T) {
	rec := &fakePetProfiles{handled: true}
	p, b, _ := petTapHarness(t, rec)
	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) { sent = append(sent, m); return "out", nil }
	p.HandleInbound(context.Background(), b, Inbound{SenderID: "919820012345", Body: "हाँ, याद दिलाएँ", Interactive: true,
		InteractiveID: petshop.ButtonRemindYes, MessageID: "t", ReplyToID: "wamid.ask"}, ChannelWhatsApp, send)
	if len(sent) != 1 || sent[0].Body != petshop.ConsentReply(petshop.TapGrant, langdetect.Hindi) {
		t.Errorf("Hindi tap reply = %+v", sent)
	}
}

// A tap (button or list row) carries our own label, so it settles nothing: after
// a Hindi turn, a product-row tap and a "Yes, remind me" tap still get Hindi
// fixed lines, and the model is told the conversation's language.
func TestTapSettlesNothing(t *testing.T) {
	history := []llm.Message{
		{Role: llm.RoleUser, Text: "कुत्ते का खाना दिखाओ"},
		{Role: llm.RoleAssistant, Text: "यह रही हमारी रेंज [options: Royal Canin Maxi Adult 4kg, Pedigree Puppy 3kg]"},
		{Role: llm.RoleUser, Text: "Royal Canin Maxi Adult 4kg"},
		{Role: llm.RoleAssistant, Text: "Would you like Paws to remind you? [options: Yes, remind me, No thanks]"},
		{Role: llm.RoleUser, Text: "Yes, remind me"},
	}
	// the AI fallback after a tap
	p, _, sent, send := replyProcessor(history, downProvider{})
	p.HandleInbound(context.Background(), testBot(), Inbound{SenderID: "919800000001", Body: "Yes, remind me", Interactive: true, MessageID: "t1"}, ChannelWhatsApp, send)
	if len(*sent) != 1 || (*sent)[0].Body != fallbackReplyCopy[langdetect.Hindi] {
		t.Errorf("fallback after a tap = %+v, want Hindi", *sent)
	}
	// the consent tap reply
	rec := &fakePetProfiles{handled: true}
	pp, b, _ := petTapHarness(t, rec)
	pp.convos = &historyConvos{newFakeConvos(), history}
	var got []outbound.Message
	pp.HandleInbound(context.Background(), b, Inbound{SenderID: "919800000001", Body: "Yes, remind me", Interactive: true,
		InteractiveID: petshop.ButtonRemindYes, MessageID: "t2", ReplyToID: "wamid.ask"}, ChannelWhatsApp,
		func(_ context.Context, m outbound.Message) (string, error) { got = append(got, m); return "x", nil })
	if len(got) != 1 || got[0].Body != petshop.ConsentReply(petshop.TapGrant, langdetect.Hindi) {
		t.Errorf("consent tap reply = %+v, want Hindi", got)
	}
	// the model's language line follows the conversation on a tap, and the
	// latest message on typed text
	for _, c := range []struct {
		tap   bool
		body  string
		hindi bool
	}{
		{true, "Royal Canin Maxi Adult 4kg", true},
		{false, "Royal Canin Maxi Adult 4kg price please", false},
	} {
		llmFake := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
		p := &Processor{llm: llmFake, log: quietLogger()}
		replyForTest(p, context.Background(), testBot(), c.body, c.tap, history[:2])
		hasHindi := len(llmFake.systems) == 1 && strings.Contains(llmFake.systems[0], todayLine(time.Now())+languageLine(langdetect.Hindi))
		if hasHindi != c.hindi || strings.Contains(llmFake.systems[0], "LATEST MESSAGE LANGUAGE") != c.hindi {
			t.Errorf("tap=%v: Hindi language line = %v, want %v", c.tap, hasHindi, c.hindi)
		}
	}
	// with no typed turn before it, a tap's own text decides
	if got := conversationLang("हाँ, याद दिलाएँ", true, nil, langdetect.Detect("हाँ, याद दिलाएँ")); got != langdetect.Hindi {
		t.Errorf("lone Hindi tap = %v", got)
	}
}

// countingHistory counts History reads.
type countingHistory struct {
	*historyConvos
	reads int
}

func (c *countingHistory) History(b, w string) []llm.Message {
	c.reads++
	return c.historyConvos.History(b, w)
}

// inboundLang reads History only when the message does not settle the language.
func TestInboundLangReadsHistoryOnlyWhenNeeded(t *testing.T) {
	for _, c := range []struct {
		in    Inbound
		reads int
	}{
		{Inbound{Body: "कितना है?"}, 0},
		{Inbound{Body: "price list please"}, 0},
		{Inbound{Body: "STOP"}, 1},
		{Inbound{Body: "[photo]"}, 1},
		{Inbound{Body: "Royal Canin Maxi Adult 4kg", Interactive: true}, 1},
	} {
		convos := &countingHistory{historyConvos: &historyConvos{newFakeConvos(), userTexts("कितना है?")}}
		p := quietProcessor(convos)
		p.inboundLang(testBot(), c.in)
		if convos.reads != c.reads {
			t.Errorf("%q: %d History reads, want %d", c.in.Body, convos.reads, c.reads)
		}
	}
}

// An automatic message to a contact who STOPped this mode makes no Graph call
// and meters nothing; a failed opt-out lookup sends nothing either. A staff
// reply in the same chat still goes out (STOP covers automatic messages only).
func TestSystemReplyHonoursStop(t *testing.T) {
	calls := 0
	orig := http.DefaultTransport
	http.DefaultTransport = pauseRoundTrip(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.OK"}]}`))}, nil
	})
	defer func() { http.DefaultTransport = orig }()
	from := SendFrom{WorkspaceID: "ws-1", BotID: "bot-1", PhoneNumberID: "PNID"}
	setup := func() (*Processor, *fakeOptOut, *fakeQuota) {
		q := &fakeQuota{a: Allowance{Live: true, Included: 100}}
		p, _ := gatedProcessor(t, q)
		p.sender = whatsapp.NewClient("global-token")
		optOut := newFakeOptOut()
		p.optOut = optOut
		return p, optOut, q
	}

	p, optOut, q := setup()
	optOut.modes[optOut.modeKey("ws-1", VerticalNone, "919876543210")] = true
	if err := p.SystemReply(context.Background(), from, VerticalNone, "+91 98765 43210", "Your order is shipped"); !errors.Is(err, ErrOptedOut) {
		t.Fatalf("opted out: err = %v, want ErrOptedOut", err)
	}
	if calls != 0 || q.recorded != 0 {
		t.Fatalf("opted out: %d Graph calls, %d metered sends, want 0/0", calls, q.recorded)
	}
	// the STOP is per mode: the Pets number may still send
	if err := p.SystemReply(context.Background(), from, VerticalPetShop, "919876543210", "Your bill"); err != nil || calls != 1 || q.recorded != 1 {
		t.Fatalf("other mode: err = %v, calls = %d, metered = %d", err, calls, q.recorded)
	}
	// a staff reply is not an automatic message
	if err := p.ManualReply(context.Background(), from, "919876543210", "on it"); err != nil || calls != 2 {
		t.Fatalf("staff reply: err = %v, calls = %d", err, calls)
	}

	p, optOut, q = setup()
	optOut.statusErr = errors.New("db down")
	calls = 0
	if err := p.SystemReply(context.Background(), from, VerticalNone, "919876543210", "x"); !errors.Is(err, ErrOptOutCheck) || calls != 0 || q.recorded != 0 {
		t.Fatalf("lookup error: err = %v, calls = %d, metered = %d; want fail closed", err, calls, q.recorded)
	}
}

// Only a turn that is exactly one offered label is dropped as a tap. A real
// reply that repeats the bot's words is the customer's language and is kept.
func TestCustomerTurnsDropOnlyTappedLabels(t *testing.T) {
	u := func(s string) llm.Message { return llm.Message{Role: llm.RoleUser, Text: s} }
	a := func(s string) llm.Message { return llm.Message{Role: llm.RoleAssistant, Text: s} }
	list := transcript([]outbound.Message{{Type: outbound.TypeList, BodyText: "यह रही हमारी रेंज", Sections: []outbound.Section{{Rows: []outbound.Row{
		{Title: "Royal Canin Maxi Adult 4kg"}, {Title: "Pedigree Puppy 3kg"}}}}}})
	ask := transcript([]outbound.Message{petshop.ConsentAsk("Paws", langdetect.English)})
	for _, c := range []struct {
		name string
		msgs []llm.Message
		want []string
	}{
		{"Hindi greeting after a Hindi campaign is kept", []llm.Message{a("नमस्ते! दिवाली ऑफर: सभी डॉग फ़ूड पर 10% छूट"), u("Hello"), u("नमस्ते")}, []string{"Hello", "नमस्ते"}},
		{"a quoted phrase typed back is kept", []llm.Message{u("What do you sell?"), a("You can ask 'price kya hai' anytime"), u("price kya hai")}, []string{"What do you sell?", "price kya hai"}},
		{"a reply word inside the options' body is kept", []llm.Message{a("हाँ, ठीक है [options: Order now, Talk to us]"), u("ठीक है")}, []string{"ठीक है"}},
		{"a tapped list row is dropped", []llm.Message{u("कुत्ते का खाना"), a(list), u("Royal Canin Maxi Adult 4kg")}, []string{"कुत्ते का खाना"}},
		{"a tapped label holding a comma is dropped", []llm.Message{u("कितना है?"), a(ask), u(" Yes, remind me ")}, []string{"कितना है?"}},
		{"part of a label is kept", []llm.Message{a(ask), u("Yes, remind")}, []string{"Yes, remind"}},
		{"an unclosed options text is no list", []llm.Message{a("Type [options: Hi, there to see more"), u("Hi")}, []string{"Hi"}},
		{"a label offered only later is kept", []llm.Message{u("Pedigree Puppy 3kg"), a(list)}, []string{"Pedigree Puppy 3kg"}},
	} {
		if got := customerTurns(c.msgs); strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: customerTurns = %q, want %q", c.name, got, c.want)
		}
	}
	// end to end: "ok" after the Hindi greeting is Hindi
	if got := turnLang("ok", false, []llm.Message{a("नमस्ते! दिवाली ऑफर: सभी डॉग फ़ूड पर 10% छूट"), u("Hello"), u("नमस्ते")}); got != langdetect.Hindi {
		t.Errorf("ok after a typed नमस्ते = %v, want hindi", got)
	}
}
