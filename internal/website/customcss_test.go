package website

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
)

// TestCustomCSS_ConfigHook covers the Config wiring (§2 of the code cage): byte-identity when
// unset, the single Validate sanitize hook, PublicView retention, and the over-cap error.
func TestCustomCSS_ConfigHook(t *testing.T) {
	// 1. Byte-identity: a config that never sets custom CSS marshals with NO custom_css /
	// custom_css_source key ("custom_css" is a substring of both, so one check covers both).
	cfg := v1Fixture()
	if err := cfg.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(cfg); strings.Contains(string(b), "custom_css") {
		t.Errorf("empty custom CSS must be omitted from JSON (byte-identity), got: %s", b)
	}

	// 2. Validate derives the RENDERED CustomCSS from the RAW CustomCSSSource (the owner's
	// input), sanitizing + scoping it (body→#ss-store, url(js:) dropped). The raw source is
	// kept verbatim (lossless box); the rendered field is the sanitized output.
	cfg2 := v1Fixture()
	cfg2.CustomCSSSource = `body{color:red;background:url(javascript:alert(1))}`
	if err := cfg2.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	if want := `#ss-store{color:red;}`; cfg2.CustomCSS != want {
		t.Errorf("Validate should derive+scope custom CSS\n got: %q\nwant: %q", cfg2.CustomCSS, want)
	}
	if cfg2.CustomCSSSource != `body{color:red;background:url(javascript:alert(1))}` {
		t.Errorf("Validate must keep the RAW source lossless, got: %q", cfg2.CustomCSSSource)
	}

	// 3. Validate is idempotent (autosave/publish re-validate stays stable).
	before := cfg2.CustomCSS
	if err := cfg2.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	if cfg2.CustomCSS != before {
		t.Errorf("re-Validate changed custom CSS: %q -> %q", before, cfg2.CustomCSS)
	}

	// 4. PublicView keeps the rendered custom_css (it must render) but STRIPS the raw source
	// (editor-only; never leaves the CRM).
	pv := cfg2.PublicView()
	if pv.CustomCSS != before {
		t.Error("PublicView must keep the rendered custom_css")
	}
	if pv.CustomCSSSource != "" {
		t.Errorf("PublicView must strip the raw custom_css_source, got: %q", pv.CustomCSSSource)
	}

	// 5. Over-cap custom CSS (on the raw source) makes Validate return a friendly error.
	cfg3 := v1Fixture()
	cfg3.CustomCSSSource = strings.Repeat("a", 51*1024) + "{color:red}"
	if err := cfg3.Validate(TemplateExists, fullCatalogue()); err == nil {
		t.Error("over-cap custom CSS must fail Validate")
	}
}

