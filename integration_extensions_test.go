//go:build integration || integration_rw

package cove

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// packExtension makes an extension without code: a manifest is all that a
// "bundle" needs. Its dependencies must not be null: Cove 1.9.0 takes such a
// package in and then fails on every disable until it restarts.
func packExtension(t *testing.T, id string, deps map[string]string) *bytes.Reader {
	t.Helper()
	m, err := json.Marshal(map[string]any{
		"id": id, "name": "Test " + id, "version": "1.0.0", "kind": "bundle", "categories": []string{"cove-go-it"}, "dependencies": deps,
		"keyboardShortcutPresets": []any{map[string]any{"schemaVersion": 1, "id": id + ".keys", "name": "Keys", "unmappedActions": "defaults", "bindings": map[string]any{}}},
	})
	noErr(t, err)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("extension.json")
	noErr(t, err)
	_, err = w.Write(m)
	noErr(t, err)
	noErr(t, z.Close())
	return bytes.NewReader(b.Bytes())
}

func TestIntegrationExtensions(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	base := "cove-go-it." + randHex(3)
	user := base + ".user"
	find := func(id string) *Extension {
		t.Helper()
		es := must(c.Extensions(ctx, "cove-go-it"))(t)
		if i := slices.IndexFunc(es, func(e Extension) bool { return e.ID == id }); i >= 0 {
			return &es[i]
		}
		return nil
	}

	if _, err := c.InstallExtensionFromZIP(ctx, strings.NewReader("not a zip")); err == nil {
		t.Error("a broken package was installed")
	}
	in := must(c.InstallExtensionFromZIP(ctx, packExtension(t, base, map[string]string{})))(t)
	t.Cleanup(func() {
		_, _ = c.UninstallExtension(context.Background(), ExtensionUninstall{ExtensionID: base, WithDependents: true})
	})
	if in.ID != base || in.Version != "1.0.0" || in.Path == "" {
		t.Errorf("InstallExtensionFromZIP = %+v", in)
	}
	_ = must(c.InstallExtensionFromZIP(ctx, packExtension(t, user, map[string]string{base: ">=1.0.0"})))(t)
	if e := find(user); e == nil || !e.Enabled || e.Source != "upload" || e.Kind != "bundle" || e.InstalledAt == nil || e.Dependencies[base] != ">=1.0.0" {
		t.Fatalf("installed extension = %+v", e)
	}
	if cs := must(c.ExtensionCategories(ctx))(t); !slices.Contains(cs, "theme") {
		t.Errorf("ExtensionCategories = %v", cs)
	}
	_ = must(c.ExtensionProblems(ctx))(t)

	ui := must(c.ExtensionUI(ctx))(t)
	if len(ui.Contributions["themes"]) == 0 || !slices.ContainsFunc(ui.Contributions["keyboardShortcutPresets"], func(r json.RawMessage) bool { return strings.Contains(string(r), base) }) {
		t.Errorf("ExtensionUI has %d themes and presets %s", len(ui.Contributions["themes"]), ui.Contributions["keyboardShortcutPresets"])
	}
	readMedia(t, c, MediaExtensionScript(), 0, "application/javascript")
	if s, err := c.OpenMedia(ctx, MediaExtensionStyles(), 0); err != nil {
		t.Error(err)
	} else {
		_ = s.Close()
	}
	if _, err := c.OpenMedia(ctx, MediaExtensionAsset(base, "extension.json"), 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("an asset of an extension that is not loaded = %v, want ErrNotFound", err)
	}
	if _, err := c.MissingDependencies(ctx, base); !errors.Is(err, ErrNotFound) {
		t.Errorf("MissingDependencies of an extension without code = %v, want ErrNotFound", err)
	}
	if ms := must(c.MissingDependencies(ctx, "com.cove.themes"))(t); len(ms) != 0 {
		t.Errorf("MissingDependencies = %v", ms)
	}
	if _, err := c.ExtensionData(ctx, "com.cove.themes"); !errors.Is(err, ErrNotFound) {
		t.Errorf("data of an extension that stores none = %v, want ErrNotFound", err)
	}

	// So does replacing it, and Cove leaves the dependent off.
	if in := must(c.InstallExtensionFromZIP(ctx, packExtension(t, base, map[string]string{})))(t); !slices.Equal(in.TurnedOff, []string{user}) || find(user).Enabled {
		t.Errorf("TurnedOff = %v, want the dependent", in.TurnedOff)
	}
	_ = must(c.EnableExtension(ctx, user))(t)

	// Off takes the dependent along; on brings the dependency back.
	if ids := must(c.DisableExtension(ctx, base))(t); len(ids) != 2 || find(user).Enabled {
		t.Errorf("DisableExtension = %v", ids)
	}
	if ids := must(c.EnableExtension(ctx, user))(t); len(ids) != 2 || !find(base).Enabled {
		t.Errorf("EnableExtension = %v", ids)
	}
	if ids, err := c.EnableExtension(ctx, user); err != nil {
		t.Errorf("enabling twice = %v, %v", ids, err)
	}

	var de *ExtensionDependencyError
	if _, err := c.UninstallExtension(ctx, ExtensionUninstall{ExtensionID: base}); !errors.As(err, &de) || len(de.Dependents) != 1 || de.Dependents[0].ID != user || find(base) == nil {
		t.Errorf("uninstalling what another needs = %v", err)
	}
	if ids := must(c.UninstallExtension(ctx, ExtensionUninstall{ExtensionID: base, WithDependents: true}))(t); len(ids) != 2 || find(user) != nil {
		t.Errorf("UninstallExtension = %v", ids)
	}
	if _, err := c.UninstallExtension(ctx, ExtensionUninstall{ExtensionID: base}); !errors.Is(err, ErrNotFound) {
		t.Errorf("uninstalling twice = %v, want ErrNotFound", err)
	}

	// Cove answers this with a 200 and an empty list.
	orphan := base + ".orphan"
	_ = must(c.InstallExtensionFromZIP(ctx, packExtension(t, orphan, map[string]string{"cove-go-it.nowhere": "*"})))(t)
	t.Cleanup(func() {
		_, _ = c.UninstallExtension(context.Background(), ExtensionUninstall{ExtensionID: orphan})
	})
	_ = must(c.DisableExtension(ctx, orphan))(t)
	if ids, err := c.EnableExtension(ctx, orphan); err == nil {
		t.Errorf("enabled without its dependency: %v, %+v", ids, find(orphan))
	}
}

