package website

import (
	"encoding/json"
	"errors"
	"testing"
)

// mockStore is a faithful in-memory website.Store for testing the publish/restore
// orchestration offline (the real atomicity lives in the Postgres transaction).
// It clones configs on read/write, mirroring a real store that round-trips JSON,
// so orchestration code that mutates a returned config can't corrupt stored state.
type mockStore struct {
	config     *Config
	draft      *Config
	slug       string
	published  bool
	otherSlugs map[string]bool
	versions   []mockVersion // newest first
	nextID     int
}

type mockVersion struct {
	ws string
	v  Version
}

func cloneConfig(c Config) Config {
	b, _ := json.Marshal(c)
	var out Config
	_ = json.Unmarshal(b, &out)
	return out
}

func (m *mockStore) GetEditable(workspaceID string) (EditableSite, error) {
	es := EditableSite{WorkspaceID: workspaceID, Slug: m.slug, Published: m.published, ConfigVersion: ConfigVersion}
	switch {
	case m.draft != nil:
		es.Exists, es.HasDraft = true, true
		es.Config = cloneConfig(*m.draft)
	case m.config != nil:
		es.Exists = true
		es.Config = cloneConfig(*m.config)
	}
	es.Template = es.Config.Template
	return es, nil
}

func (m *mockStore) SaveDraft(workspaceID, template string, cfg Config) (EditableSite, error) {
	c := cloneConfig(cfg)
	m.draft = &c
	if m.config == nil {
		seed := cloneConfig(cfg)
		m.config = &seed // first-save seed (stays unpublished)
	}
	return m.GetEditable(workspaceID)
}

func (m *mockStore) PublishDraft(workspaceID, slug string, cfg Config) (EditableSite, error) {
	c := cloneConfig(cfg)
	m.config = &c
	m.draft = nil
	m.published = true
	if m.slug == "" {
		m.slug = slug
	}
	m.addVersion(workspaceID, VersionPublish, cfg)
	return m.GetEditable(workspaceID)
}

func (m *mockStore) AppendAutosave(workspaceID, template string, cfg Config) (EditableSite, error) {
	es, _ := m.SaveDraft(workspaceID, template, cfg)
	m.addVersion(workspaceID, VersionAutosave, cfg)
	return es, nil
}

func (m *mockStore) addVersion(ws, kind string, cfg Config) string {
	m.nextID++
	id := string(rune('a'+m.nextID-1)) + kind
	v := Version{ID: id, Kind: kind, ConfigVersion: ConfigVersion, Config: cloneConfig(cfg)}
	m.versions = append([]mockVersion{{ws: ws, v: v}}, m.versions...) // newest first
	return id
}

func (m *mockStore) GetVersion(workspaceID, versionID string) (Version, bool, error) {
	for _, mv := range m.versions {
		if mv.v.ID == versionID {
			if mv.ws != workspaceID {
				return Version{}, false, nil // workspace-scoped: no cross-tenant read
			}
			v := mv.v
			v.Config = cloneConfig(mv.v.Config)
			return v, true, nil
		}
	}
	return Version{}, false, nil
}

func (m *mockStore) ListVersions(workspaceID string, limit int) ([]Version, error) {
	var out []Version
	for _, mv := range m.versions {
		if mv.ws == workspaceID {
			out = append(out, mv.v)
		}
	}
	return out, nil
}

func (m *mockStore) SlugTaken(slug, exceptWorkspaceID string) (bool, error) {
	return m.otherSlugs[slug], nil
}

// Interface-completeness stubs (not exercised by these tests).
func (m *mockStore) GetByWorkspace(workspaceID string) (Site, error) {
	if m.config == nil {
		return Site{WorkspaceID: workspaceID}, nil
	}
	return Site{WorkspaceID: workspaceID, Slug: m.slug, Config: cloneConfig(*m.config), Published: m.published, Exists: true}, nil
}
func (m *mockStore) Unpublish(string) error                  { m.published = false; return nil }
func (m *mockStore) DeleteSite(string) error                 { m.config, m.draft = nil, nil; return nil }
func (m *mockStore) GetPublishedBySlug(string) (Site, error) { return Site{}, nil }
func (m *mockStore) PruneVersions(string, int, int) error    { return nil }

var _ Store = (*mockStore)(nil)

func (m *mockStore) countKind(kind string) int {
	n := 0
	for _, mv := range m.versions {
		if mv.v.Kind == kind {
			n++
		}
	}
	return n
}

func TestPublishSite_PromotesDraftToLive(t *testing.T) {
	draft := validConfig("Shop")
	m := &mockStore{draft: &draft}
	es, err := PublishSite(m, "ws1", "myshop", map[int64]bool{1: true})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if m.config == nil {
		t.Fatal("live config not set after publish")
	}
	if m.draft != nil {
		t.Error("draft not cleared after publish")
	}
	if !m.published {
		t.Error("site not marked published")
	}
	if m.slug != "myshop" {
		t.Errorf("slug = %q, want myshop", m.slug)
	}
	if es.HasDraft {
		t.Error("returned HasDraft=true after publish (should be no pending draft)")
	}
	if n := m.countKind(VersionPublish); n != 1 {
		t.Errorf("want exactly 1 publish snapshot, got %d", n)
	}
	// config == the published snapshot
	if m.config.Business.Name != "Shop" {
		t.Errorf("published config wrong: %q", m.config.Business.Name)
	}
}