// The custom-CSS XSS/abuse corpus (spec §5). Each case asserts the EXACT sanitized output, so a
// regression in scoping, dropping, or the '<' breakout guard fails loudly. The scope contract is
// #ss-store (StoreScopeID); every residual '<' (the sole markup breakout char) is escaped to the
// inert CSS ident \3c by the belt-and-suspenders final pass. A '>' child combinator in a selector
// is KEPT (a lone '>' is inert RAWTEXT); a '>' inside a value is dropped upstream.
func TestSanitizeCSS_Corpus(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"1_import_stripped", `@import url(https://evil/x.css);`, ``},
		{"2_url_javascript_body_remapped", `body{background:url(javascript:alert(1))}`, `#ss-store{}`},
		{"3a_scheme_relative", `x{background:url(//evil/b.png)}`, `#ss-store x{}`},
		{"3b_http", `x{background:url(http://evil)}`, `#ss-store x{}`},
		{"4_https_kept_scoped", `x{background:url(https://ok/p.png)}`, `#ss-store x{background:url(https://ok/p.png);}`},
		{"5_content_style_breakout", `x{content:"</style><script>alert(1)</script>"}`, `#ss-store x{}`},
		{"6a_behavior", `x{behavior:url(e.htc)}`, `#ss-store x{}`},
		{"6b_moz_binding", `x{-moz-binding:url(e.xml#e)}`, `#ss-store x{}`},
		{"7_expression", `x{width:expression(alert(1))}`, `#ss-store x{}`},
		{"8_brace_style_img_breakout", "}</style><img src=x onerror=alert(1)>{color:red}", ``},
		{"9_font_face_gone", `@font-face{font-family:e;src:url(https://evil/f.woff)}`, ``},
		// 10: --x dropped; :root→#ss-store. The trailing `a{background:var(--x)}` is harmless
		// (var references a now-undefined property) and survives, scoped.
		{"10_customprop_url_js", `:root{--x:url(javascript:alert(1))} a{background:var(--x)}`, "#ss-store{}\n#ss-store a{background:var(--x);}"},
		{"11_case_space_obfuscated_url", `a{background:URL( JAVASCRIPT:alert(1) )}`, `#ss-store a{}`},
		{"11b_escape_obfuscated_url", `a{background:\75rl(javascript:alert(1))}`, `#ss-store a{}`},
		// 12: @media kept, inner body→#ss-store, inner decl dropped, depth counted (not rejected).
		{"12_media_inner_dropped", `@media (max-width:600px){body{background:url(javascript:1)}}`, "@media (max-width:600px){#ss-store{}\n}"},
		{"13_star_fixed_kept_scoped", `*{position:fixed;inset:0;background:url(https://ok.png)}`, `#ss-store *{position:fixed;inset:0;background:url(https://ok.png);}`},
		// extra coverage of the scoping remaps + combinators + !important. The child combinator
		// '>' is PRESERVED (security-auditor ruling 2026-07-08 — only '<' is a breakout char).
		{"selector_list_remap", `a, .b > .c, html body .d { color: red !important; }`, `#ss-store a,#ss-store .b>.c,#ss-store body .d{color:red!important;}`},
		// child combinator kept + scoped (the headline S10 fix — was silently inert before).
		{"child_combinator_kept", `.nav > li{color:red}`, `#ss-store .nav>li{color:red;}`},
		{"owl_selector_kept", `.stack > * + *{margin-top:1rem}`, `#ss-store .stack>*+*{margin-top:1rem;}`},
		// range media works (the prelude '>' is inert raw text, kept).
		{"range_media_kept", `@media (width > 600px){body{color:red}}`, "@media (width > 600px){#ss-store{color:red;}\n}"},
		// a '>' INSIDE a value is still dropped (well-formedness; a child combinator lives in the SELECTOR).
		{"value_gt_dropped", `a{content:"a>b"}`, `#ss-store a{}`},
		// string-form image function with a scheme-relative URL → dropped (MINOR-1); https kept.
		{"image_set_beacon_dropped", `a{background:image-set("//evil/x.png" 1x)}`, `#ss-store a{}`},
		{"image_set_https_kept", `a{background:image-set("https://ok/x.png" 1x)}`, `#ss-store a{background:image-set("https://ok/x.png" 1x);}`},
		{"keyframes_namespaced", `@keyframes spin{0%{opacity:0}to{opacity:1}} .x{animation:spin 2s infinite}`, "@keyframes ss-spin{0%{opacity:0;}\nto{opacity:1;}\n}\n#ss-store .x{animation:ss-spin 2s infinite;}"},
		{"already_scoped_idempotent", `#ss-store a{color:red}`, `#ss-store a{color:red;}`},
		{"data_image_kept", `a{background:url(data:image/png;base64,iVBOR)}`, `#ss-store a{background:url(data:image/png;base64,iVBOR);}`},
		{"empty", ``, ``},
		{"whitespace_only", "   \n\t ", ``},
		// scope-escape via sibling combinator on the root — both the remap path and the
		// already-#ss-store path must drop it (never let CSS reach a sibling of the store root).
		{"escape_body_sibling", `body ~ .evil{display:none}`, ``},
		{"escape_scoped_sibling", `#ss-store ~ .evil{display:none}`, ``},
		{"shadow_host_dropped", `:host{color:red}`, ``},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _, err := SanitizeCSS(c.in)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != c.want {
				t.Errorf("SanitizeCSS(%q)\n got: %q\nwant: %q", c.in, got, c.want)
			}
			if strings.Contains(got, "<") {
				t.Errorf("output must never contain < (the sole breakout char): %q", got)
			}
		})
	}
}

