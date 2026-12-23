package cove

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Gallery is a set of images: a folder or archive a scan found, or one made
// by hand. One from a list lacks URLs, VideoIDs, FolderPath and Files;
// [Client.GetGallery] fills them.
type Gallery struct {
	ID    int     `json:"id"`
	Title *string `json:"title"`
	// DisplayName is the name Cove shows for a gallery without a title.
	DisplayName  *string        `json:"displayName"`
	Code         *string        `json:"code"`
	Details      *string        `json:"details"`
	Photographer *string        `json:"photographer"`
	Date         *string        `json:"date"`
	Organized    bool           `json:"organized"`
	StudioID     *int           `json:"studioId"`
	StudioName   *string        `json:"studioName"`
	URLs         []string       `json:"urls"`
	Tags         []Tag          `json:"tags"`
	Performers   []PerformerRef `json:"performers"`
	ImageCount   int            `json:"imageCount"`
	VideoCount   int            `json:"videoCount"`
	VideoIDs     []int          `json:"videoIds"`
	FolderPath   *string        `json:"folderPath"` // of a gallery made from a folder
	Files        []GalleryFile  `json:"files"`      // of a gallery made from an archive
	CustomFields map[string]any `json:"customFields"`
	// CoverPath and BackCoverPath are relative to the server root.
	CoverPath     *string   `json:"coverPath"`
	CoverImageID  *int      `json:"coverImageId"`
	BackCoverPath *string   `json:"backCoverPath"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Lists leave it out.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

func (g *Gallery) scrub() {
	scrubImage(&g.CoverPath)
	scrubImage(&g.BackCoverPath)
}

// GalleryFile is an archive a [Gallery] was made from.
type GalleryFile struct {
	ID           int           `json:"id"`
	Path         string        `json:"path"`
	Size         int64         `json:"size"`
	ModTime      time.Time     `json:"modTime"`
	Fingerprints []Fingerprint `json:"fingerprints"`
}

// GalleryCreate is a new gallery. Empty fields are not sent; Organized always is.
type GalleryCreate struct {
	Title        string         `json:"title,omitempty"`
	Code         string         `json:"code,omitempty"`
	Details      string         `json:"details,omitempty"`
	Photographer string         `json:"photographer,omitempty"`
	Date         string         `json:"date,omitempty"`   // YYYY, YYYY-MM or YYYY-MM-DD
	Rating       int            `json:"rating,omitempty"` // 1 to 100, per user; 0 is not sent
	Organized    bool           `json:"organized"`
	StudioID     int            `json:"studioId,omitempty"`
	URLs         []string       `json:"urls,omitempty"`
	TagIDs       []int          `json:"tagIds,omitempty"`
	PerformerIDs []int          `json:"performerIds,omitempty"`
	VideoIDs     []int          `json:"videoIds,omitempty"`
	CustomFields map[string]any `json:"customFields,omitempty"`
}

// GalleryUpdate changes a gallery, by the rules of [VideoUpdate]: nil leaves a
// field, a set list replaces it, blank strings are refused and clearing goes
// through [Client.ClearGalleryFields].
type GalleryUpdate struct {
	Title        *string `json:"title,omitempty"`
	Code         *string `json:"code,omitempty"`
	Details      *string `json:"details,omitempty"`
	Photographer *string `json:"photographer,omitempty"`
	Date         *string `json:"date,omitempty"`   // YYYY, YYYY-MM or YYYY-MM-DD
	Rating       *int    `json:"rating,omitempty"` // 0 to 100, per user
	Organized    *bool   `json:"organized,omitempty"`
	StudioID     *int    `json:"studioId,omitempty"`

	URLs         []string `json:"urls,omitzero"`
	TagIDs       []int    `json:"tagIds,omitzero"`
	PerformerIDs []int    `json:"performerIds,omitzero"`
	VideoIDs     []int    `json:"videoIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// GalleryField names a field [Client.ClearGalleryFields] can empty.
type GalleryField string

// Clearable gallery fields. All but the title can be cleared in bulk too.
const (
	GalleryFieldTitle        GalleryField = "title"
	GalleryFieldCode         GalleryField = "code"
	GalleryFieldDetails      GalleryField = "details"
	GalleryFieldDate         GalleryField = "date"
	GalleryFieldStudio       GalleryField = "studioId"
	GalleryFieldPhotographer GalleryField = "photographer"
)

var galleryClearable = []GalleryField{GalleryFieldTitle, GalleryFieldCode, GalleryFieldDetails, GalleryFieldDate, GalleryFieldStudio, GalleryFieldPhotographer}

// GalleryBulkUpdate changes many galleries at once, by the rules of [TagBulkUpdate].
type GalleryBulkUpdate struct {
	Code          *string        `json:"code,omitempty"`
	Details       *string        `json:"details,omitempty"`
	Photographer  *string        `json:"photographer,omitempty"`
	Date          *string        `json:"date,omitempty"`
	Rating        *int           `json:"rating,omitempty"` // 0 to 100, per user
	Favorite      *bool          `json:"favorite,omitempty"`
	Organized     *bool          `json:"organized,omitempty"`
	StudioID      *int           `json:"studioId,omitempty"`
	TagIDs        []int          `json:"tagIds,omitzero"`
	TagMode       BulkMode       `json:"tagMode,omitempty"`
	PerformerIDs  []int          `json:"performerIds,omitzero"`
	PerformerMode BulkMode       `json:"performerMode,omitempty"`
	Clear         []GalleryField `json:"clearFields,omitempty"`
}

// GalleryFilter narrows [Client.FindGalleries]. The zero value matches every
// gallery.
type GalleryFilter struct {
	PathIncludes  string // a substring of a file's or its folder's path
	TitleIncludes string // a substring of the title, case-insensitively
	StudioIDs     []int  // from any of these studios
	PerformerIDs  []int  // with any of these performers
	TagIDs        []int  // with any of these tags
	// Criteria passes any of Cove's gallery criteria as they are, merged in
	// last, as for [VideoFilter.Criteria].
	Criteria map[string]any
}

func (f GalleryFilter) object() map[string]any {
	return itemFilter{path: f.PathIncludes, title: f.TitleIncludes, studios: f.StudioIDs, performers: f.PerformerIDs,
		tags: f.TagIDs, extra: f.Criteria}.object()
}

// GetGallery returns one gallery by id; a missing id gives [ErrNotFound].
func (c *Client) GetGallery(ctx context.Context, id int) (*Gallery, error) {
	return c.galleryCall(ctx, http.MethodGet, itemPath(KindGallery, id), nil)
}

// FindGalleries returns one page of galleries
// plus the total count, oldest first.
func (c *Client) FindGalleries(ctx context.Context, f GalleryFilter, o ListOptions) ([]Gallery, int, error) {
	items, total, err := findItems[Gallery](ctx, c, KindGallery, f.object(), o)
	for i := range items {
		items[i].scrub()
	}
	return items, total, err
}

// FindAllGalleries returns every gallery matching f, oldest first. On an error the
// pages already read are returned with it.
func (c *Client) FindAllGalleries(ctx context.Context, f GalleryFilter) ([]Gallery, error) {
	return findAllPages(func(pageNum int) ([]Gallery, int, error) {
		return c.FindGalleries(ctx, f, ListOptions{Page: pageNum})
	})
}

// GalleryTotals counts the galleries matching f and adds up their file sizes,
// without listing them.
func (c *Client) GalleryTotals(ctx context.Context, f GalleryFilter) (*Totals, error) {
	return c.totals(ctx, KindGallery, f.object())
}

// CreateGallery creates an empty gallery and returns it; fill it with
// [Client.AddGalleryImages].
func (c *Client) CreateGallery(ctx context.Context, n GalleryCreate) (*Gallery, error) {
	if err := checkRating(&n.Rating); err != nil {
		return nil, err
	}
	return c.galleryCall(ctx, http.MethodPost, "/api/galleries", n)
}

// UpdateGallery applies u and returns the gallery as Cove saved it.
func (c *Client) UpdateGallery(ctx context.Context, id int, u GalleryUpdate) (*Gallery, error) {
	if err := checkRating(u.Rating); err != nil {
		return nil, err
	}
	if err := refuseBlank("ClearGalleryFields", map[string]*string{"title": u.Title, "code": u.Code, "details": u.Details, "date": u.Date, "photographer": u.Photographer}); err != nil {
		return nil, err
	}
	return c.galleryCall(ctx, http.MethodPut, itemPath(KindGallery, id), u)
}

// ClearGalleryFields empties the named fields in one request.
func (c *Client) ClearGalleryFields(ctx context.Context, id int, fields ...GalleryField) (*Gallery, error) {
	body, err := clearItemBody(KindGallery, galleryClearable, fields)
	if err != nil {
		return nil, err
	}
	return c.galleryCall(ctx, http.MethodPut, itemPath(KindGallery, id), body)
}

// BulkUpdateGalleries applies u to every gallery in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateGalleries(ctx context.Context, ids []int, u GalleryBulkUpdate) (int, error) {
	if err := checkRating(u.Rating); err != nil {
		return 0, err
	}
	if err := refuseBlank("Clear", map[string]*string{"code": u.Code, "details": u.Details, "date": u.Date, "photographer": u.Photographer}); err != nil {
		return 0, err
	}
	if _, err := clearBody("gallery (bulk)", galleryClearable[1:], u.Clear); err != nil {
		return 0, err
	}
	return c.bulkUpdate(ctx, "galleries", ids, u)
}

