package cove

import (
	"context"
	"net/http"
	"time"
)

// Audio is an audio item: a song, a recording, a podcast. One from a list has
// TagIDs but no Tags, groups or custom fields; one from [Client.GetAudio] has
// those but no TagIDs.
type Audio struct {
	ID             int            `json:"id"`
	Title          *string        `json:"title"`
	Code           *string        `json:"code"`
	Details        *string        `json:"details"`
	Date           *string        `json:"date"`
	Organized      bool           `json:"organized"`
	StudioID       *int           `json:"studioId"`
	StudioName     *string        `json:"studioName"`
	URLs           []string       `json:"urls"`
	Tags           []Tag          `json:"tags"`
	TagIDs         []int          `json:"tagIds"`
	Performers     []PerformerRef `json:"performers"`
	Tracks         []AudioTrack   `json:"tracks"`
	Files          []AudioFile    `json:"files"`
	FileCount      int            `json:"fileCount"`
	MaxDurationSec float64        `json:"maxDuration"` // of the longest file
	HasVideoFiles  bool           `json:"hasVideoFiles"`
	Groups         []GroupRef     `json:"groups"`
	CustomFields   map[string]any `json:"customFields"`
	// ImagePath is the uploaded cover, relative to the server root; nil: none.
	ImagePath *string   `json:"imagePath"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Provenance is where the fields a scraper, metadata server or extension
	// set came from. Only a single read has it.
	Provenance []FieldProvenance `json:"fieldProvenance"`
}

func (a *Audio) scrub() { scrubImage(&a.ImagePath) }

// AudioTrack is a titled part of an [Audio], such as a chapter.
type AudioTrack struct {
	ID         int      `json:"id"`
	OrderIndex int      `json:"orderIndex"`
	Title      *string  `json:"title"`
	StartSec   float64  `json:"startSec"`
	EndSec     *float64 `json:"endSec"`
}

// AudioFile is a file of an [Audio].
type AudioFile struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	Basename string `json:"basename"`
	Format   string `json:"format"`
	Size     int64  `json:"size"`
	// Duration is in seconds, BitRate in bits per second.
	Duration      float64 `json:"duration"`
	AudioCodec    string  `json:"audioCodec"`
	BitRate       int64   `json:"bitRate"`
	SampleRate    *int    `json:"sampleRate"`
	Channels      *int    `json:"channels"`
	HasVideoTrack bool    `json:"hasVideoTrack"`
}

// AudioCreate is a new audio. Empty fields are not sent; Organized always is.
type AudioCreate struct {
	Title        string   `json:"title,omitempty"`
	Code         string   `json:"code,omitempty"`
	Details      string   `json:"details,omitempty"`
	Date         string   `json:"date,omitempty"` // YYYY, YYYY-MM or YYYY-MM-DD
	Organized    bool     `json:"organized"`
	StudioID     int      `json:"studioId,omitempty"`
	URLs         []string `json:"urls,omitempty"`
	TagIDs       []int    `json:"tagIds,omitempty"`
	PerformerIDs []int    `json:"performerIds,omitempty"`
	// Groups places the audio in groups; the JSON name is Cove's.
	Groups       []VideoGroupMember `json:"groupIds,omitempty"`
	CustomFields map[string]any     `json:"customFields,omitempty"`
}

// AudioUpdate changes an audio, by the rules of [VideoUpdate]: nil leaves a
// field, a set list replaces it, blank strings are refused and clearing goes
// through [Client.ClearAudioFields].
type AudioUpdate struct {
	Title     *string `json:"title,omitempty"`
	Code      *string `json:"code,omitempty"`
	Details   *string `json:"details,omitempty"`
	Date      *string `json:"date,omitempty"` // YYYY, YYYY-MM or YYYY-MM-DD
	Organized *bool   `json:"organized,omitempty"`
	StudioID  *int    `json:"studioId,omitempty"`

	URLs         []string `json:"urls,omitzero"`
	TagIDs       []int    `json:"tagIds,omitzero"`
	PerformerIDs []int    `json:"performerIds,omitzero"`
	// Groups places the audio in groups; the JSON name is Cove's.
	Groups []VideoGroupMember `json:"groupIds,omitzero"`
	// CustomFields replaces all the custom fields: Cove deletes the values of
	// those it does not name.
	CustomFields map[string]any `json:"customFields,omitzero"`
}

// AudioField names a field [Client.ClearAudioFields] can empty.
type AudioField string

// Clearable audio fields. All but the title can be cleared in bulk too.
const (
	AudioFieldTitle   AudioField = "title"
	AudioFieldCode    AudioField = "code"
	AudioFieldDetails AudioField = "details"
	AudioFieldDate    AudioField = "date"
	AudioFieldStudio  AudioField = "studioId"
)

var audioClearable = []AudioField{AudioFieldTitle, AudioFieldCode, AudioFieldDetails, AudioFieldDate, AudioFieldStudio}

// AudioBulkUpdate changes many audios at once, by the rules of [TagBulkUpdate].
type AudioBulkUpdate struct {
	Code    *string `json:"code,omitempty"`
	Details *string `json:"details,omitempty"`
	Date    *string `json:"date,omitempty"`

	Organized         *bool          `json:"organized,omitempty"`
	StudioID          *int           `json:"studioId,omitempty"`
	TagIDs            []int          `json:"tagIds,omitzero"`
	TagMode           BulkMode       `json:"tagMode,omitempty"`
	PerformerIDs      []int          `json:"performerIds,omitzero"`
	PerformerMode     BulkMode       `json:"performerMode,omitempty"`
	CustomFields      map[string]any `json:"customFields,omitzero"`
	CustomFieldMode   BulkMode       `json:"customFieldMode,omitempty"`
	Clear             []AudioField   `json:"-"`
	ClearCustomFields []string       `json:"-"` // custom fields to empty
}

// AudioFilter narrows [Client.FindAudios]. The zero value matches every
// audio.
type AudioFilter struct {
	PathIncludes  string // a substring of a file's path, case-insensitively
	TitleIncludes string // a substring of the title, case-insensitively
	StudioIDs     []int  // from any of these studios
	PerformerIDs  []int  // with any of these performers
	TagIDs        []int  // with any of these tags
	GroupIDs      []int  // in any of these groups
	// Criteria passes any of Cove's audio criteria as they are, merged in
	// last, as for [VideoFilter.Criteria].
	Criteria map[string]any
}

func (f AudioFilter) object() map[string]any {
	return itemFilter{path: f.PathIncludes, title: f.TitleIncludes, studios: f.StudioIDs, performers: f.PerformerIDs,
		tags: f.TagIDs, groups: f.GroupIDs, extra: f.Criteria}.object()
}

// GetAudio returns one audio by id; a missing id gives [ErrNotFound].
func (c *Client) GetAudio(ctx context.Context, id int) (*Audio, error) {
	return c.audioCall(ctx, http.MethodGet, itemPath(KindAudio, id), nil)
}

// FindAudios returns one page of audios
// plus the total count, oldest first.
func (c *Client) FindAudios(ctx context.Context, f AudioFilter, o ListOptions) ([]Audio, int, error) {
	items, total, err := findItems[Audio](ctx, c, KindAudio, f.object(), o)
	for i := range items {
		items[i].scrub()
	}
	return items, total, err
}

// FindAllAudios returns every audio matching f, oldest first. On an error the
// pages already read are returned with it.
func (c *Client) FindAllAudios(ctx context.Context, f AudioFilter) ([]Audio, error) {
	return findAllPages(func(pageNum int) ([]Audio, int, error) {
		return c.FindAudios(ctx, f, ListOptions{Page: pageNum})
	})
}

// AudioTotals counts the audios matching f and adds up their length and
// size, without listing them.
func (c *Client) AudioTotals(ctx context.Context, f AudioFilter) (*Totals, error) {
	return c.totals(ctx, KindAudio, f.object())
}

// CreateAudio creates an audio record without a file and returns it.
func (c *Client) CreateAudio(ctx context.Context, n AudioCreate) (*Audio, error) {
	return c.audioCall(ctx, http.MethodPost, "/api/audios", n)
}

// CreateAudioFromFile imports the file at path, as Cove sees it, at once,
// without a scan, and returns its audio. A path Cove cannot see is a 400
// [*HTTPError]; one outside the library is imported all the same. A file Cove
// already has gives the audio it had, with nothing to tell so: look it up first
// if you may delete what you import.
func (c *Client) CreateAudioFromFile(ctx context.Context, path string) (*Audio, error) {
	out, err := itemFromFile[Audio](ctx, c, KindAudio, path)
	if err != nil {
		return nil, err
	}
	out.scrub()
	return out, nil
}

// UpdateAudio applies u and returns the audio as Cove saved it.
func (c *Client) UpdateAudio(ctx context.Context, id int, u AudioUpdate) (*Audio, error) {
	if err := refuseBlank("ClearAudioFields", map[string]*string{"title": u.Title, "code": u.Code, "details": u.Details, "date": u.Date}); err != nil {
		return nil, err
	}
	return c.audioCall(ctx, http.MethodPut, itemPath(KindAudio, id), u)
}

// ClearAudioFields empties the named fields in one request.
func (c *Client) ClearAudioFields(ctx context.Context, id int, fields ...AudioField) (*Audio, error) {
	body, err := clearItemBody(KindAudio, audioClearable, fields)
	if err != nil {
		return nil, err
	}
	return c.audioCall(ctx, http.MethodPut, itemPath(KindAudio, id), body)
}

// BulkUpdateAudios applies u to every audio in ids and returns how many
// there were: an id that does not exist is skipped.
func (c *Client) BulkUpdateAudios(ctx context.Context, ids []int, u AudioBulkUpdate) (int, error) {
	if err := refuseBlank("Clear", map[string]*string{"code": u.Code, "details": u.Details, "date": u.Date}); err != nil {
		return 0, err
	}
	body, err := clearBody("audio (bulk)", audioClearable[1:], u.Clear)
	if err != nil {
		return 0, err
	}
	names := body["clearFields"].([]string)
	for _, k := range u.ClearCustomFields {
		names = append(names, "customFields."+k)
	}
	type plain AudioBulkUpdate
	return c.bulkUpdate(ctx, "audios", ids, struct {
		plain
		Clear []string `json:"clearFields,omitempty"`
	}{plain(u), names})
}

// DeleteAudio deletes an audio; a missing id gives [ErrNotFound].
func (c *Client) DeleteAudio(ctx context.Context, id int, d MediaDeletion) error {
	return c.deleteItem(ctx, KindAudio, id, d)
}

// DeleteAudios deletes audios in a background job and returns its id;
// wait for it with [Client.WaitJob].
func (c *Client) DeleteAudios(ctx context.Context, ids []int, d MediaDeletion) (string, error) {
	return c.deleteItems(ctx, KindAudio, ids, d)
}

// RescanAudio re-reads the audio's file from disk and returns the job id. An audio
// without one is a 400 [*HTTPError].
func (c *Client) RescanAudio(ctx context.Context, id int) (string, error) {
	return c.startJob(ctx, itemPath(KindAudio, id)+"/rescan", nil)
}

func (c *Client) audioCall(ctx context.Context, method, path string, body any) (*Audio, error) {
	out, err := itemCall[Audio](ctx, c, method, path, body)
	if err != nil {
		return nil, err
	}
	out.scrub()
	return out, nil
}
