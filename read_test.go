package cove

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, WithAPIToken("tok-secret"))
}

func TestGetsBypassTheOutputCache(t *testing.T) {
	var seen []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.RawQuery)
		_, _ = w.Write([]byte(`{"id":1,"items":[],"totalCount":0}`))
	})
	ctx := context.Background()
	_, _ = c.GetVideo(ctx, 1)
	_, _ = c.GetVideo(ctx, 1)
	_, _, _ = c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 10})
	if len(seen) != 3 || seen[0] == seen[1] || !strings.HasPrefix(seen[0], "GET _cg=") {
		t.Errorf("GET queries = %q, want distinct nonces", seen)
	}
	if seen[2] != "POST " {
		t.Errorf("POST got query %q", seen[2])
	}
}

func TestErrorShapes(t *testing.T) {
	cases := []struct {
		status int
		body   string
		is     error
		msg    string
	}{
		{409, `{"message":"A tag with name \"X\" already exists."}`, ErrConflict, "already exists"},
		{409, `{"code":"STUDIO_NAME_CONFLICT","message":"taken"}`, ErrConflict, "taken"},
		{404, `{"title":"Not Found","status":404}`, ErrNotFound, "Not Found"},
	}
	for _, tc := range cases {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		})
		_, err := c.GetTag(context.Background(), 1)
		if !errors.Is(err, tc.is) || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%d %s: err = %v", tc.status, tc.body, err)
		}
	}
}

func TestAccessTokenIsStripped(t *testing.T) {
	const img = `/api/videos/5/image?max=1280&access_token=cove_pat_abc&r=1`
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/videos/find"):
			_, _ = w.Write([]byte(`{"totalCount":1,"items":[{"id":5,"imagePath":"` + img + `"}]}`))
		case strings.HasPrefix(r.URL.Path, "/api/studios/find"):
			_, _ = w.Write([]byte(`{"totalCount":1,"items":[{"id":2,"name":"S","imagePath":"` + img + `"}]}`))
		default:
			_, _ = w.Write([]byte(`{"id":5,"imagePath":"` + img + `"}`))
		}
	})
	ctx := context.Background()
	v, err := c.GetVideo(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	vs, _, _ := c.FindVideos(ctx, VideoFilter{}, ListOptions{PerPage: 1})
	s, _ := c.FindStudioByName(ctx, "S")
	for _, got := range []string{*v.ImagePath, *vs[0].ImagePath, *s.ImagePath} {
		if strings.Contains(got, "access_token") || !strings.Contains(got, "max=1280") {
			t.Errorf("imagePath = %q", got)
		}
	}
}

func TestVideoFilterRequest(t *testing.T) {
	var body map[string]any
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"totalCount":0,"items":[]}`))
	})
	no := false
	_, _, err := c.FindVideos(context.Background(), VideoFilter{
		PathIncludes: "clip", PerformerIDs: []int{3}, StudioIDs: []int{4}, HasRemoteID: &no,
	}, ListOptions{Page: 2})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(body)
	for _, want := range []string{
		`"pathCriterion":{"modifier":"includes","value":"clip"}`,
		`"performersCriterion":{"modifier":"includes","value":[3]}`,
		`"studiosCriterion":{"modifier":"includes","value":[4]}`,
		`"remoteIdCountCriterion":{"modifier":"equals","value":0}`,
		`"findFilter":{"direction":"asc","page":2,"perPage":1000,"seed":`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("request %s\nlacks %s", b, want)
		}
	}
}

// pagedNames serves items in pages of the requested size, like Cove does.
func pagedNames(t *testing.T, items []string) *Client {
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			FindFilter findFilter `json:"findFilter"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		per := 2 // smaller than requested, to force paging
		start := (q.FindFilter.Page - 1) * per
		var out []map[string]any
		for i := start; i < start+per && i < len(items); i++ {
			parts := strings.SplitN(items[i], "|", 2)
			m := map[string]any{"id": i + 1, "name": parts[0]}
			if len(parts) == 2 {
				m["disambiguation"] = parts[1]
			}
			out = append(out, m)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"totalCount": len(items), "items": out})
	})
}

func TestFindTagByNameExactAcrossPages(t *testing.T) {
	c := pagedNames(t, []string{"Anal Play", "Anal Toys", "anal", "Anal"})
	tag, err := c.FindTagByName(context.Background(), "Anal")
	if err != nil || tag.Name != "Anal" {
		t.Fatalf("got %+v, %v; want exact-case Anal from page 2", tag, err)
	}
	tag, err = c.FindTagByName(context.Background(), "ANAL")
	if err != nil || tag.Name != "anal" {
		t.Fatalf("folded: got %+v, %v", tag, err)
	}
	if _, err := c.FindTagByName(context.Background(), "Ana"); !errors.Is(err, ErrNotFound) {
		t.Errorf("substring-only = %v, want ErrNotFound", err)
	}
}

