package cove

import (
	"encoding/json"
	"fmt"
	"strings"
)

// refuseBlank fails on a set but blank string: Cove would store it as an
// empty value or clear the field, and clearing has its own calls.
func refuseBlank(clearCall string, fields map[string]*string) error {
	for name, v := range fields {
		if v != nil && strings.TrimSpace(*v) == "" {
			return fmt.Errorf("cove: blank %s would clear it; use %s", name, clearCall)
		}
	}
	return nil
}

// checkRating refuses a rating off the scale: Cove would save the nearest end.
func checkRating(r *int) error {
	if r != nil && (*r < 0 || *r > 100) {
		return fmt.Errorf("cove: rating %d is not 0 to 100", *r)
	}
	return nil
}

// clearBody builds an update that clears fields through Cove's clearFields,
// after checking each against the ones the entity accepts.
func clearBody[F ~string](kind string, allowed []F, fields []F) (map[string]any, error) {
	names := make([]string, 0, len(fields))
	for _, f := range fields {
		ok := false
		for _, a := range allowed {
			ok = ok || a == f
		}
		if !ok {
			return nil, fmt.Errorf("cove: cannot clear %s field %q", kind, f)
		}
		names = append(names, string(f))
	}
	return map[string]any{"clearFields": names}, nil
}

// mergeJSON encodes each value as a JSON object and merges their keys, later
// ones winning.
func mergeJSON(vs ...any) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	for _, v := range vs {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("cove: encode request: %w", err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("cove: encode request: %w", err)
		}
		for k, x := range m {
			out[k] = x
		}
	}
	return out, nil
}
