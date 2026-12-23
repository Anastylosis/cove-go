package cove

import (
	"context"
	"net/http"
	"time"
)

// Image is an image in the library. One from a list has TagIDs but no Tags,
// one from [Client.GetImage] Tags but no TagIDs.
type Image struct {
	ID           int            `json:"id"`
	Title        *string        `json:"title"`
	Code         *string        `json:"code"`
	Details      *string        `json:"details"`
	Photographer *string        `json:"photographer"`
	Date         *string        `json:"date"`
	Organized    bool           `json:"organized"`
	StudioID     *int           `json:"studioId"`
	StudioName   *string        `json:"studioName"`
	URLs         []string       `json:"urls"`
	Tags         []Tag          `json:"tags"`
	TagIDs       []int          `json:"tagIds"`
	Performers   []PerformerRef `json:"performers"`
	GalleryCount int            `json:"galleryCount"`
	GalleryIDs   []int          `json:"galleryIds"`
	Galleries    []GalleryRef   `json:"galleries"`
	Groups       []GroupRef     `json:"groups"`
	Files        []ImageFile    `json:"files"`
	CustomFields map[string]any `json:"customFields"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Lists leave it out.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

// ImageFile is a file of an [Image].
type ImageFile struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	Basename string `json:"basename"`
	Format   string `json:"format"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Size     int64  `json:"size"`
}

// ImageCreate is a new image. Empty fields are not sent; Organized always is.
type ImageCreate struct {
	Title        string   `json:"title,omitempty"`
	Code         string   `json:"code,omitempty"`
	Details      string   `json:"details,omitempty"`
	Photographer string   `json:"photographer,omitempty"`
	Date         string   `json:"date,omitempty"`   // YYYY, YYYY-MM or YYYY-MM-DD
	Rating       int      `json:"rating,omitempty"` // 1 to 100, per user; 0 is not sent
	Organized    bool     `json:"organized"`
	StudioID     int      `json:"studioId,omitempty"`
	URLs         []string `json:"urls,omitempty"`
	TagIDs       []int    `json:"tagIds,omitempty"`
	PerformerIDs []int    `json:"performerIds,omitempty"`
	GalleryIDs   []int    `json:"galleryIds,omitempty"`
	// Groups places the image in groups; the JSON name is Cove's.
	Groups       []VideoGroupMember `json:"groupIds,omitempty"`
	CustomFields map[string]any     `json:"customFields,omitempty"`
}

// ImageUpdate changes an image, by the rules of [VideoUpdate]: nil leaves a
// field, a set list replaces it, blank strings are refused and clearing goes
// through [Client.ClearImageFields].
type ImageUpdate struct {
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
	GalleryIDs   []int    `json:"galleryIds,omitzero"`
	// Groups places the image in groups; the JSON name is Cove's.
	Groups []VideoGroupMember `json:"groupIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// ImageField names a field [Client.ClearImageFields] can empty.
type ImageField string

// Clearable image fields. All but the title can be cleared in bulk too.
const (
	ImageFieldTitle        ImageField = "title"
	ImageFieldCode         ImageField = "code"
	ImageFieldDetails      ImageField = "details"
	ImageFieldDate         ImageField = "date"
	ImageFieldStudio       ImageField = "studioId"
	ImageFieldPhotographer ImageField = "photographer"
)

var imageClearable = []ImageField{ImageFieldTitle, ImageFieldCode, ImageFieldDetails, ImageFieldDate, ImageFieldStudio, ImageFieldPhotographer}

// ImageBulkUpdate changes many images at once, by the rules of [TagBulkUpdate].
type ImageBulkUpdate struct {
	Code          *string      `json:"code,omitempty"`
	Details       *string      `json:"details,omitempty"`
	Photographer  *string      `json:"photographer,omitempty"`
	Date          *string      `json:"date,omitempty"`
	Rating        *int         `json:"rating,omitempty"` // 0 to 100, per user
	Favorite      *bool        `json:"favorite,omitempty"`
	Organized     *bool        `json:"organized,omitempty"`
	StudioID      *int         `json:"studioId,omitempty"`
	TagIDs        []int        `json:"tagIds,omitzero"`
	TagMode       BulkMode     `json:"tagMode,omitempty"`
	PerformerIDs  []int        `json:"performerIds,omitzero"`
	PerformerMode BulkMode     `json:"performerMode,omitempty"`
	GalleryIDs    []int        `json:"galleryIds,omitzero"`
	GalleryMode   BulkMode     `json:"galleryMode,omitempty"`
	Clear         []ImageField `json:"clearFields,omitempty"`
}

// ImageFilter narrows [Client.FindImages]. The zero value matches every
// image.
type ImageFilter struct {
	PathIncludes  string // a substring of a file's path, case-insensitively
	TitleIncludes string // a substring of the title, or of the file name without one
	StudioIDs     []int  // from any of these studios
	PerformerIDs  []int  // with any of these performers
	TagIDs        []int  // with any of these tags
	GalleryIDs    []int  // in any of these galleries
	// Criteria passes any of Cove's image criteria as they are, merged in
	// last, as for [VideoFilter.Criteria].
	Criteria map[string]any
}

func (f ImageFilter) object() map[string]any {
	return itemFilter{path: f.PathIncludes, title: f.TitleIncludes, studios: f.StudioIDs, performers: f.PerformerIDs,
		tags: f.TagIDs, galleries: f.GalleryIDs, extra: f.Criteria}.object()
}

// GetImage returns one image by id; a missing id gives [ErrNotFound].
func (c *Client) GetImage(ctx context.Context, id int) (*Image, error) {
	return c.imageCall(ctx, http.MethodGet, itemPath(KindImage, id), nil)
}

// FindImages returns one page of images
// plus the total count, oldest first.
func (c *Client) FindImages(ctx context.Context, f ImageFilter, o ListOptions) ([]Image, int, error) {
	return findItems[Image](ctx, c, KindImage, f.object(), o)
}

// FindAllImages returns every image matching f, oldest first. On an error the
// pages already read are returned with it.
func (c *Client) FindAllImages(ctx context.Context, f ImageFilter) ([]Image, error) {
	return findAllPages(func(pageNum int) ([]Image, int, error) {
		return c.FindImages(ctx, f, ListOptions{Page: pageNum})
	})
}

// ImageTotals counts the images matching f and adds up the size of the largest
// file of each, without listing them.
func (c *Client) ImageTotals(ctx context.Context, f ImageFilter) (*Totals, error) {
	return c.totals(ctx, KindImage, f.object())
}

// FindImageIDs returns the ids of every image matching f, oldest first, in
// one request.
func (c *Client) FindImageIDs(ctx context.Context, f ImageFilter) ([]int, error) {
	q, err := itemQuery(f.object(), ListOptions{})
	if err != nil {
		return nil, err
	}
	var out struct {
		IDs []int `json:"ids"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/images/find-ids", q, &out); err != nil {
		return nil, err
	}
	return out.IDs, nil
}