func TestFindPerformerByName(t *testing.T) {
	ctx := context.Background()
	c := pagedNames(t, []string{"Jo|actress", "Jo", "Joanna"})
	if p, err := c.FindPerformerByName(ctx, "jo"); err != nil || p.ID != 2 {
		t.Errorf("plain one: %+v, %v", p, err)
	}
	// A disambiguated Jo is someone else, even when no plain Jo exists.
	c = pagedNames(t, []string{"Jo|singer"})
	if p, err := c.FindPerformerByName(ctx, "Jo"); !errors.Is(err, ErrNotFound) {
		t.Errorf("only disambiguated = %+v, %v; want ErrNotFound", p, err)
	}
	if ps, err := c.FindPerformersByName(ctx, "jo"); err != nil || len(ps) != 1 {
		t.Errorf("FindPerformersByName = %+v, %v", ps, err)
	}
}

func TestFingerprintLookupNeedsTypeAndValue(t *testing.T) {
	c, got := recorder(t, `{"totalCount":0,"items":[]}`)
	for _, tc := range [][2]string{{"", "abc"}, {"oshash", ""}, {" ", "abc"}} {
		if _, err := c.FindVideosByFingerprint(context.Background(), tc[0], tc[1]); err == nil {
			t.Errorf("FindVideosByFingerprint(%q, %q) accepted", tc[0], tc[1])
		}
	}
	if len(*got) != 0 {
		t.Errorf("sent %d requests for invalid lookups", len(*got))
	}
}

func TestFindVideoByPathWithoutFileAccess(t *testing.T) {
	c, _ := recorder(t, `{"totalCount":1,"items":[{"id":1,"files":[{"id":1,"path":""}]}]}`)
	if _, err := c.FindVideoByPath(context.Background(), "/media/a.mp4"); !errors.Is(err, ErrNoFilePaths) {
		t.Errorf("err = %v, want ErrNoFilePaths", err)
	}
}

func TestVideoHelpers(t *testing.T) {
	two := 2
	v := Video{
		TagIDs:        []int{1, 9},
		Files:         []VideoFile{{ID: 1, Basename: "a"}, {ID: 2, Basename: "b"}},
		PrimaryFileID: &two,
	}
	if got := v.TagNames(map[int]string{1: "x"}); len(got) != 1 || got[0] != "x" {
		t.Errorf("TagNames = %v", got)
	}
	if v.PrimaryFile().Basename != "b" {
		t.Errorf("PrimaryFile = %+v", v.PrimaryFile())
	}
	if v.HasRemoteID() {
		t.Error("HasRemoteID on empty")
	}
	v.Tags = []Tag{{ID: 1, Name: "full"}}
	if got := v.TagNames(nil); got[0] != "full" {
		t.Errorf("TagNames prefers Tags: %v", got)
	}
}

func TestFindAllVideosKeepsPagesOnError(t *testing.T) {
	calls := 0
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls > 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var b strings.Builder
		b.WriteString(`{"totalCount":1500,"items":[`)
		for i := range MaxPerPage {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(`{"id":1}`)
		}
		b.WriteString(`]}`)
		_, _ = w.Write([]byte(b.String()))
	})
	vs, err := c.FindAllVideos(context.Background(), VideoFilter{}, nil)
	if err == nil || len(vs) != MaxPerPage {
		t.Errorf("got %d videos, err %v; want the first page and an error", len(vs), err)
	}
}

// Fields Cove 1.9.0 added to responses the client already reads.
func TestDecodeCove19Fields(t *testing.T) {
	var v Video
	var p Performer
	var s Status
	var st Stats
	var fp MetadataFingerprint
	var cand MetadataServerCandidate
	var ds DuplicateSearch
	var g DuplicateGroup
	var gr Group
	for _, c := range []struct {
		js  string
		out any
	}{
		{`{"openHealthIssueCount":2}`, &v},
		{`{"importWarnings":["w"]}`, &p},
		{`{"sfwMode":true}`, &s},
		{`{"estimatedCounts":["segmentCount"]}`, &st},
		{`{"submissions":3}`, &fp},
		{`{"aliases":["a"]}`, &cand},
		{`{"attachedVideoCount":1}`, &ds},
		{`{"fileHandling":"attach"}`, &g},
		{`{"orderIndexInParent":4}`, &gr},
	} {
		noErr(t, json.Unmarshal([]byte(c.js), c.out))
	}
	if v.OpenHealthIssueCount != 2 || len(p.ImportWarnings) != 1 || !s.SFWMode || len(st.EstimatedCounts) != 1 ||
		*fp.Submissions != 3 || len(cand.Aliases) != 1 || ds.AttachedVideoCount != 1 || *g.FileHandling != "attach" || *gr.OrderIndexInParent != 4 {
		t.Errorf("decoded %+v %+v %+v %+v %+v %+v %+v %+v %+v", v, p, s, st, fp, cand, ds, g, gr)
	}
}
