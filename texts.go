package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Text is a text item: a document, or a sidecar such as a .srt that a library
// scan found next to a video. One from a list has TagIDs but no Tags, groups
// or custom fields; one from [Client.GetText] has those but no TagIDs.
type Text struct {
	ID           int            `json:"id"`
	Title        *string        `json:"title"`
	Code         *string        `json:"code"`
	Details      *string        `json:"details"`
	Date         *string        `json:"date"`
	Organized    bool           `json:"organized"`
	StudioID     *int           `json:"studioId"`
	StudioName   *string        `json:"studioName"`
	URLs         []string       `json:"urls"`
	Tags         []Tag          `json:"tags"`
	TagIDs       []int          `json:"tagIds"`
	Performers   []PerformerRef `json:"performers"`
	Files        []TextFile     `json:"files"`
	FileCount    int            `json:"fileCount"`
	MaxWordCount *int           `json:"maxWordCount"`
	MaxPageCount *int           `json:"maxPageCount"`
	Groups       []GroupRef     `json:"groups"`
	CustomFields map[string]any `json:"customFields"`
	// ImagePath is the uploaded cover, relative to the server root; nil: none.
	ImagePath *string   `json:"imagePath"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Only a single read has it.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

func (t *Text) scrub() { scrubImage(&t.ImagePath) }

// TextFile is a file of a [Text]. Its ID is what [Client.MoveFiles] takes.
type TextFile struct {
	ID        int     `json:"id"`
	Path      string  `json:"path"`
	Basename  string  `json:"basename"`
	Format    string  `json:"format"`
	Size      int64   `json:"size"`
	WordCount *int    `json:"wordCount"`
	PageCount *int    `json:"pageCount"`
	Excerpt   *string `json:"excerptText"`
}

// TextCreate is a new text. Empty fields are not sent; Organized always is.
type TextCreate struct {
	Title        string   `json:"title,omitempty"`
	Code         string   `json:"code,omitempty"`
	Details      string   `json:"details,omitempty"`
	Date         string   `json:"date,omitempty"` // YYYY, YYYY-MM or YYYY-MM-DD
	Organized    bool     `json:"organized"`
	StudioID     int      `json:"studioId,omitempty"`
	URLs         []string `json:"urls,omitempty"`
	TagIDs       []int    `json:"tagIds,omitempty"`
	PerformerIDs []int    `json:"performerIds,omitempty"`
	// Groups places the text in groups; the JSON name is Cove's.
	Groups       []VideoGroupMember `json:"groupIds,omitempty"`
	CustomFields map[string]any     `json:"customFields,omitempty"`
}

// TextUpdate changes a text, by the rules of [VideoUpdate]: nil leaves a
// field, a set list replaces it, blank strings are refused and clearing goes
// through [Client.ClearTextFields].
type TextUpdate struct {
	Title     *string `json:"title,omitempty"`
	Code      *string `json:"code,omitempty"`
	Details   *string `json:"details,omitempty"`
	Date      *string `json:"date,omitempty"` // YYYY, YYYY-MM or YYYY-MM-DD
	Organized *bool   `json:"organized,omitempty"`
	StudioID  *int    `json:"studioId,omitempty"`

	URLs         []string `json:"urls,omitzero"`
	TagIDs       []int    `json:"tagIds,omitzero"`
	PerformerIDs []int    `json:"performerIds,omitzero"`
	// Groups places the text in groups; the JSON name is Cove's.
	Groups []VideoGroupMember `json:"groupIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// TextField names a field [Client.ClearTextFields] can empty.
type TextField string

// Clearable text fields. All but the title can be cleared in bulk too.
const (
	TextFieldTitle   TextField = "title"
	TextFieldCode    TextField = "code"
	TextFieldDetails TextField = "details"
	TextFieldDate    TextField = "date"
	TextFieldStudio  TextField = "studioId"
)

var textClearable = []TextField{TextFieldTitle, TextFieldCode, TextFieldDetails, TextFieldDate, TextFieldStudio}

// TextBulkUpdate changes many texts at once, by the rules of [TagBulkUpdate].
type TextBulkUpdate struct {
	Code    *string `json:"code,omitempty"`
	Details *string `json:"details,omitempty"`
	Date    *string `json:"date,omitempty"`

	Organized     *bool       `json:"organized,omitempty"`
	StudioID      *int        `json:"studioId,omitempty"`
	TagIDs        []int       `json:"tagIds,omitzero"`
	TagMode       BulkMode    `json:"tagMode,omitempty"`
	PerformerIDs  []int       `json:"performerIds,omitzero"`
	PerformerMode BulkMode    `json:"performerMode,omitempty"`
	Clear         []TextField `json:"clearFields,omitempty"`
}

// TextFilter narrows [Client.FindTexts]. The zero value matches every
// text.
type TextFilter struct {
	PathIncludes  string // a substring of a file's path, case-insensitively
	TitleIncludes string // a substring of the title, case-insensitively
	StudioIDs     []int  // from any of these studios
	PerformerIDs  []int  // with any of these performers
	TagIDs        []int  // with any of these tags
	GroupIDs      []int  // in any of these groups
	// Criteria passes any of Cove's text criteria as they are, merged in
	// last, as for [VideoFilter.Criteria].
	Criteria map[string]any
}

func (f TextFilter) object() map[string]any {
	return itemFilter{path: f.PathIncludes, title: f.TitleIncludes, studios: f.StudioIDs, performers: f.PerformerIDs,
		tags: f.TagIDs, groups: f.GroupIDs, extra: f.Criteria}.object()
}

// GetText returns one text by id; a missing id gives [ErrNotFound].
func (c *Client) GetText(ctx context.Context, id int) (*Text, error) {
	return c.textCall(ctx, http.MethodGet, itemPath(KindText, id), nil)
}

// FindTexts returns one page of texts
// plus the total count, oldest first.
func (c *Client) FindTexts(ctx context.Context, f TextFilter, o ListOptions) ([]Text, int, error) {
	items, total, err := findItems[Text](ctx, c, KindText, f.object(), o)
	for i := range items {
		items[i].scrub()
	}
	return items, total, err
}

// FindAllTexts returns every text matching f, oldest first. On an error the
// pages already read are returned with it.
func (c *Client) FindAllTexts(ctx context.Context, f TextFilter) ([]Text, error) {
	return findAllPages(func(pageNum int) ([]Text, int, error) {
		return c.FindTexts(ctx, f, ListOptions{Page: pageNum})
	})
}

// TextTotals counts the texts matching f and adds up their file sizes,
// without listing them.
func (c *Client) TextTotals(ctx context.Context, f TextFilter) (*Totals, error) {
	return c.totals(ctx, KindText, f.object())
}

// CreateText creates a text record without a file and returns it.
func (c *Client) CreateText(ctx context.Context, n TextCreate) (*Text, error) {
	return c.textCall(ctx, http.MethodPost, "/api/texts", n)
}

// CreateTextFromFile imports the file at path, as Cove sees it, at once,
// without a scan, and returns its text. A path Cove cannot see is a 400
// [*HTTPError]; one outside the library is imported all the same. A file Cove
// already has gives the text it had, with nothing to tell so: look it up first
// if you may delete what you import.
func (c *Client) CreateTextFromFile(ctx context.Context, path string) (*Text, error) {
	out, err := itemFromFile[Text](ctx, c, KindText, path)
	if err != nil {
		return nil, err
	}
	out.scrub()
	return out, nil
}

// UpdateText applies u and returns the text as Cove saved it.
func (c *Client) UpdateText(ctx context.Context, id int, u TextUpdate) (*Text, error) {
	if err := refuseBlank("ClearTextFields", map[string]*string{"title": u.Title, "code": u.Code, "details": u.Details, "date": u.Date}); err != nil {
		return nil, err
	}
	return c.textCall(ctx, http.MethodPut, itemPath(KindText, id), u)
}

// ClearTextFields empties the named fields in one request.
func (c *Client) ClearTextFields(ctx context.Context, id int, fields ...TextField) (*Text, error) {
	body, err := clearItemBody(KindText, textClearable, fields)
	if err != nil {
		return nil, err
	}
	return c.textCall(ctx, http.MethodPut, itemPath(KindText, id), body)
}

// BulkUpdateTexts applies u to every text in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateTexts(ctx context.Context, ids []int, u TextBulkUpdate) (int, error) {
	if err := refuseBlank("Clear", map[string]*string{"code": u.Code, "details": u.Details, "date": u.Date}); err != nil {
		return 0, err
	}
	if _, err := clearBody("text (bulk)", textClearable[1:], u.Clear); err != nil {
		return 0, err
	}
	return c.bulkUpdate(ctx, "texts", ids, u)
}

