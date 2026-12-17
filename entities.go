package cove

import (
	"context"
	"fmt"
	"net/http"
	"slices"
)

// Tag is a Cove tag. Tag names and aliases share one namespace.
type Tag struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

// Performer is a Cove performer. Name plus Disambiguation is unique.
type Performer struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	Disambiguation *string  `json:"disambiguation"`
	Aliases        []string `json:"aliases"`
	URLs           []string `json:"urls"`
	ImagePath      *string  `json:"imagePath"`
}

// Studio is a Cove studio.
type Studio struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Aliases   []string `json:"aliases"`
	ParentID  *int     `json:"parentId"`
	URLs      []string `json:"urls"`
	ImagePath *string  `json:"imagePath"`
}

func scrubImage(p **string) {
	if *p != nil {
		s := stripAccessToken(**p)
		*p = &s
	}
}

// GetTag returns one tag by id; a missing id gives [ErrNotFound].
func (c *Client) GetTag(ctx context.Context, id int) (*Tag, error) {
	var t Tag
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/tags/%d", id), nil, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// GetPerformer returns one performer by id; a missing id gives [ErrNotFound].
func (c *Client) GetPerformer(ctx context.Context, id int) (*Performer, error) {
	var p Performer
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/performers/%d", id), nil, &p); err != nil {
		return nil, err
	}
	scrubImage(&p.ImagePath)
	return &p, nil
}

// GetStudio returns one studio by id; a missing id gives [ErrNotFound].
func (c *Client) GetStudio(ctx context.Context, id int) (*Studio, error) {
	var s Studio
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/studios/%d", id), nil, &s); err != nil {
		return nil, err
	}
	scrubImage(&s.ImagePath)
	return &s, nil
}

// TagLookup returns every tag's name by id, in one request. Video lists
// carry only tag ids; see [Video.TagNames].
func (c *Client) TagLookup(ctx context.Context) (map[int]string, error) {
	var tags []Tag
	if err := c.do(ctx, http.MethodGet, "/api/tags/lookup", nil, &tags); err != nil {
		return nil, err
	}
	out := make(map[int]string, len(tags))
	for _, t := range tags {
		out[t.ID] = t.Name
	}
	return out, nil
}

// Cove's name filter is a case-insensitive substring match and its equals
// modifier is case-sensitive, so exact lookups page through the substring
// results and compare here.
type nameFilter struct {
	Name             string           `json:"name,omitempty"`
	AliasesCriterion *stringCriterion `json:"aliasesCriterion,omitempty"`
}

func byName(name string) nameFilter { return nameFilter{Name: name} }

func byAlias(alias string) nameFilter {
	return nameFilter{AliasesCriterion: &stringCriterion{Value: alias, Modifier: "includes"}}
}

func findAll[T any](ctx context.Context, c *Client, path string, f nameFilter) ([]T, error) {
	return findAllSorted[T](ctx, c, path, f, "name")
}

// findAllSorted pages through a find. Sorting by id keeps page boundaries
// stable when names repeat.
func findAllSorted[T any](ctx context.Context, c *Client, path string, f nameFilter, sort string) ([]T, error) {
	var out []T
	for pageNum := 1; ; pageNum++ {
		var p page[T]
		q := filteredQuery[nameFilter]{
			FindFilter:   findFilter{Page: pageNum, PerPage: MaxPerPage, Sort: sort, Direction: "asc"},
			ObjectFilter: f,
		}
		if err := c.do(ctx, http.MethodPost, path, q, &p); err != nil {
			return nil, err
		}
		out = append(out, p.Items...)
		if len(p.Items) == 0 || len(out) >= p.TotalCount {
			return out, nil
		}
	}
}

// pickNamed prefers an exact-case match, then a case-insensitive one, the
// way stash-go does.
func pickNamed[T any](items []T, want string, names func(T) []string) (*T, bool) {
	folded := -1
	for i := range items {
		for _, n := range names(items[i]) {
			if n == want {
				return &items[i], true
			}
			if folded < 0 && foldEqual(n, want) {
				folded = i
			}
		}
	}
	if folded >= 0 {
		return &items[folded], true
	}
	return nil, false
}