// DeleteGallery deletes a gallery, not the images in it nor any file; a
// missing id gives [ErrNotFound].
func (c *Client) DeleteGallery(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, itemPath(KindGallery, id), nil, nil)
}

// DeleteGalleries deletes galleries in a background job and returns its id;
// wait for it with [Client.WaitJob].
func (c *Client) DeleteGalleries(ctx context.Context, ids []int) (string, error) {
	return c.bulkDelete(ctx, "galleries", ids)
}

// RescanGallery re-reads the gallery's folder or file from disk and returns the job id. A gallery
// without one is a 400 [*HTTPError].
func (c *Client) RescanGallery(ctx context.Context, id int) (string, error) {
	return c.startJob(ctx, itemPath(KindGallery, id)+"/rescan", nil)
}

func (c *Client) galleryCall(ctx context.Context, method, path string, body any) (*Gallery, error) {
	out, err := itemCall[Gallery](ctx, c, method, path, body)
	if err != nil {
		return nil, err
	}
	out.scrub()
	return out, nil
}

// GalleryLikes returns how many likes the user gave the gallery's images and
// videos.
func (c *Client) GalleryLikes(ctx context.Context, id int) (int, error) {
	var n int
	return n, c.do(ctx, http.MethodGet, itemPath(KindGallery, id)+"/like-count", nil, &n)
}

