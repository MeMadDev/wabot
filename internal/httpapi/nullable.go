package httpapi

import "encoding/json"

// nullableString tells a JSON null (Null) from an omitted field (zero value).
type nullableString struct {
	Value string
	Null  bool
}

func (n *nullableString) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*n = nullableString{Null: true}
		return nil
	}
	*n = nullableString{}
	return json.Unmarshal(b, &n.Value)
}