func TestIntegrationPlugins(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	const id = "cove-go-it" // made by dev/reset.sh
	find := func() *Plugin {
		t.Helper()
		ps := must(c.Plugins(ctx))(t)
		i := slices.IndexFunc(ps, func(p Plugin) bool { return p.ID == id })
		if i < 0 {
			t.Fatalf("no plugin %s; run dev/reset.sh", id)
		}
		return &ps[i]
	}
	if p := find(); !p.Enabled || len(p.Tasks) != 1 || p.Tasks[0].Name != "hello" || len(p.Settings) != 1 || p.Settings[0].Type != "STRING" {
		t.Errorf("plugin = %+v", p)
	}
	if ts := must(c.PluginTasks(ctx))(t); !slices.ContainsFunc(ts, func(x PluginTask) bool { return x.Name == "hello" }) {
		t.Errorf("PluginTasks = %+v", ts)
	}
	job, err := c.RunPluginTask(ctx, id, "hello", map[string]string{"who": "you"})
	waitJob(t, c, job, err)
	job, err = c.RunPluginTask(ctx, id, "no such task", nil)
	waitJob(t, c, job, err)

	t.Cleanup(func() {
		_ = c.SetPluginsEnabled(context.Background(), map[string]bool{id: true})
		_ = c.SetPluginConfig(context.Background(), id, map[string]any{})
	})
	noErr(t, c.SetPluginsEnabled(ctx, map[string]bool{id: false, "cove-go-it-unknown": true}))
	if find().Enabled {
		t.Error("the plugin is still enabled")
	}
	if _, err := c.RunPluginTask(ctx, id, "hello", nil); !errors.Is(err, ErrConflict) {
		t.Errorf("running a disabled plugin = %v, want ErrConflict", err)
	}
	noErr(t, c.SetPluginConfig(ctx, id, map[string]any{"a": "x", "b": 2}))
	noErr(t, c.SetPluginConfig(ctx, id, map[string]any{"b": json.Number("9007199254740993")}))
	if m := must(c.PluginConfig(ctx, id))(t); len(m) != 1 || m["b"] != json.Number("9007199254740993") {
		t.Errorf("PluginConfig = %v, want only the last set", m)
	}
	noErr(t, c.ReloadPlugins(ctx))
}