// TestSanitizeCSS_Idempotent proves sanitize∘sanitize == sanitize over the whole corpus + a few
// nastier inputs — the second pass must be a fixed point (the storage form is stable).
func TestSanitizeCSS_Idempotent(t *testing.T) {
	inputs := []string{
		`@import url(https://evil/x.css);`,
		`body{background:url(javascript:alert(1))}`,
		`x{background:url(https://ok/p.png)}`,
		`x{content:"</style><script>alert(1)</script>"}`,
		`@media (max-width:600px){body{background:url(javascript:1)}}`,
		`*{position:fixed;inset:0;background:url(https://ok.png)}`,
		`a, .b > .c, html body .d { color: red !important; }`,
		`@keyframes spin{0%{opacity:0}to{opacity:1}} .x{animation:spin 2s infinite}`,
		`#ss-store a{color:red}`,
		`.card:hover::before{content:"x"}`,
		`@supports (display:grid){.g{display:grid}} @layer base{.b{color:red}}`,
	}
	for _, in := range inputs {
		once, _, err := SanitizeCSS(in)
		if err != nil {
			t.Fatalf("SanitizeCSS(%q) err: %v", in, err)
		}
		twice, _, err := SanitizeCSS(once)
		if err != nil {
			t.Fatalf("SanitizeCSS(sanitize(%q)) err: %v", in, err)
		}
		if once != twice {
			t.Errorf("not idempotent for %q\n once: %q\ntwice: %q", in, once, twice)
		}
	}
}

// TestSanitizeCSS_HardRejects covers the ONLY error paths: raw over 50 KiB, over 2000 rules, and
// at-rule nesting past depth 3. Depth 3 must be allowed.
func TestSanitizeCSS_HardRejects(t *testing.T) {
	if _, _, err := SanitizeCSS(strings.Repeat("a", 51*1024) + "{color:red}"); err == nil {
		t.Error("over 50 KiB must reject")
	}
	var many strings.Builder
	for i := 0; i < 2100; i++ {
		many.WriteString(".r{color:red}")
	}
	if _, _, err := SanitizeCSS(many.String()); err == nil {
		t.Error("over 2000 rules must reject")
	}
	if _, _, err := SanitizeCSS(`@media a{@media b{@media c{@media d{x{color:red}}}}}`); err == nil {
		t.Error("nesting depth 4 must reject")
	}
	if _, _, err := SanitizeCSS(`@media a{@media b{@media c{x{color:red}}}}`); err != nil {
		t.Errorf("nesting depth 3 must be allowed, got %v", err)
	}
}

// TestSanitizeCSS_Notes checks the structured CSSNotes the editor's honesty card surfaces:
// dedup-by-code with a Count, the right severity, and specific owner-facing copy.
func TestSanitizeCSS_Notes(t *testing.T) {
	// @import + @font-face are both "load a custom font" attempts → one deduped note, Count 2,
	// pointing at the Theme font picker (D7).
	_, notes, _ := SanitizeCSS(`@import url(x); @font-face{src:url(https://e/f.woff)}`)
	if len(notes) != 1 || notes[0].Code != "font_import" || notes[0].Count != 2 {
		t.Errorf("want 1 font_import note with Count 2, got %+v", notes)
	}
	if !strings.Contains(notes[0].Message, "Theme") {
		t.Errorf("font note should point at Theme → Fonts, got %q", notes[0].Message)
	}
	// The scariest input (url that tries to run code) gets the clearest message + severity.
	_, jsNotes, _ := SanitizeCSS(`a{background:url(javascript:alert(1))}`)
	if len(jsNotes) != 1 || jsNotes[0].Code != "url_script" || jsNotes[0].Severity != "removed" ||
		!strings.Contains(jsNotes[0].Message, "run") {
		t.Errorf("javascript: url should note 'tried to run code', got %+v", jsNotes)
	}
	// A body→#ss-store remap surfaces a "rescoped" note (never silent).
	_, reNotes, _ := SanitizeCSS(`body{color:red}`)
	if len(reNotes) != 1 || reNotes[0].Severity != "rescoped" {
		t.Errorf("body remap should surface a rescoped note, got %+v", reNotes)
	}
	// Clean CSS produces no notes.
	if _, cleanNotes, _ := SanitizeCSS(`.x{background:url(https://ok/p.png);color:red}`); len(cleanNotes) != 0 {
		t.Errorf("clean CSS should produce no notes, got %+v", cleanNotes)
	}
}

// reparses reports whether s tokenizes without a CSS parse error — a fuzz postcondition (the
// output must always be well-formed CSS the browser can parse).
func reparses(s string) bool {
	p := css.NewParser(parse.NewInputBytes([]byte(s)), false)
	for {
		gt, _, _ := p.Next()
		if gt == css.ErrorGrammar {
			return !p.HasParseError()
		}
	}
}

