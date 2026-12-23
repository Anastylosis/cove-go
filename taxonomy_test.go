package cove

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestCustomFieldTagGroupAndApplicationRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":3,"name":"G","key":"k","tag":{"id":1,"name":"t"}}`)
	label, blank, order := "Label", " ", 5
	conf := 0.75
	cases := []struct {
		do           func() error
		method, path string
		body         string
	}{
		{func() error {
			_, err := c.CreateCustomField(ctx, CustomFieldCreate{Label: "Eyes", Type: "enum", EntityTypes: []Kind{KindPerformer}, Options: []string{"a", "b"}, Filterable: true})
			return err
		}, "POST", "/api/custom-fields", `{"label":"Eyes","type":"enum","entityTypes":["performer"],"options":["a","b"],"filterable":true}`},
		{func() error {
			_, err := c.UpdateCustomField(ctx, 3, CustomFieldUpdate{Label: &label, Options: []string{}})
			return err
		}, "PUT", "/api/custom-fields/3", `{"label":"Label","options":[]}`},
		{func() error { return c.DeleteCustomField(ctx, 3) }, "DELETE", "/api/custom-fields/3", ""},
		{func() error { _, err := c.GetTagGroup(ctx, 3); return err }, "GET", "/api/taggroups/3", ""},
		{func() error {
			_, err := c.CreateTagGroup(ctx, TagGroupCreate{Name: "G", Color: "#336699", SortOrder: &order})
			return err
		}, "POST", "/api/taggroups", `{"name":"G","color":"#336699","sortOrder":5}`},
		{func() error { _, err := c.UpdateTagGroup(ctx, 3, TagGroupUpdate{SortOrder: &order}); return err }, "PUT", "/api/taggroups/3", `{"sortOrder":5}`},
		{func() error {
			_, err := c.ClearTagGroupFields(ctx, 3, TagGroupFieldDescription, TagGroupFieldColor)
			return err
		}, "PUT", "/api/taggroups/3", `{"color":"","description":""}`},
		{func() error { return c.DeleteTagGroup(ctx, 3) }, "DELETE", "/api/taggroups/3", ""},
		{func() error {
			_, err := c.CreateTagApplication(ctx, TagApplicationCreate{HostType: KindVideo, HostID: 1, TagID: 2, SourceKey: "tagger", Confidence: &conf})
			return err
		}, "POST", "/api/tagapplications", `{"hostType":"video","hostId":1,"tagId":2,"sourceKey":"tagger","confidence":0.75}`},
		{func() error { return c.DeleteTagApplication(ctx, 9) }, "DELETE", "/api/tagapplications/9", ""},
		{func() error { return c.RemoveTagFromEntity(ctx, KindVideo, 1, 2) }, "DELETE", "/api/tagapplications/host/video/1/tag/2", ""},
	}
	for i, tc := range cases {
		if err := tc.do(); err != nil {
			t.Errorf("%s %s: %v", tc.method, tc.path, err)
		}
		wantReq(t, *got, i, tc.method, tc.path, tc.body)
	}

	l, gotL := replier(t, 200, `[]`)
	_, _ = l.CustomFields(ctx, KindPerformer)
	_, _ = l.CustomFields(ctx, "")
	_, _ = l.ReplaceCustomFields(ctx, []CustomFieldDefinition{{ID: 3, CustomFieldCreate: CustomFieldCreate{Label: "Kept", Type: "text"}}, {CustomFieldCreate: CustomFieldCreate{Label: "New", Type: "number"}}})
	_, _ = l.TagGroups(ctx)
	_, _ = l.TagApplications(ctx, TagApplicationFilter{HostType: KindVideo, HostID: 1})
	_, _ = l.TagApplications(ctx, TagApplicationFilter{})
	wantReq(t, *gotL, 0, "GET", "/api/custom-fields?entityType=performer", "")
	wantReq(t, *gotL, 1, "GET", "/api/custom-fields", "")
	wantReq(t, *gotL, 2, "PUT", "/api/custom-fields", `[{"id":3,"label":"Kept","type":"text","filterable":false},{"label":"New","type":"number","filterable":false}]`)
	wantReq(t, *gotL, 3, "GET", "/api/taggroups", "")
	wantReq(t, *gotL, 4, "GET", "/api/tagapplications?hostId=1&hostType=video", "")
	wantReq(t, *gotL, 5, "GET", "/api/tagapplications", "")

	n := len(*got)
	if _, err := c.UpdateTagGroup(ctx, 3, TagGroupUpdate{Color: &blank}); err == nil {
		t.Error("blank colour accepted")
	}
	if _, err := c.ClearTagGroupFields(ctx, 3, "name"); err == nil {
		t.Error("clearing a name accepted")
	}
	if _, err := c.UpdateCustomField(ctx, 3, CustomFieldUpdate{Label: &blank}); err == nil {
		t.Error("blank label accepted")
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}
}

// A field re-sent by its definition keeps its id: without it Cove deletes the
// field with its values and makes an empty one.
func TestCustomFieldDefinitionKeepsTheField(t *testing.T) {
	f := CustomField{ID: 3, Key: "k", Label: "L", Type: "enum", EntityTypes: []Kind{KindVideo}, Options: []string{"a"}, Filterable: true, Sortable: true, MultiValue: true, DisplayOrder: 2}
	b, err := json.Marshal(f.Definition())
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":3,"key":"k","label":"L","type":"enum","entityTypes":["video"],"options":["a"],"filterable":true,"sortable":true,"isMultiValue":true,"displayOrder":2}`; string(b) != want {
		t.Errorf("definition = %s\nwant         %s", b, want)
	}
	f.Filterable = false // Cove's default is true: it has to be sent
	if b, _ := json.Marshal(f.Definition()); !strings.Contains(string(b), `"filterable":false`) {
		t.Errorf("definition = %s", b)
	}
}
