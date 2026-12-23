package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFindAllPerformersPagesInIDOrder(t *testing.T) {
	var sorts []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			FindFilter findFilter `json:"findFilter"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		if r.URL.Path != "/api/performers/find" {
			t.Errorf("path = %s", r.URL.Path)
		}
		sorts = append(sorts, q.FindFilter.Sort+" "+q.FindFilter.Direction)
		var items []string
		start := (q.FindFilter.Page - 1) * q.FindFilter.PerPage
		for i := start; i < min(start+q.FindFilter.PerPage, 1001); i++ {
			items = append(items, fmt.Sprintf(`{"id":%d,"name":"same","aliases":["a%d"],"imagePath":"http://h/i?access_token=x"}`, i+1, i))
		}
		_, _ = fmt.Fprintf(w, `{"totalCount":1001,"items":[%s]}`, strings.Join(items, ","))
	})
	ps, err := c.FindAllPerformers(context.Background(), PerformerFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1001 || ps[1000].ID != 1001 || ps[0].Aliases[0] != "a0" {
		t.Fatalf("got %d performers, last %+v", len(ps), ps[len(ps)-1])
	}
	if strings.Contains(*ps[0].ImagePath, "access_token") {
		t.Errorf("image path keeps the token: %s", *ps[0].ImagePath)
	}
	if len(sorts) != 2 || sorts[0] != "created_at asc" {
		t.Errorf("sorts = %v", sorts)
	}
}

func TestFindAllStudios(t *testing.T) {
	c, got := replier(t, 200, `{"totalCount":2,"items":[{"id":1,"name":"S","aliases":["T"]},{"id":2,"name":"U"}]}`)
	ss, err := c.FindAllStudios(context.Background(), StudioFilter{})
	if err != nil || len(ss) != 2 || ss[0].Aliases[0] != "T" {
		t.Fatalf("studios = %+v, %v", ss, err)
	}
	wantReq(t, *got, 0, "POST", "/api/studios/find", `{"findFilter":{"page":1,"perPage":1000,"sort":"created_at","direction":"asc"},"objectFilter":{}}`)
}

func TestDuplicateSearchSendsZeroDurationDiff(t *testing.T) {
	c, got := replier(t, 200, `{"searchId":"s","jobId":"j"}`)
	if _, err := c.StartDuplicateSearch(context.Background(), DuplicateSearchOptions{MatchType: MatchPhash}); err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/duplicate-searches", `{"matchType":"phash","distance":0,"durationDiff":0}`)
}

func TestStartIdentifyChecksSources(t *testing.T) {
	var paths []string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		paths = append(paths, r.Method+" "+r.URL.Path+" "+string(b))
		switch r.URL.Path {
		case "/api/system/config":
			_, _ = w.Write([]byte(`{"scraping":{"metadataServers":[{"endpoint":"https://box/graphql","name":"Box"}]}}`))
		default:
			_, _ = w.Write([]byte(`{"jobId":"j1"}`))
		}
	})
	ctx := context.Background()
	if _, err := c.StartIdentify(ctx, IdentifyOptions{VideoIDs: []int{3}, Sources: []string{"https://other/graphql"}}); err == nil {
		t.Fatal("an unconfigured source was accepted")
	}
	id, err := c.StartIdentify(ctx, IdentifyOptions{VideoIDs: []int{3}, Sources: []string{"https://box/graphql"}})
	if err != nil || id != "j1" {
		t.Fatalf("id %q, err %v", id, err)
	}
	last := paths[len(paths)-1]
	if last != `POST /api/metadata/identify {"videoIds":[3],"sources":["https://box/graphql"],"fieldStrategies":{}}` {
		t.Errorf("sent %s", last)
	}
}

func TestJobUnits(t *testing.T) {
	c, _ := replier(t, 200, `{"id":"j","status":"completed","subTask":"Identified 1 of 2 videos, 1 unmatched.","unitsTotal":2,"unitsSucceeded":1,"unitsSkipped":1}`)
	j, err := c.GetJob(context.Background(), "j")
	if err != nil || j.UnitsTotal != 2 || j.UnitsSucceeded != 1 || j.UnitsSkipped != 1 {
		t.Fatalf("job = %+v, %v", j, err)
	}
}

func TestScrapeVideoURLShapes(t *testing.T) {
	c, got := replier(t, 200, `{"scraperId":"site:video","result":{"Title":"T","Date":"2021-03-04","Code":["C1","C2"],
"Details":"","Studio":[{"Name":"Studio X"}],"Performers":[{"Name":"A"},{"Name":"B"}],"Tags":{"Name":"t"},"URL":"http://p","director":"D"}}`)
	v, err := c.ScrapeVideoURL(context.Background(), "http://p")
	if err != nil {
		t.Fatal(err)
	}
	if v.ScraperID != "site:video" || v.Title != "T" || v.Date != "2021-03-04" || v.Code != "C1" || v.Details != "" ||
		v.StudioName != "Studio X" || strings.Join(v.PerformerNames, ",") != "A,B" || strings.Join(v.TagNames, ",") != "t" ||
		strings.Join(v.URLs, ",") != "http://p" || v.Director != "D" {
		t.Errorf("scraped = %+v", v)
	}
	wantReq(t, *got, 0, "POST", "/api/system/scrapers/scrape-url-auto", `{"entityType":"video","url":"http://p"}`)
}

// The other names Cove takes for a field; the first with a value counts.
func TestScrapeVideoURLNames(t *testing.T) {
	c, _ := replier(t, 200, `{"scraperId":"s","result":{"title":"","name":"T","ReleaseDate":"2021-03-04","Details":" ","Synopsis":"About",
"StudioName":"Studio, Inc","PerformerNames":["A, Jr",{"Title":"B"}],"TagNames":"x, y,","Code":1234}}`)
	v := must(c.ScrapeVideoURL(context.Background(), "http://p"))(t)
	if v.Title != "T" || v.Date != "2021-03-04" || v.Details != "About" || v.StudioName != "Studio, Inc" || v.Code != "1234" ||
		strings.Join(v.PerformerNames, "|") != "A, Jr|B" || strings.Join(v.TagNames, "|") != "x|y" {
		t.Errorf("scraped = %+v", v)
	}
}

func TestScrapeVideoURLNotFound(t *testing.T) {
	for body, notFound := range map[string]bool{
		`{"error":"No scraper matched this URL"}`:                                                      true,
		`{"error":"Matching scrapers returned no results","attempts":[{"scraperId":"s"}]}`:             true,
		`{"error":"Matching scrapers failed or returned no results","attempts":[{"error":"timeout"}]}`: false,
		`{"title":"Not Found","status":404}`:                                                           false,
	} {
		c, _ := replier(t, 404, body)
		_, err := c.ScrapeVideoURL(context.Background(), "http://p")
		if err == nil || errors.Is(err, ErrNotFound) != notFound {
			t.Errorf("%s: err = %v, want not-found %v", body, err, notFound)
		}
	}
	c, _ := replier(t, 500, `boom`)
	if _, err := c.ScrapeVideoURL(context.Background(), "http://p"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("500: err = %v", err)
	}
}

func TestReadText(t *testing.T) {
	c, got := replier(t, 200, "1\n00:00:01,000 --> 00:00:02,000\nhi\n")
	b, err := c.ReadText(context.Background(), 7)
	if err != nil || string(b) != "1\n00:00:01,000 --> 00:00:02,000\nhi\n" {
		t.Fatalf("got %q, %v", b, err)
	}
	wantReq(t, *got, 0, "GET", "/api/texts/7/file", "")
}

func TestMergeMetadataSendsAnEmptyListThatIsSet(t *testing.T) {
	b, err := json.Marshal(MergeMetadata{TagIDs: []int{}, URLs: []string{"u"}})
	if err != nil || string(b) != `{"tagIds":[],"urls":["u"]}` {
		t.Errorf("got %s, %v", b, err)
	}
	b, _ = json.Marshal(MergeMetadata{})
	if string(b) != `{}` {
		t.Errorf("nothing set: %s", b)
	}
}

func TestMoveFilesOfAnUnknownIDIsIncomplete(t *testing.T) {
	c, _ := replier(t, 200, `{"moved":0,"total":0}`)
	if _, err := c.MoveFiles(context.Background(), []int{99999}, "/m"); !errors.Is(err, ErrIncomplete) {
		t.Errorf("err = %v, want ErrIncomplete", err)
	}
}

func TestBrowse(t *testing.T) {
	c, got := replier(t, 200, `[{"path":"/m/a b.mp4","isDirectory":false},{"path":"/m/sub","isDirectory":true}]`)
	es, err := c.Browse(context.Background(), "/m")
	if err != nil || len(es) != 2 || es[0].Path != "/m/a b.mp4" || !es[1].IsDirectory {
		t.Fatalf("entries = %+v, %v", es, err)
	}
	wantReq(t, *got, 0, "GET", "/api/files/browse?path=%2Fm", "")
}

func TestVideoFilterCriteriaPassThrough(t *testing.T) {
	c, got := replier(t, 200, `{"totalCount":0,"items":[]}`)
	_, _, err := c.FindVideos(context.Background(), VideoFilter{
		PathIncludes: "/media/a/",
		Criteria: map[string]any{
			"ratingCriterion": map[string]any{"value": 60, "modifier": "greaterThan"},
			"pathCriterion":   map[string]any{"value": "/media/b/", "modifier": "includes"},
		},
	}, ListOptions{PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/find",
		`{"findFilter":{"page":1,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":{"pathCriterion":{"modifier":"includes","value":"/media/b/"},"ratingCriterion":{"modifier":"greaterThan","value":60}}}`)
}

func TestTaxonomyLists(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"items":[{"id":1,"name":"A","aliases":["B"],"imagePath":"/i?access_token=s"}],"totalCount":1}`)
	crit := map[string]any{"favoriteCriterion": map[string]any{"value": true}}
	ts, n, err := c.FindTags(ctx, TagFilter{NameIncludes: "a", Criteria: crit}, ListOptions{PerPage: 10})
	if err != nil || n != 1 || *ts[0].ImagePath != "/i" || !ts[0].HasImage {
		t.Errorf("FindTags = %+v, %d, %v", ts, n, err)
	}
	ps, _, err := c.FindPerformers(ctx, PerformerFilter{TagIDs: []int{4}}, ListOptions{PerPage: 10})
	if err != nil || *ps[0].ImagePath != "/i" {
		t.Errorf("FindPerformers = %+v, %v", ps, err)
	}
	ss, _, err := c.FindStudios(ctx, StudioFilter{NameIncludes: "a", TagIDs: []int{4}}, ListOptions{PerPage: 10})
	if err != nil || *ss[0].ImagePath != "/i" {
		t.Errorf("FindStudios = %+v, %v", ss, err)
	}
	if all := must(c.FindAllTags(ctx, TagFilter{}))(t); len(all) != 1 {
		t.Errorf("FindAllTags = %+v", all)
	}
	if x := must(c.FindTagByAlias(ctx, "b"))(t); x.ID != 1 {
		t.Errorf("FindTagByAlias = %+v", x)
	}
	if x := must(c.FindStudioByAlias(ctx, "b"))(t); x.ID != 1 || *x.ImagePath != "/i" {
		t.Errorf("FindStudioByAlias = %+v", x)
	}
	const page = `{"findFilter":{"page":1,"perPage":10,"sort":"created_at","direction":"asc"},"objectFilter":`
	wantReq(t, *got, 0, "POST", "/api/tags/find", page+`{"favoriteCriterion":{"value":true},"nameCriterion":{"value":"a","modifier":"includes"}}}`)
	wantReq(t, *got, 1, "POST", "/api/performers/find", page+`{"tagsCriterion":{"value":[4],"modifier":"includes"}}}`)
	wantReq(t, *got, 2, "POST", "/api/studios/find", page+`{"nameCriterion":{"value":"a","modifier":"includes"},"tagsCriterion":{"value":[4],"modifier":"includes"}}}`)
}

func TestVideoLinkRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"updated":1,"method":"POST","path":"/api/x"}`)
	noErr(t, c.AddVideoPerformers(ctx, 4, 7))
	noErr(t, c.RemoveVideoTags(ctx, 4, 8))
	if r := must(c.JobRequest(ctx, "j-1"))(t); r.Path != "/api/x" {
		t.Errorf("JobRequest = %+v", r)
	}
	wantReq(t, *got, 0, "POST", "/api/videos/bulk", "")
	wantReq(t, *got, 1, "POST", "/api/videos/bulk", "")
	wantReq(t, *got, 2, "GET", "/api/jobs/j-1/retry-request", "")
	if b := string((*got)[0].body); !strings.Contains(b, `"performerIds":[7]`) || !strings.Contains(b, `"performerMode":"add"`) {
		t.Errorf("AddVideoPerformers sent %s", b)
	}
	if b := string((*got)[1].body); !strings.Contains(b, `"tagIds":[8]`) || !strings.Contains(b, `"tagMode":"remove"`) {
		t.Errorf("RemoveVideoTags sent %s", b)
	}
}
