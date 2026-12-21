package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// CustomField is the definition of a custom field: its key, type and the
// entities that carry it. See docs/usage.md for the types.
type CustomField struct {
	ID           int                   `json:"id"`
	Key          string                `json:"key"`
	Label        string                `json:"label"`
	Type         string                `json:"type"`
	EntityTypes  []string              `json:"entityTypes"` // video, performer, tag, …
	Options      []string              `json:"options"`     // an enum's values
	Filterable   bool                  `json:"filterable"`
	Sortable     bool                  `json:"sortable"`
	MultiValue   bool                  `json:"isMultiValue"`
	JSONPaths    []CustomFieldJSONPath `json:"jsonPaths"`
	DisplayOrder int                   `json:"displayOrder"`
	CreatedAt    *time.Time            `json:"createdAt"`
	UpdatedAt    *time.Time            `json:"updatedAt"`
}

// CustomFieldJSONPath exposes one path inside a json custom field for
// filtering and sorting.
type CustomFieldJSONPath struct {
	Path       string `json:"path"`
	Label      string `json:"label"`
	Type       string `json:"type"`
	Filterable bool   `json:"filterable"`
	Sortable   bool   `json:"sortable"`
}

// CustomFieldCreate is a new custom field. An empty Key is made from the
// label; other empty fields are not sent.
type CustomFieldCreate struct {
	Key          string                `json:"key,omitempty"`
	Label        string                `json:"label"`
	Type         string                `json:"type"`
	EntityTypes  []string              `json:"entityTypes,omitempty"`
	Options      []string              `json:"options,omitempty"`
	Filterable   bool                  `json:"filterable,omitempty"`
	Sortable     bool                  `json:"sortable,omitempty"`
	MultiValue   bool                  `json:"isMultiValue,omitempty"`
	JSONPaths    []CustomFieldJSONPath `json:"jsonPaths,omitempty"`
	DisplayOrder *int                  `json:"displayOrder,omitempty"`
}

// CustomFieldUpdate changes a custom field: nil leaves a field, a set list
// replaces it. Cove refuses a new type while values of the old one exist.
type CustomFieldUpdate struct {
	Key          *string               `json:"key,omitempty"`
	Label        *string               `json:"label,omitempty"`
	Type         *string               `json:"type,omitempty"`
	EntityTypes  []string              `json:"entityTypes,omitzero"`
	Options      []string              `json:"options,omitzero"`
	Filterable   *bool                 `json:"filterable,omitempty"`
	Sortable     *bool                 `json:"sortable,omitempty"`
	MultiValue   *bool                 `json:"isMultiValue,omitempty"`
	JSONPaths    []CustomFieldJSONPath `json:"jsonPaths,omitzero"`
	DisplayOrder *int                  `json:"displayOrder,omitempty"`
}

// CustomFieldDefinition is one definition for [Client.ReplaceCustomFields]:
// an existing field by ID, or a new one with ID 0.
type CustomFieldDefinition struct {
	ID int `json:"id,omitempty"`
	CustomFieldCreate
}

// CustomFields returns the custom field definitions, those for one entity
// kind when kind is set.
func (c *Client) CustomFields(ctx context.Context, kind Kind) ([]CustomField, error) {
	v := url.Values{}
	if kind != "" {
		v.Set("entityType", string(kind))
	}
	var out []CustomField
	return out, c.do(ctx, http.MethodGet, withQuery("/api/custom-fields", v), nil, &out)
}

// CreateCustomField defines a custom field. A key already taken gives a 400
// [*HTTPError].
func (c *Client) CreateCustomField(ctx context.Context, f CustomFieldCreate) (*CustomField, error) {
	var out CustomField
	if err := c.do(ctx, http.MethodPost, "/api/custom-fields", f, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateCustomField changes a custom field's definition.
func (c *Client) UpdateCustomField(ctx context.Context, id int, u CustomFieldUpdate) (*CustomField, error) {
	for name, v := range map[string]*string{"key": u.Key, "label": u.Label, "type": u.Type} {
		if v != nil && strings.TrimSpace(*v) == "" {
			return nil, fmt.Errorf("cove: a custom field needs a %s", name)
		}
	}
	var out CustomField
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/custom-fields/%d", id), u, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Definition is the field as [Client.ReplaceCustomFields] takes it back.
func (f CustomField) Definition() CustomFieldDefinition {
	order := f.DisplayOrder
	return CustomFieldDefinition{ID: f.ID, CustomFieldCreate: CustomFieldCreate{
		Key: f.Key, Label: f.Label, Type: f.Type, EntityTypes: f.EntityTypes, Options: f.Options,
		Filterable: f.Filterable, Sortable: f.Sortable, MultiValue: f.MultiValue,
		JSONPaths: f.JSONPaths, DisplayOrder: &order,
	}}
}

// ReplaceCustomFields makes defs the whole set of custom fields: those with
// an ID are updated, those without are created, and **every field whose ID is
// not there is deleted with its values**, one of the same key included. An
// empty set is refused. It returns the new set.
func (c *Client) ReplaceCustomFields(ctx context.Context, defs []CustomFieldDefinition) ([]CustomField, error) {
	if len(defs) == 0 {
		return nil, errors.New("cove: an empty set would delete every custom field with its values; use DeleteCustomField")
	}
	var out []CustomField
	return out, c.do(ctx, http.MethodPut, "/api/custom-fields", defs, &out)
}

// DeleteCustomField deletes a custom field and its values.
func (c *Client) DeleteCustomField(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/custom-fields/%d", id), nil, nil)
}