func TestPublishSite_DropsDanglingProductIDs(t *testing.T) {
	draft := validConfig("Shop")
	draft.Sections[1].ProductIDs = []int64{1, 99} // 99 no longer in the catalogue
	m := &mockStore{draft: &draft}
	if _, err := PublishSite(m, "ws1", "myshop", map[int64]bool{1: true}); err != nil {
		t.Fatal(err)
	}
	var svc *Section
	for i := range m.config.Sections {
		if m.config.Sections[i].Type == "services" {
			svc = &m.config.Sections[i]
		}
	}
	if svc == nil {
		t.Fatal("services section missing from live config")
	}
	if len(svc.ProductIDs) != 1 || svc.ProductIDs[0] != 1 {
		t.Errorf("dangling id not dropped at publish: got %v, want [1]", svc.ProductIDs)
	}
}

func TestPublishSite_Errors(t *testing.T) {
	if _, err := PublishSite(&mockStore{}, "ws1", "x", nil); !errors.Is(err, ErrNoSite) {
		t.Errorf("no site: want ErrNoSite, got %v", err)
	}
	d := validConfig("Shop")
	if _, err := PublishSite(&mockStore{draft: &d}, "ws1", "ab", fullCatalogue()); !errors.Is(err, ErrBadSlug) {
		t.Errorf("short slug: want ErrBadSlug, got %v", err)
	}
	d2 := validConfig("Shop")
	m := &mockStore{draft: &d2, otherSlugs: map[string]bool{"taken": true}}
	if _, err := PublishSite(m, "ws1", "taken", fullCatalogue()); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("taken slug: want ErrSlugTaken, got %v", err)
	}
}

func TestRestoreVersion_WritesDraftOnly(t *testing.T) {
	live := validConfig("Live Shop")
	snap := validConfig("Old Shop")
	m := &mockStore{config: &live, published: true, slug: "shop"}
	id := m.addVersion("ws1", VersionPublish, snap)

	es, err := RestoreVersion(m, "ws1", id)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if m.draft == nil {
		t.Fatal("restore did not write a draft")
	}
	if m.draft.Business.Name != "Old Shop" {
		t.Errorf("draft = %q, want Old Shop", m.draft.Business.Name)
	}
	// The live column must be untouched by a restore.
	if m.config.Business.Name != "Live Shop" {
		t.Error("restore mutated the LIVE config (must only write draft)")
	}
	if !m.published {
		t.Error("restore changed published state")
	}
	if !es.HasDraft {
		t.Error("expected HasDraft=true after restore")
	}
}

func TestRestoreVersion_NotFoundAndCrossTenant(t *testing.T) {
	if _, err := RestoreVersion(&mockStore{}, "ws1", "missing"); !errors.Is(err, ErrVersionNotFound) {
		t.Errorf("missing: want ErrVersionNotFound, got %v", err)
	}
	// A snapshot owned by ws2 must not be readable by ws1 (no cross-tenant restore).
	snap := validConfig("Secret")
	m := &mockStore{}
	id := m.addVersion("ws2", VersionPublish, snap)
	if _, err := RestoreVersion(m, "ws1", id); !errors.Is(err, ErrVersionNotFound) {
		t.Errorf("cross-tenant: want ErrVersionNotFound, got %v", err)
	}
}

func TestVersionsToPrune_KeepsN(t *testing.T) {
	// 25 publishes + 25 autosaves, newest first.
	var vs []Version
	for i := 0; i < 25; i++ {
		vs = append(vs, Version{ID: "p" + itoa(i), Kind: VersionPublish})
	}
	for i := 0; i < 25; i++ {
		vs = append(vs, Version{ID: "a" + itoa(i), Kind: VersionAutosave})
	}
	del := VersionsToPrune(vs, MaxPublishVersions, MaxAutosaveVersions)
	// keep 20 of each → delete 5 + 5 = 10.
	if len(del) != 10 {
		t.Fatalf("want 10 pruned, got %d (%v)", len(del), del)
	}
	// The pruned ids are the OLDEST (highest index, since newest-first).
	want := map[string]bool{}
	for i := 20; i < 25; i++ {
		want["p"+itoa(i)] = true
		want["a"+itoa(i)] = true
	}
	for _, id := range del {
		if !want[id] {
			t.Errorf("pruned a kept version: %s", id)
		}
	}
}

func TestVersionsToPrune_UnderLimitNoop(t *testing.T) {
	vs := []Version{{ID: "1", Kind: VersionPublish}, {ID: "2", Kind: VersionAutosave}}
	if del := VersionsToPrune(vs, MaxPublishVersions, MaxAutosaveVersions); len(del) != 0 {
		t.Errorf("want no prune under the limit, got %v", del)
	}
}

func validConfig(name string) Config {
	return Config{
		Template: "classic-store",
		Business: Business{Name: name},
		Sections: []Section{
			{Type: "hero", Heading: "Hi", Visible: true},
			{Type: "services", Heading: "Shop", ProductIDs: []int64{1}, Visible: true},
		},
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
