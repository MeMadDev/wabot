package outbound

import "fmt"

// BuildPayload converts a (validated) Message into the exact Cloud API JSON
// body for POST /{phone_number_id}/messages. Call Validate first; BuildPayload
// also validates defensively (ValidateSend: reserved ids only on a
// PlatformButtons message) and returns an error for unknown types.
func (m Message) BuildPayload(to string) (map[string]any, error) {
	if err := m.ValidateSend(); err != nil {
		return nil, err
	}

	base := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                to,
	}

	switch m.Type {
	case TypeText:
		base["type"] = "text"
		base["text"] = map[string]any{"body": m.Body, "preview_url": true}

	case TypeImage:
		base["type"] = "image"
		img := map[string]any{}
		if m.ImageID != "" {
			img["id"] = m.ImageID // uploaded media (Meta needn't fetch the URL)
		} else {
			img["link"] = m.ImageLink
		}
		if m.ImageCaption != "" {
			img["caption"] = m.ImageCaption
		}
		base["image"] = img

	case TypeDocument:
		base["type"] = "document"
		doc := map[string]any{"filename": m.DocumentFilename}
		if m.DocumentID != "" {
			doc["id"] = m.DocumentID // uploaded media (Meta needn't fetch the URL)
		} else {
			doc["link"] = m.DocumentLink
		}
		if m.DocumentCaption != "" {
			doc["caption"] = m.DocumentCaption
		}
		base["document"] = doc

	case TypeButtons:
		buttons := make([]map[string]any, 0, len(m.Buttons))
		for _, b := range m.Buttons {
			buttons = append(buttons, map[string]any{
				"type":  "reply",
				"reply": map[string]any{"id": b.ID, "title": b.Title},
			})
		}
		base["type"] = "interactive"
		base["interactive"] = map[string]any{
			"type":   "button",
			"body":   map[string]any{"text": m.BodyText},
			"action": map[string]any{"buttons": buttons},
		}

	case TypeList:
		sections := make([]map[string]any, 0, len(m.Sections))
		for _, s := range m.Sections {
			rows := make([]map[string]any, 0, len(s.Rows))
			for _, r := range s.Rows {
				row := map[string]any{"id": r.ID, "title": r.Title}
				if r.Description != "" {
					row["description"] = r.Description
				}
				rows = append(rows, row)
			}
			sec := map[string]any{"rows": rows}
			if s.Title != "" {
				sec["title"] = s.Title
			}
			sections = append(sections, sec)
		}
		base["type"] = "interactive"
		base["interactive"] = map[string]any{
			"type":   "list",
			"body":   map[string]any{"text": m.BodyText},
			"action": map[string]any{"button": m.ListCTA, "sections": sections},
		}

	default:
		return nil, fmt.Errorf("unknown message type %q", m.Type)
	}

	return base, nil
}
