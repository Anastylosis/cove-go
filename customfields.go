package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// CustomFieldType is what a custom field holds. The last ones refer to
// entities.
type CustomFieldType string

// Custom field types.
const (
	CustomFieldTypeText      CustomFieldType = "text"
	CustomFieldTypeLongText  CustomFieldType = "longText"
	CustomFieldTypeNumber    CustomFieldType = "number"
	CustomFieldTypeBoolean   CustomFieldType = "boolean"
	CustomFieldTypeDate      CustomFieldType = "date"
	CustomFieldTypeTimestamp CustomFieldType = "timestamp"
	CustomFieldTypeURL       CustomFieldType = "url"
	CustomFieldTypeEnum      CustomFieldType = "enum"
	CustomFieldTypeJSON      CustomFieldType = "json"
	CustomFieldTypeDuration  CustomFieldType = "duration"
	CustomFieldTypePercent   CustomFieldType = "percent"
	CustomFieldTypeTag       CustomFieldType = "tag"
	CustomFieldTypePerformer CustomFieldType = "performer"
	CustomFieldTypeStudio    CustomFieldType = "studio"
	CustomFieldTypeVideo     CustomFieldType = "video"
	CustomFieldTypeGallery   CustomFieldType = "gallery"
	CustomFieldTypeImage     CustomFieldType = "image"
	CustomFieldTypeGroup     CustomFieldType = "group"
)

var customFieldTypes = []CustomFieldType{CustomFieldTypeText, CustomFieldTypeLongText, CustomFieldTypeNumber, CustomFieldTypeBoolean, CustomFieldTypeDate, CustomFieldTypeTimestamp, CustomFieldTypeURL, CustomFieldTypeEnum, CustomFieldTypeJSON, CustomFieldTypeDuration, CustomFieldTypePercent, CustomFieldTypeTag, CustomFieldTypePerformer, CustomFieldTypeStudio, CustomFieldTypeVideo, CustomFieldTypeGallery, CustomFieldTypeImage, CustomFieldTypeGroup}

var customFieldKinds = []Kind{KindVideo, KindPerformer, KindTag, KindStudio, KindGallery, KindImage, KindGroup, KindFace, KindAudio, KindText}

// checkCustomField refuses what Cove would make a text field of, or drop.
func checkCustomField(typ CustomFieldType, kinds []Kind, paths []CustomFieldJSONPath) error {
	if !slices.Contains(customFieldTypes, typ) {
		return fmt.Errorf("cove: unknown custom field type %q", typ)
	}
	for _, k := range kinds {
		if !slices.Contains(customFieldKinds, k) {
			return fmt.Errorf("cove: a %q has no custom fields", k)
		}
	}
	for _, p := range paths {
		if !slices.Contains(customFieldTypes, p.Type) {
			return fmt.Errorf("cove: unknown custom field type %q", p.Type)
		}
	}
	return nil
}

// CustomField is the definition of a custom field: its key, type and the
// entities that carry it. See docs/usage.md for the types.
type CustomField struct {
	ID           int                   `json:"id"`
	Key          string                `json:"key"`
	Label        string                `json:"label"`
	Type         CustomFieldType       `json:"type"`
	EntityTypes  []Kind                `json:"entityTypes"`
	Options      []string              `json:"options"` // an enum's values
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
	Path       string          `json:"path"`
	Label      string          `json:"label"`
	Type       CustomFieldType `json:"type"`
	Filterable bool            `json:"filterable"`
	Sortable   bool            `json:"sortable"`
}

// CustomFieldCreate is a new custom field. An empty Key is made from the
// label; other empty fields are not sent.
type CustomFieldCreate struct {
	Key          string                `json:"key,omitempty"`
	Label        string                `json:"label"`
	Type         CustomFieldType       `json:"type"`
	EntityTypes  []Kind                `json:"entityTypes,omitempty"`
	Options      []string              `json:"options,omitempty"`
	Filterable   bool                  `json:"filterable"`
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
	Type         *CustomFieldType      `json:"type,omitempty"`
	EntityTypes  []Kind                `json:"entityTypes,omitzero"`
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
	if err := checkCustomField(f.Type, f.EntityTypes, f.JSONPaths); err != nil {
		return nil, err
	}
	var out CustomField
	if err := c.do(ctx, http.MethodPost, "/api/custom-fields", f, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateCustomField changes a custom field's definition.
func (c *Client) UpdateCustomField(ctx context.Context, id int, u CustomFieldUpdate) (*CustomField, error) {
	for name, v := range map[string]*string{"key": u.Key, "label": u.Label} {
		if v != nil && strings.TrimSpace(*v) == "" {
			return nil, fmt.Errorf("cove: a custom field needs a %s", name)
		}
	}
	typ := CustomFieldTypeText
	if u.Type != nil {
		typ = *u.Type
	}
	if err := checkCustomField(typ, u.EntityTypes, u.JSONPaths); err != nil {
		return nil, err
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
	for _, d := range defs {
		if err := checkCustomField(d.Type, d.EntityTypes, d.JSONPaths); err != nil {
			return nil, err
		}
	}
	var out []CustomField
	return out, c.do(ctx, http.MethodPut, "/api/custom-fields", defs, &out)
}

// DeleteCustomField deletes a custom field and its values.
func (c *Client) DeleteCustomField(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/custom-fields/%d", id), nil, nil)
}
