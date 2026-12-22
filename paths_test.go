package cove

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestPathsDoNotClimb(t *testing.T) {
	ctx := context.Background()
	c := serve(t, func(_ http.ResponseWriter, r *http.Request) { t.Errorf("sent %s", r.URL.Path) })
	asset := MediaExtensionAsset("x", "../../../videos/1")
	for name, err := range map[string]error{
		"extension": second(c.DisableExtension(ctx, "..")),
		"plugin":    c.SetPluginConfig(ctx, "..", map[string]any{}),
		"data key":  c.SetExtensionData(ctx, "x", ".", "v"),
		"asset":     second(c.OpenMedia(ctx, asset, 0)),
		"api token": c.RevokeAPIToken(ctx, ".."),
		"registry":  second(c.RegistryExtension(ctx, "Search")),
	} {
		if err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
	if u := c.MediaURL(asset); u != "" {
		t.Errorf("MediaURL = %q", u)
	}
	if climbs("/api/a..b/.c?x=/../") {
		t.Error("dots inside a segment or the query are fine")
	}
}

func TestBuiltInProfileKeepsItsName(t *testing.T) {
	c, got := replier(t, 200, `{"id":2,"name":"Default","isSystem":true}`)
	if _, err := c.UpdateDisplayProfile(context.Background(), 2, DisplayProfileUpdate{Name: ptr("Ours")}); err == nil || len(*got) != 1 {
		t.Errorf("renaming a built-in profile = %v after %d requests", err, len(*got))
	}
	_ = must(c.UpdateDisplayProfile(context.Background(), 2, DisplayProfileUpdate{Description: ptr("d")}))(t)
}

// ReplaceDisplayRules would erase a field that Definition forgets.
func TestDisplayRuleDefinitionIsWhole(t *testing.T) {
	var r DisplayRule
	fill(reflect.ValueOf(&r).Elem())
	b := must(json.Marshal(r.Definition()))(t)
	var m map[string]any
	noErr(t, json.Unmarshal(b, &m))
	for k := range sentKeys[DisplayRuleDefinition](t) {
		if v := reflect.ValueOf(m[k]); !v.IsValid() || v.IsZero() {
			t.Errorf("Definition loses %s", k)
		}
	}
}