// FindTagByName returns the tag with this name, case-insensitively; no
// match gives [ErrNotFound].
func (c *Client) FindTagByName(ctx context.Context, name string) (*Tag, error) {
	tags, err := findAll[Tag](ctx, c, "/api/tags/find", byName(name))
	if err != nil {
		return nil, fmt.Errorf("cove: find tag %q: %w", name, err)
	}
	if t, ok := pickNamed(tags, name, func(t Tag) []string { return []string{t.Name} }); ok {
		return t, nil
	}
	return nil, ErrNotFound
}

// FindTagByAlias returns the tag carrying this alias, case-insensitively.
func (c *Client) FindTagByAlias(ctx context.Context, alias string) (*Tag, error) {
	tags, err := findAll[Tag](ctx, c, "/api/tags/find", byAlias(alias))
	if err != nil {
		return nil, fmt.Errorf("cove: find tag alias %q: %w", alias, err)
	}
	if t, ok := pickNamed(tags, alias, func(t Tag) []string { return t.Aliases }); ok {
		return t, nil
	}
	return nil, ErrNotFound
}

// FindPerformersByName returns every performer with this exact name,
// case-insensitively; they differ by Disambiguation.
func (c *Client) FindPerformersByName(ctx context.Context, name string) ([]Performer, error) {
	ps, err := findAll[Performer](ctx, c, "/api/performers/find", byName(name))
	if err != nil {
		return nil, fmt.Errorf("cove: find performer %q: %w", name, err)
	}
	out := ps[:0]
	for _, p := range ps {
		if foldEqual(p.Name, name) {
			scrubImage(&p.ImagePath)
			out = append(out, p)
		}
	}
	return out, nil
}

// FindPerformerByName returns the performer with this name and no
// disambiguation, case-insensitively; no such performer gives
// [ErrNotFound]. Performers who share the name but carry a disambiguation
// are other people and never match: see [Client.FindPerformersByName].
func (c *Client) FindPerformerByName(ctx context.Context, name string) (*Performer, error) {
	ps, err := c.FindPerformersByName(ctx, name)
	if err != nil {
		return nil, err
	}
	plain := slices.DeleteFunc(ps, func(p Performer) bool {
		return p.Disambiguation != nil && *p.Disambiguation != ""
	})
	if p, ok := pickNamed(plain, name, func(p Performer) []string { return []string{p.Name} }); ok {
		return p, nil
	}
	return nil, ErrNotFound
}

// FindStudioByName returns the studio with this name, case-insensitively.
func (c *Client) FindStudioByName(ctx context.Context, name string) (*Studio, error) {
	ss, err := findAll[Studio](ctx, c, "/api/studios/find", byName(name))
	if err != nil {
		return nil, fmt.Errorf("cove: find studio %q: %w", name, err)
	}
	if s, ok := pickNamed(ss, name, func(s Studio) []string { return []string{s.Name} }); ok {
		scrubImage(&s.ImagePath)
		return s, nil
	}
	return nil, ErrNotFound
}

// FindStudioByAlias returns the studio carrying this alias, case-insensitively.
func (c *Client) FindStudioByAlias(ctx context.Context, alias string) (*Studio, error) {
	ss, err := findAll[Studio](ctx, c, "/api/studios/find", byAlias(alias))
	if err != nil {
		return nil, fmt.Errorf("cove: find studio alias %q: %w", alias, err)
	}
	if s, ok := pickNamed(ss, alias, func(s Studio) []string { return s.Aliases }); ok {
		scrubImage(&s.ImagePath)
		return s, nil
	}
	return nil, ErrNotFound
}

// FindAllPerformers returns every performer, in id order.
func (c *Client) FindAllPerformers(ctx context.Context) ([]Performer, error) {
	ps, err := findAllSorted[Performer](ctx, c, "/api/performers/find", nameFilter{}, "id")
	if err != nil {
		return nil, fmt.Errorf("cove: list performers: %w", err)
	}
	for i := range ps {
		scrubImage(&ps[i].ImagePath)
	}
	return ps, nil
}

// FindAllStudios returns every studio, in id order.
func (c *Client) FindAllStudios(ctx context.Context) ([]Studio, error) {
	ss, err := findAllSorted[Studio](ctx, c, "/api/studios/find", nameFilter{}, "id")
	if err != nil {
		return nil, fmt.Errorf("cove: list studios: %w", err)
	}
	for i := range ss {
		scrubImage(&ss[i].ImagePath)
	}
	return ss, nil
}