// AddGalleryImages puts images in a gallery and returns how many were not in
// it already.
func (c *Client) AddGalleryImages(ctx context.Context, id int, imageIDs ...int) (int, error) {
	return c.galleryImages(ctx, http.MethodPost, id, imageIDs)
}

// RemoveGalleryImages takes images out of a gallery, without deleting them,
// and returns how many were in it. A missing gallery gives 0, not an error.
func (c *Client) RemoveGalleryImages(ctx context.Context, id int, imageIDs ...int) (int, error) {
	return c.galleryImages(ctx, http.MethodDelete, id, imageIDs)
}

func (c *Client) galleryImages(ctx context.Context, method string, id int, imageIDs []int) (int, error) {
	if len(imageIDs) == 0 {
		return 0, errors.New("cove: changing a gallery needs images")
	}
	var out struct {
		Added   int `json:"added"`
		Removed int `json:"removed"`
	}
	if err := c.do(ctx, method, itemPath(KindGallery, id)+"/images", map[string]any{"imageIds": imageIDs}, &out); err != nil {
		return 0, err
	}
	return out.Added + out.Removed, nil
}

// SetGalleryCover makes one of the gallery's images its cover, deleting an
// uploaded one for good. An image not in the gallery is a 400 [*HTTPError].
func (c *Client) SetGalleryCover(ctx context.Context, id, imageID int) error {
	return c.do(ctx, http.MethodPut, itemPath(KindGallery, id)+"/cover", map[string]int{"imageId": imageID}, nil)
}

// ResetGalleryCover goes back to Cove's choice, the first image, deleting an
// uploaded cover for good.
func (c *Client) ResetGalleryCover(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, itemPath(KindGallery, id)+"/cover", nil, nil)
}

// GalleryCover downloads the cover Cove shows for the gallery: the uploaded
// or chosen one, or its first image or video. None gives [ErrNotFound]. Cove
// redirects to it, so the HTTP client must follow redirects.
// [Client.EntityImage] only knows an uploaded one.
func (c *Client) GalleryCover(ctx context.Context, id, maxSize int) ([]byte, string, error) {
	return c.downloadImage(ctx, itemPath(KindGallery, id)+"/cover", maxSize)
}

// GalleryChapter is a titled place in a gallery.
type GalleryChapter struct {
	ID         int       `json:"id"`
	GalleryID  int       `json:"galleryId"`
	Title      string    `json:"title"`
	ImageIndex int       `json:"imageIndex"` // the image it starts at
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// GalleryChapters returns the gallery's chapters by image index.
func (c *Client) GalleryChapters(ctx context.Context, id int) ([]GalleryChapter, error) {
	var out []GalleryChapter
	return out, c.do(ctx, http.MethodGet, itemPath(KindGallery, id)+"/chapters", nil, &out)
}

// CreateGalleryChapter adds a chapter starting at imageIndex.
func (c *Client) CreateGalleryChapter(ctx context.Context, id int, title string, imageIndex int) (*GalleryChapter, error) {
	if strings.TrimSpace(title) == "" {
		return nil, errors.New("cove: a chapter needs a title")
	}
	return itemCall[GalleryChapter](ctx, c, http.MethodPost, itemPath(KindGallery, id)+"/chapters",
		map[string]any{"title": title, "imageIndex": imageIndex})
}

// GalleryChapterUpdate changes a chapter; nil leaves a field.
type GalleryChapterUpdate struct {
	Title      *string `json:"title,omitempty"`
	ImageIndex *int    `json:"imageIndex,omitempty"`
}

// UpdateGalleryChapter applies u and returns the chapter as saved.
func (c *Client) UpdateGalleryChapter(ctx context.Context, id, chapterID int, u GalleryChapterUpdate) (*GalleryChapter, error) {
	if u.Title != nil && strings.TrimSpace(*u.Title) == "" {
		return nil, errors.New("cove: a chapter needs a title")
	}
	return itemCall[GalleryChapter](ctx, c, http.MethodPut, chapterPath(id, chapterID), u)
}

// DeleteGalleryChapter deletes a chapter, not its images.
func (c *Client) DeleteGalleryChapter(ctx context.Context, id, chapterID int) error {
	return c.do(ctx, http.MethodDelete, chapterPath(id, chapterID), nil, nil)
}

func chapterPath(id, chapterID int) string {
	return fmt.Sprintf("%s/chapters/%d", itemPath(KindGallery, id), chapterID)
}