// everyTopRuleScoped reports whether every top-level style rule's selector list begins with
// #ss-store (the scope postcondition). It walks only the top level: @media/@keyframes bodies are
// skipped (their inner rules are separately scoped / are keyframe stops).
func everyTopRuleScoped(t *testing.T, s string) bool {
	t.Helper()
	p := css.NewParser(parse.NewInputBytes([]byte(s)), false)
	depth := 0
	for {
		gt, _, _ := p.Next()
		switch gt {
		case css.ErrorGrammar:
			if p.HasParseError() {
				continue
			}
			return true
		case css.BeginAtRuleGrammar:
			depth++
		case css.EndAtRuleGrammar:
			if depth > 0 {
				depth--
			}
		case css.BeginRulesetGrammar:
			if depth == 0 {
				sel := strings.TrimSpace(tokensToString(p.Values()))
				if !strings.HasPrefix(sel, scopeSelector) {
					t.Logf("unscoped top-level selector: %q", sel)
					return false
				}
			}
		}
	}
}

// keptAtRules is the closed allow-list of at-rules the cage may emit (parse-aware — a forbidden
// name appearing inside a garbage selector is inert and does NOT count as a surviving at-rule).
var keptAtRules = map[string]bool{"media": true, "supports": true, "container": true, "layer": true, "keyframes": true}

// noForbiddenAtRules re-parses s and reports whether every actual at-rule (grammar-level, not a
// substring) is on the allow-list — so @import/@charset/@namespace/@font-face/@page/@document can
// never survive as a real at-rule.
func noForbiddenAtRules(t *testing.T, s string) bool {
	t.Helper()
	p := css.NewParser(parse.NewInputBytes([]byte(s)), false)
	for {
		gt, _, data := p.Next()
		switch gt {
		case css.ErrorGrammar:
			if p.HasParseError() {
				continue
			}
			return true
		case css.AtRuleGrammar, css.BeginAtRuleGrammar:
			if name := canonicalAtName(string(data)); !keptAtRules[name] {
				t.Logf("forbidden at-rule survived: @%s", name)
				return false
			}
		}
	}
}

// FuzzSanitizeCSS asserts the four cage postconditions on arbitrary input: (1) no '<' in the
// output (the sole '</style>' breakout char — a lone '>' is inert RAWTEXT, so child combinators
// are kept); (2) no @import/@charset/@namespace/@font-face survive (post-unescape); (3) every
// top-level rule is scoped under #ss-store; (4) the output re-parses cleanly. Plus idempotency.
// Keep the seed corpus small so the default `go test` stays fast; run the fuzzer explicitly with
// -fuzz FuzzSanitizeCSS to search.
func FuzzSanitizeCSS(f *testing.F) {
	seeds := []string{
		``, `a{color:red}`, `body{background:url(javascript:alert(1))}`,
		`@import url(x);`, `@font-face{src:url(https://e/f)}`, `#ss-store a{color:red}`,
		`x{content:"</style>"}`, `@media (max-width:9px){a>b{color:red}}`,
		`@keyframes k{from{o:0}to{o:1}}`, `:root{--x:url(javascript:1)}`,
		`*{color:red}`, `a\3c b{x:1}`, `.c{filter:progid:DXImageTransform()}`,
		`a{background:\75rl(javascript:1)}`, `body ~ x{color:red}`, `\\`,
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		safe, _, err := SanitizeCSS(in)
		if err != nil {
			return // hard reject → no output to check
		}
		// (1) no markup can survive, for ANY input — a '</style>' breakout requires a '<'.
		if strings.Contains(safe, "<") {
			t.Fatalf("output contains <: %q (in=%q)", safe, in)
		}
		// (2) no forbidden at-rule survives (grammar-level, so an inert @font-face-looking
		// ident inside a garbage selector doesn't false-positive).
		if !noForbiddenAtRules(t, safe) {
			t.Fatalf("a forbidden at-rule survived: %q (in=%q)", safe, in)
		}
		// (3) every top-level rule scoped; (4) output re-parses cleanly.
		if !everyTopRuleScoped(t, safe) {
			t.Fatalf("a top-level rule escaped #ss-store: %q (in=%q)", safe, in)
		}
		if !reparses(safe) {
			t.Fatalf("output did not re-parse cleanly: %q (in=%q)", safe, in)
		}
		// idempotency.
		safe2, _, err2 := SanitizeCSS(safe)
		if err2 != nil {
			t.Fatalf("re-sanitizing a safe output errored: %v (safe=%q)", err2, safe)
		}
		if safe2 != safe {
			t.Fatalf("not idempotent:\n once: %q\ntwice: %q\n(in=%q)", safe, safe2, in)
		}
	})
}
