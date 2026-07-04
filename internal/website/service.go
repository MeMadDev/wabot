package website

import (
	"errors"
	"fmt"
	"strings"
)

// Publish/restore orchestration lives in this leaf package (not httpapi) so it
// composes the domain types it needs — Store, Config.Validate, ValidSlug — and is
// unit-testable with a mock Store. The HTTP handlers stay thin: authenticate, gate
// entitlement, call these, and map the sentinel errors below to status codes.

var (
	// ErrNoSite — publish attempted before any site exists.
	ErrNoSite = errors.New("build your site before publishing")
	// ErrBadSlug — the resolved slug is malformed/reserved.
	ErrBadSlug = errors.New("invalid address: use 3-40 letters, numbers, or hyphens")
	// ErrSlugTaken — another workspace already owns the slug.
	ErrSlugTaken = errors.New("that address is taken, try another")
	// ErrVersionNotFound — restore referenced a snapshot not in this workspace.
	ErrVersionNotFound = errors.New("version not found")
	// ErrInvalidConfig wraps a Validate failure (→ HTTP 400). Store errors are
	// returned unwrapped (→ HTTP 500), so the handler can tell them apart.
	ErrInvalidConfig = errors.New("invalid website content")
)

// PublishSite promotes a workspace's editable config (draft ?? live) to live. It
// reads the editable config, resolves + uniqueness-checks the slug, RE-VALIDATES
// against the CURRENT catalogue (dropping dangling product ids so live never
// references a deleted product — §8.5), then atomically promotes the draft. The
// atomic write + publish snapshot happen inside PublishDraft (one transaction).
//
// wantSlug is the owner's explicit choice ("" = keep/derive). catalogue is the set
// of currently-valid product ids (nil skips the existence filter).
func PublishSite(ws Store, wsID, wantSlug string, catalogue map[int64]bool) (EditableSite, error) {
	es, err := ws.GetEditable(wsID)
	if err != nil {
		return EditableSite{}, err
	}
	if !es.Exists {
		return es, ErrNoSite
	}
	slug := strings.ToLower(strings.TrimSpace(wantSlug))
	if slug == "" {
		slug = es.Slug
	}
	if slug == "" {
		slug = Slugify(es.Config.Business.Name)
	}
	if !ValidSlug(slug) {
		return es, ErrBadSlug
	}
	if slug != es.Slug {
		taken, terr := ws.SlugTaken(slug, wsID)
		if terr != nil {
			return es, terr
		}
		if taken {
			return es, ErrSlugTaken
		}
	}
	cfg := es.Config
	if verr := cfg.Validate(TemplateExists, catalogue); verr != nil {
		return es, fmt.Errorf("%w: %v", ErrInvalidConfig, verr)
	}
	return ws.PublishDraft(wsID, slug, cfg)
}

// RestoreVersion writes a stored snapshot into the DRAFT (never the live column):
// the owner reviews it, then publishes. GetVersion is WORKSPACE-SCOPED (no
// cross-tenant reads) and upgrades the snapshot on-read. The snapshot is
// normalised without the catalogue filter — dangling ids in a draft are harmless
// (dropped at publish).
func RestoreVersion(ws Store, wsID, versionID string) (EditableSite, error) {
	v, found, err := ws.GetVersion(wsID, versionID)
	if err != nil {
		return EditableSite{}, err
	}
	if !found {
		return EditableSite{}, ErrVersionNotFound
	}
	cfg := v.Config
	if verr := cfg.Validate(TemplateExists, nil); verr != nil {
		return EditableSite{}, fmt.Errorf("%w: %v", ErrInvalidConfig, verr)
	}
	return ws.SaveDraft(wsID, cfg.Template, cfg)
}