// CreateImage creates an image record without a file and returns it.
func (c *Client) CreateImage(ctx context.Context, n ImageCreate) (*Image, error) {
	if err := checkRating(&n.Rating); err != nil {
		return nil, err
	}
	return c.imageCall(ctx, http.MethodPost, "/api/images", n)
}

// CreateImageFromFile imports the file at path, as Cove sees it, at once,
// without a scan, and returns its image. A path Cove cannot see is a 400
// [*HTTPError]; one outside the library is imported all the same. A file Cove
// already has gives the image it had, with nothing to tell so: look it up first
// if you may delete what you import.
func (c *Client) CreateImageFromFile(ctx context.Context, path string) (*Image, error) {
	return itemFromFile[Image](ctx, c, KindImage, path)
}

// UpdateImage applies u and returns the image as Cove saved it.
func (c *Client) UpdateImage(ctx context.Context, id int, u ImageUpdate) (*Image, error) {
	if err := checkRating(u.Rating); err != nil {
		return nil, err
	}
	if err := refuseBlank("ClearImageFields", map[string]*string{"title": u.Title, "code": u.Code, "details": u.Details, "date": u.Date, "photographer": u.Photographer}); err != nil {
		return nil, err
	}
	return c.imageCall(ctx, http.MethodPut, itemPath(KindImage, id), u)
}

// ClearImageFields empties the named fields in one request.
func (c *Client) ClearImageFields(ctx context.Context, id int, fields ...ImageField) (*Image, error) {
	body, err := clearItemBody(KindImage, imageClearable, fields)
	if err != nil {
		return nil, err
	}
	return c.imageCall(ctx, http.MethodPut, itemPath(KindImage, id), body)
}

// BulkUpdateImages applies u to every image in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateImages(ctx context.Context, ids []int, u ImageBulkUpdate) (int, error) {
	if err := checkRating(u.Rating); err != nil {
		return 0, err
	}
	if err := refuseBlank("Clear", map[string]*string{"code": u.Code, "details": u.Details, "date": u.Date, "photographer": u.Photographer}); err != nil {
		return 0, err
	}
	if _, err := clearBody("image (bulk)", imageClearable[1:], u.Clear); err != nil {
		return 0, err
	}
	return c.bulkUpdate(ctx, "images", ids, u)
}

// DeleteImage deletes an image; a missing id gives [ErrNotFound].
func (c *Client) DeleteImage(ctx context.Context, id int, d MediaDeletion) error {
	return c.deleteItem(ctx, KindImage, id, d)
}

// DeleteImages deletes images in a background job and returns its id;
// wait for it with [Client.WaitJob].
func (c *Client) DeleteImages(ctx context.Context, ids []int, d MediaDeletion) (string, error) {
	return c.deleteItems(ctx, KindImage, ids, d)
}

// RescanImage re-reads the image's file from disk and returns the job id. An image
// without one is a 400 [*HTTPError].
func (c *Client) RescanImage(ctx context.Context, id int) (string, error) {
	return c.startJob(ctx, itemPath(KindImage, id)+"/rescan", nil)
}

func (c *Client) imageCall(ctx context.Context, method, path string, body any) (*Image, error) {
	return itemCall[Image](ctx, c, method, path, body)
}
