package cove

import "time"

// Group is a Cove group: an ordered set of videos and other items, static
// or, when Kind is "dynamic", filled by a saved query.
type Group struct {
	ID                   int            `json:"id"`
	Name                 string         `json:"name"`
	Aliases              *string        `json:"aliases"` // one string, as Cove stores it
	Date                 *string        `json:"date"`
	StudioID             *int           `json:"studioId"`
	StudioName           *string        `json:"studioName"`
	Director             *string        `json:"director"`
	Description          *string        `json:"description"`
	URLs                 []string       `json:"urls"`
	Tags                 []Tag          `json:"tags"`
	Kind                 string         `json:"kind"` // static or dynamic
	IsCompilation        bool           `json:"isCompilation"`
	ShowInVideoLists     bool           `json:"showInVideoLists"`
	AllowedHostTypes     []string       `json:"allowedHostTypes"`
	SortOrder            int            `json:"sortOrder"`
	QuerySourceKey       *string        `json:"querySourceKey"`
	QueryJSON            *string        `json:"queryJson"`
	LastResolvedAt       *time.Time     `json:"lastResolvedAt"`
	CachedItemCount      *int           `json:"cachedItemCount"`
	CustomFields         map[string]any `json:"customFields"`
	FrontImagePath       *string        `json:"frontImagePath"`
	BackImagePath        *string        `json:"backImagePath"`
	VideoCount           int            `json:"videoCount"`
	ItemCount            int            `json:"itemCount"`
	SubGroupCount        int            `json:"subGroupCount"`
	ContainingGroupCount int            `json:"containingGroupCount"`
	ImageCount           int            `json:"imageCount"`
	AudioCount           int            `json:"audioCount"`
	TextCount            int            `json:"textCount"`
	GalleryCount         int            `json:"galleryCount"`
	PerformerCount       int            `json:"performerCount"`
	StudioCount          int            `json:"studioCount"`
	TagItemCount         int            `json:"tagItemCount"`
	FaceCount            int            `json:"faceCount"`
	SegmentCount         int            `json:"segmentCount"`
	CreatedAt            time.Time      `json:"createdAt"`
	UpdatedAt            time.Time      `json:"updatedAt"`
	// OrderIndexInParent is the group's place in the group listing it as a
	// sub-group.
	OrderIndexInParent *int `json:"orderIndexInParent"`
}

func (g *Group) scrub() {
	scrubImage(&g.FrontImagePath)
	scrubImage(&g.BackImagePath)
}