// DeleteText deletes a text; a missing id gives [ErrNotFound].
func (c *Client) DeleteText(ctx context.Context, id int, d MediaDeletion) error {
	return c.deleteItem(ctx, KindText, id, d)
}

// DeleteTexts deletes texts in a background job and returns its id;
// wait for it with [Client.WaitJob].
func (c *Client) DeleteTexts(ctx context.Context, ids []int, d MediaDeletion) (string, error) {
	return c.deleteItems(ctx, KindText, ids, d)
}

// RescanText re-reads the text's file from disk and returns the job id. A text
// without one is a 400 [*HTTPError].
func (c *Client) RescanText(ctx context.Context, id int) (string, error) {
	return c.startJob(ctx, itemPath(KindText, id)+"/rescan", nil)
}

func (c *Client) textCall(ctx context.Context, method, path string, body any) (*Text, error) {
	out, err := itemCall[Text](ctx, c, method, path, body)
	if err != nil {
		return nil, err
	}
	out.scrub()
	return out, nil
}

// FindTextsByPath returns every text with a file whose path contains
// substring, case-insensitively. A sidecar a video rescan attached as a
// caption, but no library scan has seen, is not a text.
func (c *Client) FindTextsByPath(ctx context.Context, substring string) ([]Text, error) {
	if strings.TrimSpace(substring) == "" {
		return nil, errors.New("cove: text lookup needs a path")
	}
	return c.FindAllTexts(ctx, TextFilter{PathIncludes: substring})
}

