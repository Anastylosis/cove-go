package cove

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

type recorded struct {
	method, path, contentType string
	body                      []byte
}

// recorder answers every request with reply and records what was sent.
func recorder(t *testing.T, reply string) (*Client, *[]recorded) {
	var got []recorded
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, recorded{r.Method, r.URL.Path, r.Header.Get("Content-Type"), b})
		_, _ = w.Write([]byte(reply))
	})
	return c, &got
}

func TestUpdateVideoSendsOnlySetFields(t *testing.T) {
	c, got := recorder(t, `{"id":7,"title":"T"}`)
	title, org := "T", true
	v, err := c.UpdateVideo(context.Background(), 7, VideoUpdate{Title: &title, Organized: &org})
	if err != nil || v.ID != 7 {
		t.Fatal(v, err)
	}
	r := (*got)[0]
	if r.method != "PUT" || r.path != "/api/videos/7" || string(r.body) != `{"title":"T","organized":true}` {
		t.Errorf("sent %s %s %s", r.method, r.path, r.body)
	}
}

func TestUpdateVideoRefusesBlankStrings(t *testing.T) {
	c, got := recorder(t, `{"id":7}`)
	for _, blank := range []string{"", " ", "\t\n"} {
		b := blank
		if _, err := c.UpdateVideo(context.Background(), 7, VideoUpdate{Title: &b}); err == nil {
			t.Errorf("UpdateVideo(title %q) accepted", blank)
		}
	}
	if len(*got) != 0 {
		t.Errorf("sent %d requests", len(*got))
	}
}

func TestClearVideoFields(t *testing.T) {
	c, got := recorder(t, `{"id":7}`)
	if _, err := c.ClearVideoFields(context.Background(), 7, FieldTitle, FieldDetails, FieldDate, FieldStudio); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal((*got)[0].body, &body)
	if body["title"] != "" || body["details"] != "" {
		t.Errorf("strings not blanked: %s", (*got)[0].body)
	}
	if cf, _ := json.Marshal(body["clearFields"]); string(cf) != `["date","studioId"]` {
		t.Errorf("clearFields = %s", cf)
	}
	if _, err := c.ClearVideoFields(context.Background(), 7, "rating"); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestBulkTagAndPerformerEdits(t *testing.T) {
	c, got := recorder(t, `{"updated":1}`)
	ctx := context.Background()
	_ = c.AddVideoTags(ctx, 3, 1, 2)
	_ = c.RemoveVideoPerformers(ctx, 3, 9)
	_ = c.AddVideoTags(ctx, 3) // nothing to send
	want := []string{
		`{"ids":[3],"tagIds":[1,2],"tagMode":"add"}`,
		`{"ids":[3],"performerIds":[9],"performerMode":"remove"}`,
	}
	if len(*got) != len(want) {
		t.Fatalf("%d requests, want %d", len(*got), len(want))
	}
	for i, w := range want {
		if r := (*got)[i]; r.path != "/api/videos/bulk" || string(r.body) != w {
			t.Errorf("request %d = %s %s, want %s", i, r.path, r.body, w)
		}
	}
}

func TestBulkOnMissingVideo(t *testing.T) {
	c, _ := recorder(t, `{"updated":0}`)
	if err := c.AddVideoTags(context.Background(), 99, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestURLEditsReadThenReplace(t *testing.T) {
	var puts []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			puts = append(puts, string(b))
		}
		_, _ = w.Write([]byte(`{"id":1,"urls":["a","b"]}`))
	})
	ctx := context.Background()
	_ = c.AddVideoURLs(ctx, 1, "b", "c")
	_ = c.RemoveVideoURLs(ctx, 1, "a", "b")
	_ = c.AddVideoURLs(ctx, 1, "a") // already there: no write
	want := []string{`{"urls":["a","b","c"]}`, `{"urls":[]}`}
	if strings.Join(puts, "|") != strings.Join(want, "|") {
		t.Errorf("PUTs = %q, want %q", puts, want)
	}
}

func TestSetImageMultipart(t *testing.T) {
	c, got := recorder(t, `{"blobId":"x"}`)
	if err := c.SetEntityImage(context.Background(), KindVideo, 5, strings.NewReader("JPEGDATA"), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	r := (*got)[0]
	mt, params, _ := mime.ParseMediaType(r.contentType)
	if r.path != "/api/videos/5/image" || mt != "multipart/form-data" {
		t.Fatalf("sent %s %s", r.path, r.contentType)
	}
	part, err := multipart.NewReader(strings.NewReader(string(r.body)), params["boundary"]).NextPart()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(part)
	if part.FormName() != "file" || part.Header.Get("Content-Type") != "image/jpeg" || string(data) != "JPEGDATA" {
		t.Errorf("part %q %q %q", part.FormName(), part.Header.Get("Content-Type"), data)
	}
}

func TestCreateConflict(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":"PERFORMER_NAME_CONFLICT","message":"exists"}`))
	})
	_, err := c.CreatePerformer(context.Background(), PerformerCreate{Name: "X"})
	var he *HTTPError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &he) || he.Code != "PERFORMER_NAME_CONFLICT" {
		t.Errorf("err = %v", err)
	}
}

