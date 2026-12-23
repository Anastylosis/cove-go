package cove

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Performer is a Cove performer. Name plus Disambiguation is unique.
type Performer struct {
	ID             int            `json:"id"`
	Name           string         `json:"name"`
	Disambiguation *string        `json:"disambiguation"`
	Aliases        []string       `json:"aliases"`
	Gender         *Gender        `json:"gender"`
	Birthdate      *string        `json:"birthdate"`
	DeathDate      *string        `json:"deathDate"`
	Ethnicity      *string        `json:"ethnicity"`
	Country        *string        `json:"country"`
	EyeColor       *string        `json:"eyeColor"`
	HairColor      *string        `json:"hairColor"`
	HeightCm       *int           `json:"heightCm"`
	Weight         *int           `json:"weight"`
	Measurements   *string        `json:"measurements"`
	FakeTits       *string        `json:"fakeTits"`
	PenisLength    *float64       `json:"penisLength"`
	Circumcised    *Circumcised   `json:"circumcised"`
	CareerStart    *string        `json:"careerStart"`
	CareerEnd      *string        `json:"careerEnd"`
	Tattoos        *string        `json:"tattoos"`
	Piercings      *string        `json:"piercings"`
	Details        *string        `json:"details"`
	Favorite       bool           `json:"favorite"`
	URLs           []string       `json:"urls"`
	Tags           []Tag          `json:"tags"`
	RemoteIDs      []RemoteID     `json:"remoteIds"`
	CustomFields   map[string]any `json:"customFields"`
	// ImagePath is relative to the server root, with Cove's access_token
	// parameter removed.
	ImagePath    *string   `json:"imagePath"`
	VideoCount   int       `json:"videoCount"`
	ImageCount   int       `json:"imageCount"`
	GalleryCount int       `json:"galleryCount"`
	GroupCount   int       `json:"groupCount"`
	AudioCount   int       `json:"audioCount"`
	TextCount    int       `json:"textCount"`
	FaceCount    int       `json:"faceCount"`
	LikeCount    int       `json:"likeCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	// ImportWarnings say what the last metadata-server import could not do.
	ImportWarnings []string `json:"importWarnings"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Lists leave it out.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

// Gender is a performer's gender, as Cove spells it.
type Gender string

// Genders.
const (
	GenderMale              Gender = "Male"
	GenderFemale            Gender = "Female"
	GenderTransgenderMale   Gender = "TransgenderMale"
	GenderTransgenderFemale Gender = "TransgenderFemale"
	GenderIntersex          Gender = "Intersex"
	GenderNonBinary         Gender = "NonBinary"
)

// Circumcised says whether a performer is.
type Circumcised string

// Circumcised values.
const (
	CircumcisedCut   Circumcised = "Cut"
	CircumcisedUncut Circumcised = "Uncut"
)

// PerformerCreate is a new performer. Empty fields are not sent; dates are
// YYYY, YYYY-MM or YYYY-MM-DD.
type PerformerCreate struct {
	Name           string      `json:"name"`
	Disambiguation string      `json:"disambiguation,omitempty"`
	Aliases        []string    `json:"aliases,omitempty"`
	Gender         Gender      `json:"gender,omitempty"`
	Birthdate      string      `json:"birthdate,omitempty"`
	DeathDate      string      `json:"deathDate,omitempty"`
	Ethnicity      string      `json:"ethnicity,omitempty"`
	Country        string      `json:"country,omitempty"`
	EyeColor       string      `json:"eyeColor,omitempty"`
	HairColor      string      `json:"hairColor,omitempty"`
	HeightCm       int         `json:"heightCm,omitempty"`
	Weight         int         `json:"weight,omitempty"`
	Measurements   string      `json:"measurements,omitempty"`
	FakeTits       string      `json:"fakeTits,omitempty"`
	PenisLength    float64     `json:"penisLength,omitempty"`
	Circumcised    Circumcised `json:"circumcised,omitempty"`
	CareerStart    string      `json:"careerStart,omitempty"`
	CareerEnd      string      `json:"careerEnd,omitempty"`
	Tattoos        string      `json:"tattoos,omitempty"`
	Piercings      string      `json:"piercings,omitempty"`
	Details        string      `json:"details,omitempty"`
	// Favorite is always sent: Cove's create request requires it.
	Favorite     bool           `json:"favorite"`
	Rating       int            `json:"rating,omitempty"` // 1 to 100; 0 is not sent
	URLs         []string       `json:"urls,omitempty"`
	TagIDs       []int          `json:"tagIds,omitempty"`
	RemoteIDs    []RemoteID     `json:"remoteIds,omitempty"`
	CustomFields map[string]any `json:"customFields,omitempty"`
}

// PerformerUpdate changes a performer, by the rules of [VideoUpdate]: nil
// leaves a field, a set list replaces it, blank strings are refused and
// clearing goes through [Client.ClearPerformerFields].
type PerformerUpdate struct {
	Name           *string      `json:"name,omitempty"`
	Disambiguation *string      `json:"disambiguation,omitempty"`
	Gender         *Gender      `json:"gender,omitempty"`
	Birthdate      *string      `json:"birthdate,omitempty"`
	DeathDate      *string      `json:"deathDate,omitempty"`
	Ethnicity      *string      `json:"ethnicity,omitempty"`
	Country        *string      `json:"country,omitempty"`
	EyeColor       *string      `json:"eyeColor,omitempty"`
	HairColor      *string      `json:"hairColor,omitempty"`
	HeightCm       *int         `json:"heightCm,omitempty"`
	Weight         *int         `json:"weight,omitempty"`
	Measurements   *string      `json:"measurements,omitempty"`
	FakeTits       *string      `json:"fakeTits,omitempty"`
	PenisLength    *float64     `json:"penisLength,omitempty"`
	Circumcised    *Circumcised `json:"circumcised,omitempty"`
	CareerStart    *string      `json:"careerStart,omitempty"`
	CareerEnd      *string      `json:"careerEnd,omitempty"`
	Tattoos        *string      `json:"tattoos,omitempty"`
	Piercings      *string      `json:"piercings,omitempty"`
	Details        *string      `json:"details,omitempty"`
	Favorite       *bool        `json:"favorite,omitempty"`
	// Rating is 0 to 100, the rating of the user behind the token or
	// login; Cove has no way to unset it here.
	Rating *int `json:"rating,omitempty"`

	URLs      []string   `json:"urls,omitzero"`
	Aliases   []string   `json:"aliases,omitzero"`
	TagIDs    []int      `json:"tagIds,omitzero"`
	RemoteIDs []RemoteID `json:"remoteIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// PerformerField names a field [Client.ClearPerformerFields] can empty.
type PerformerField string

// Clearable performer fields.
const (
	PerformerFieldDisambiguation PerformerField = "disambiguation"
	PerformerFieldGender         PerformerField = "gender"
	PerformerFieldBirthdate      PerformerField = "birthdate"
	PerformerFieldDeathDate      PerformerField = "deathDate"
	PerformerFieldEthnicity      PerformerField = "ethnicity"
	PerformerFieldCountry        PerformerField = "country"
	PerformerFieldEyeColor       PerformerField = "eyeColor"
	PerformerFieldHairColor      PerformerField = "hairColor"
	PerformerFieldHeightCm       PerformerField = "heightCm"
	PerformerFieldWeight         PerformerField = "weight"
	PerformerFieldMeasurements   PerformerField = "measurements"
	PerformerFieldFakeTits       PerformerField = "fakeTits"
	PerformerFieldPenisLength    PerformerField = "penisLength"
	PerformerFieldCircumcised    PerformerField = "circumcised"
	PerformerFieldCareerStart    PerformerField = "careerStart"
	PerformerFieldCareerEnd      PerformerField = "careerEnd"
	PerformerFieldTattoos        PerformerField = "tattoos"
	PerformerFieldPiercings      PerformerField = "piercings"
	PerformerFieldDetails        PerformerField = "details"
)

var performerClearable = []PerformerField{PerformerFieldDisambiguation, PerformerFieldGender,
	PerformerFieldBirthdate, PerformerFieldDeathDate, PerformerFieldEthnicity, PerformerFieldCountry,
	PerformerFieldEyeColor, PerformerFieldHairColor, PerformerFieldHeightCm, PerformerFieldWeight,
	PerformerFieldMeasurements, PerformerFieldFakeTits, PerformerFieldPenisLength,
	PerformerFieldCircumcised, PerformerFieldCareerStart, PerformerFieldCareerEnd,
	PerformerFieldTattoos, PerformerFieldPiercings, PerformerFieldDetails}

// checkPerformer refuses a gender or circumcision Cove does not know: it would
// empty the field and report success.
func checkPerformer(g *Gender, ci *Circumcised) error {
	is := func(v string) func(string) bool { return func(k string) bool { return strings.EqualFold(k, v) } }
	if g != nil && !slices.ContainsFunc([]string{string(GenderMale), string(GenderFemale), string(GenderTransgenderMale),
		string(GenderTransgenderFemale), string(GenderIntersex), string(GenderNonBinary)}, is(string(*g))) {
		return fmt.Errorf("cove: unknown gender %q", *g)
	}
	if ci != nil && !slices.ContainsFunc([]string{string(CircumcisedCut), string(CircumcisedUncut)}, is(string(*ci))) {
		return fmt.Errorf("cove: unknown circumcised %q", *ci)
	}
	return nil
}

// UpdatePerformer applies u and returns the performer as Cove saved it. A
// name and disambiguation another performer has gives [ErrConflict].
func (c *Client) UpdatePerformer(ctx context.Context, id int, u PerformerUpdate) (*Performer, error) {
	if err := checkRating(u.Rating); err != nil {
		return nil, err
	}
	if err := refuseBlank("ClearPerformerFields", map[string]*string{"name": u.Name,
		"disambiguation": u.Disambiguation, "gender": (*string)(u.Gender), "birthdate": u.Birthdate,
		"deathDate": u.DeathDate, "ethnicity": u.Ethnicity, "country": u.Country, "eyeColor": u.EyeColor,
		"hairColor": u.HairColor, "measurements": u.Measurements, "fakeTits": u.FakeTits,
		"circumcised": (*string)(u.Circumcised), "careerStart": u.CareerStart, "careerEnd": u.CareerEnd,
		"tattoos": u.Tattoos, "piercings": u.Piercings, "details": u.Details}); err != nil {
		return nil, err
	}
	if err := checkPerformer(u.Gender, u.Circumcised); err != nil {
		return nil, err
	}
	return c.putPerformer(ctx, id, u)
}

// ClearPerformerFields empties the named fields in one request.
func (c *Client) ClearPerformerFields(ctx context.Context, id int, fields ...PerformerField) (*Performer, error) {
	body, err := clearBody("performer", performerClearable, fields)
	if err != nil {
		return nil, err
	}
	return c.putPerformer(ctx, id, body)
}

func (c *Client) putPerformer(ctx context.Context, id int, body any) (*Performer, error) {
	var p Performer
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/performers/%d", id), body, &p); err != nil {
		return nil, err
	}
	scrubImage(&p.ImagePath)
	return &p, nil
}