// FindTextByPath returns the text owning the file at path exactly; no match
// gives [ErrNotFound]; a token that cannot read paths, [ErrNoFilePaths].
func (c *Client) FindTextByPath(ctx context.Context, path string) (*Text, error) {
	ts, err := c.FindTextsByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	blank := false
	for i := range ts {
		for _, f := range ts[i].Files {
			if f.Path == path {
				return &ts[i], nil
			}
			blank = blank || f.Path == ""
		}
	}
	if blank {
		return nil, ErrNoFilePaths
	}
	return nil, ErrNotFound
}

// ReadText returns the content of a text item's file as stored on disk, such
// as a subtitle's bytes; a missing id gives [ErrNotFound].
func (c *Client) ReadText(ctx context.Context, textID int) ([]byte, error) {
	var b rawBody
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/texts/%d/file", textID), nil, &b); err != nil {
		return nil, err
	}
	return b, nil
}

// TextContent is a text's content prepared for display.
type TextContent struct {
	Format     string `json:"format"`
	RenderMode string `json:"renderMode"`
	Content    string `json:"content"`
}

// TextContent returns the text's content as Cove prepares it for display;
// [Client.ReadText] returns the file itself.
func (c *Client) TextContent(ctx context.Context, id int) (*TextContent, error) {
	return itemCall[TextContent](ctx, c, http.MethodGet, itemPath(KindText, id)+"/content", nil)
}