func TestCreatesSendWhatCoveRequires(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":1}`)
	_, _ = c.CreateTag(ctx, TagCreate{Name: "T"})
	_, _ = c.CreatePerformer(ctx, PerformerCreate{Name: "P"})
	_, _ = c.CreateStudio(ctx, StudioCreate{Name: "S", Organized: true})
	wantReq(t, *got, 0, "POST", "/api/tags", `{"name":"T","favorite":false}`)
	wantReq(t, *got, 1, "POST", "/api/performers", `{"name":"P","favorite":false}`)
	wantReq(t, *got, 2, "POST", "/api/studios", `{"name":"S","favorite":false,"organized":true}`)
}

func TestEntityByIDRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":3,"name":"N"}`)
	calls := []struct {
		do           func() error
		method, path string
	}{
		{func() error { _, err := c.GetTag(ctx, 3); return err }, "GET", "/api/tags/3"},
		{func() error { _, err := c.GetPerformer(ctx, 3); return err }, "GET", "/api/performers/3"},
		{func() error { _, err := c.GetStudio(ctx, 3); return err }, "GET", "/api/studios/3"},
		{func() error { return c.DeleteTag(ctx, 3) }, "DELETE", "/api/tags/3"},
		{func() error { return c.DeletePerformer(ctx, 3) }, "DELETE", "/api/performers/3"},
		{func() error { return c.DeleteStudio(ctx, 3) }, "DELETE", "/api/studios/3"},
		{func() error { return c.DeleteEntityImage(ctx, KindVideo, 3) }, "DELETE", "/api/videos/3/image"},
	}
	for i, call := range calls {
		if err := call.do(); err != nil {
			t.Errorf("%s %s: %v", call.method, call.path, err)
		}
		wantReq(t, *got, i, call.method, call.path, "")
	}
}

func TestTagLookup(t *testing.T) {
	c, got := replier(t, 200, `[{"id":1,"name":"a"},{"id":2,"name":"b"}]`)
	m, err := c.TagNames(context.Background())
	if err != nil || len(m) != 2 || m[2] != "b" {
		t.Errorf("TagNames = %v, %v", m, err)
	}
	wantReq(t, *got, 0, "GET", "/api/tags/lookup", "")
}

func TestEntityUpdatesAndClears(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":3,"name":"N","imagePath":"/api/performers/3/image?access_token=tok-secret"}`)
	name, fav, h := "New", true, 170
	_, _ = c.UpdateTag(ctx, 3, TagUpdate{Name: &name, Aliases: []string{}, ParentIDs: []int{1}})
	_, _ = c.ClearTagFields(ctx, 3, TagFieldDescription, TagFieldTagGroup)
	p, err := c.UpdatePerformer(ctx, 3, PerformerUpdate{Favorite: &fav, HeightCm: &h, TagIDs: []int{}})
	if err != nil || p.ImagePath == nil || strings.Contains(*p.ImagePath, "tok-secret") {
		t.Errorf("UpdatePerformer = %+v, %v", p, err)
	}
	_, _ = c.ClearPerformerFields(ctx, 3, PerformerFieldBirthdate, PerformerFieldDetails)
	_, _ = c.UpdateStudio(ctx, 3, StudioUpdate{Name: &name, URLs: []string{"https://studio.test/"}})
	_, _ = c.ClearStudioFields(ctx, 3, StudioFieldParent)
	wantReq(t, *got, 0, "PUT", "/api/tags/3", `{"name":"New","aliases":[],"parentIds":[1]}`)
	wantReq(t, *got, 1, "PUT", "/api/tags/3", `{"clearFields":["description","tagGroupId"]}`)
	wantReq(t, *got, 2, "PUT", "/api/performers/3", `{"heightCm":170,"favorite":true,"tagIds":[]}`)
	wantReq(t, *got, 3, "PUT", "/api/performers/3", `{"clearFields":["birthdate","details"]}`)
	wantReq(t, *got, 4, "PUT", "/api/studios/3", `{"name":"New","urls":["https://studio.test/"]}`)
	wantReq(t, *got, 5, "PUT", "/api/studios/3", `{"clearFields":["parentId"]}`)

	blank := " "
	if _, err := c.UpdateTag(ctx, 3, TagUpdate{Description: &blank}); err == nil || !strings.Contains(err.Error(), "ClearTagFields") {
		t.Errorf("blank tag description = %v", err)
	}
	if _, err := c.UpdatePerformer(ctx, 3, PerformerUpdate{Country: &blank}); err == nil {
		t.Error("blank performer country accepted")
	}
	if _, err := c.ClearStudioFields(ctx, 3, StudioField("name")); err == nil {
		t.Error("clearing a studio's name accepted")
	}
	if len(*got) != 6 {
		t.Errorf("%d requests, want the refused ones unsent", len(*got))
	}
}
