package cove

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestExtensionRequests(t *testing.T) {
	ctx := context.Background()
	l, gotL := replier(t, 200, `[{"id":"a.b","name":"A","enabled":true,"dependencies":{"c":">=1.0.0"},"jobs":[{"id":"j","name":"J"}],"installedAt":"2026-12-21T20:34:39.5879003Z","extensionId":"a.b","message":"m"}]`)
	if es := must(l.Extensions(ctx, ""))(t); es[0].ID != "a.b" || es[0].Dependencies["c"] != ">=1.0.0" || es[0].Jobs[0].ID != "j" || es[0].InstalledAt.IsZero() {
		t.Errorf("Extensions = %+v", es)
	}
	_ = must(l.Extensions(ctx, "theme"))(t)
	if ps := must(l.ExtensionProblems(ctx))(t); ps[0].ExtensionID != "a.b" || ps[0].DependencyID != nil {
		t.Errorf("ExtensionProblems = %+v", ps)
	}
	wantReqs(t, *gotL, []reqCase{
		{"GET", "/api/extensions", ""},
		{"GET", "/api/extensions?category=theme", ""},
		{"GET", "/api/extensions/dependencies/validate", ""},
	})
	s, gotS := replier(t, 200, `["x"]`)
	_ = must(s.ExtensionCategories(ctx))(t)
	_ = must(s.MissingDependencies(ctx, "a.b"))(t)
	_ = must(s.RegistryCategories(ctx))(t)
	wantReqs(t, *gotS, []reqCase{
		{"GET", "/api/extensions/categories", ""},
		{"GET", "/api/extensions/a.b/dependencies/missing", ""},
		{"GET", "/api/extensions/registry/categories", ""},
	})

	c, got := replier(t, 200, `{"disabledExtensions":["d","a.b"],"jobId":"j-1"}`)
	if ids := must(c.DisableExtension(ctx, "a.b"))(t); len(ids) != 2 || ids[0] != "d" {
		t.Errorf("DisableExtension = %v", ids)
	}
	noErr(t, c.SetExtensionData(ctx, "a.b", "k 1", "v"))
	if id := must(c.RunExtensionJob(ctx, "a.b", "j", map[string]string{"x": "1"}))(t); id != "j-1" {
		t.Errorf("RunExtensionJob = %q", id)
	}
	_ = must(c.RunExtensionJob(ctx, "a.b", "j", nil))(t)
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/extensions/a.b/disable", ""},
		{"PUT", "/api/extensions/a.b/data/k%201", `"v"`},
		{"POST", "/api/extensions/a.b/jobs/j/run", `{"x":"1"}`},
		{"POST", "/api/extensions/a.b/jobs/j/run", `{}`},
	})
	d, gotD := replier(t, 200, `{"k":"v"}`)
	if m := must(d.ExtensionData(ctx, "a.b"))(t); m["k"] != "v" {
		t.Errorf("ExtensionData = %v", m)
	}
	wantReqs(t, *gotD, []reqCase{{"GET", "/api/extensions/a.b/data", ""}})
}

// extensionServer answers the lists of extensions in order, repeating the last,
// and every other request with body.
func extensionServer(t *testing.T, body string, lists ...string) (*Client, *[]recorded) {
	var got []recorded
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, lists[0])
			if len(lists) > 1 {
				lists = lists[1:]
			}
			return
		}
		b, _ := io.ReadAll(r.Body)
		got = append(got, recorded{r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type"), b})
		_, _ = io.WriteString(w, body)
	}), &got
}

func TestEnableExtension(t *testing.T) {
	ctx := context.Background()
	c, got := extensionServer(t, `{"enabledExtensions":["c","A.B"]}`,
		`[{"id":"A.B","enabled":true},{"id":"c","enabled":true}]`, `[{"id":"A.B","enabled":true},{"id":"c"}]`)
	if ids := must(c.EnableExtension(ctx, "a.b"))(t); len(ids) != 2 {
		t.Errorf("EnableExtension = %v", ids)
	}
	if ids, err := c.EnableExtension(ctx, "a.b"); err == nil || !strings.Contains(err.Error(), "extension c did not start") || len(ids) != 1 {
		t.Errorf("one that did not start = %v, %v", ids, err)
	}
	wantReqs(t, *got, []reqCase{{"POST", "/api/extensions/a.b/enable", ""}, {"POST", "/api/extensions/a.b/enable", ""}})
	c, _ = extensionServer(t, `{"enabledExtensions":[]}`, `[{"id":"a.b"}]`)
	if _, err := c.EnableExtension(ctx, "a.b"); err == nil {
		t.Error("an extension Cove left off counts as enabled")
	}
}

func TestInstallTellsWhatItTurnedOff(t *testing.T) {
	c, _ := extensionServer(t, `{"installedDependencies":["dep"]}`,
		`[{"id":"a","enabled":true},{"id":"user","enabled":true},{"id":"was-off"}]`,
		`[{"id":"a","version":"2.0.0","enabled":true},{"id":"user"},{"id":"was-off"},{"id":"dep"}]`)
	if e := must(c.InstallExtension(context.Background(), ExtensionInstall{ExtensionID: "a"}))(t); strings.Join(e.TurnedOff, " ") != "user dep" || e.Version != "2.0.0" {
		t.Errorf("installed %+v, want 2.0.0 with user and dep off", e)
	}
}

func TestExtensionInstallRequests(t *testing.T) {
	ctx := context.Background()
	c, got := extensionServer(t, `{"message":"m","extensionId":"a.b","version":"1.2.0","path":"/config/extensions/a.b","installedDependencies":["c"],"requiresDependents":false,"uninstalledExtensions":["d","a.b"]}`, `[]`)
	if e := must(c.InstallExtensionFromURL(ctx, "https://host.test/a.zip"))(t); e.ID != "a.b" || e.Version != "1.2.0" {
		t.Errorf("InstallExtensionFromURL = %+v", e)
	}
	_ = must(c.InstallExtensionFromZIP(ctx, strings.NewReader("PK")))(t)
	if e := must(c.InstallExtension(ctx, ExtensionInstall{ExtensionID: "x"}))(t); e.ID != "x" || e.Version != "" || e.Dependencies[0] != "c" {
		t.Errorf("InstallExtension = %+v", e)
	}
	if ids := must(c.UninstallExtension(ctx, ExtensionUninstall{ExtensionID: "a.b", WithDependents: true}))(t); len(ids) != 2 {
		t.Errorf("UninstallExtension = %v", ids)
	}
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/extensions/install-from-url", `{"trustUnverified":true,"url":"https://host.test/a.zip"}`},
		{"POST", "/api/extensions/install-from-zip", ""},
		{"POST", "/api/extensions/registry/install", `{"extensionId":"x","version":"","installDependencies":false}`},
		{"POST", "/api/extensions/registry/uninstall", `{"extensionId":"a.b","uninstallDependents":true}`},
	})
	if b := string((*got)[1].body); !strings.Contains(b, "PK") || !strings.Contains(b, "name=\"trustUnverified\"\r\n\r\ntrue") {
		t.Errorf("upload = %q", b)
	}

	// A 200 that did nothing is an error.
	c, _ = extensionServer(t, `{"requiresDependencies":true,"extension":{"id":"x"},"missingDependencies":[{"id":"dep","versionConstraint":">=2","available":true}]}`, `[]`)
	var de *ExtensionDependencyError
	if _, err := c.InstallExtension(ctx, ExtensionInstall{ExtensionID: "x", Version: "1.0.0"}); !errors.As(err, &de) || de.Missing[0].ID != "dep" || !strings.Contains(err.Error(), "dep") {
		t.Errorf("an install short of dependencies = %v", err)
	}
	c, _ = replier(t, 200, `{"requiresDependents":true,"extension":{"id":"x"},"dependents":[{"id":"user","name":"U"}]}`)
	if _, err := c.UninstallExtension(ctx, ExtensionUninstall{ExtensionID: "x"}); !errors.As(err, &de) || de.Dependents[0].ID != "user" || !strings.Contains(err.Error(), "user need it") {
		t.Errorf("an uninstall with dependents = %v", err)
	}
}

func TestRegistryRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":"a.b","name":"A","version":"2.0.0","versions":[{"version":"2.0.0","dependencies":{"c":"*"}}],"items":[{"id":"a.b"}],"totalCount":7}`)
	xs, n, err := c.SearchRegistry(ctx, RegistrySearch{Category: "theme", Type: "extension"}, ListOptions{Page: 2, PerPage: 5, Query: "q", Sort: "name"})
	if err != nil || n != 7 || xs[0].ID != "a.b" {
		t.Errorf("SearchRegistry = %+v, %d, %v", xs, n, err)
	}
	_, _, _ = c.SearchRegistry(ctx, RegistrySearch{}, ListOptions{})
	if e := must(c.RegistryExtension(ctx, "a.b"))(t); e.Versions[0].Dependencies["c"] != "*" {
		t.Errorf("RegistryExtension = %+v", e)
	}
	l, gotL := replier(t, 200, `[{"extensionId":"a.b","latestVersion":"2.0.0","id":"c","available":true}]`)
	if us := must(l.RegistryUpdates(ctx))(t); us[0].LatestVersion != "2.0.0" {
		t.Errorf("RegistryUpdates = %+v", us)
	}
	if ds := must(l.RegistryDependencies(ctx, "a.b"))(t); ds[0].ID != "c" || !ds[0].Available {
		t.Errorf("RegistryDependencies = %+v", ds)
	}
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/extensions/registry/search?category=theme&page=2&pageSize=5&q=q&sort=name&type=extension", ""},
		{"GET", "/api/extensions/registry/search?page=1&pageSize=100", ""},
		{"GET", "/api/extensions/registry/a.b", ""},
	})
	wantReqs(t, *gotL, []reqCase{
		{"GET", "/api/extensions/registry/updates", ""},
		{"GET", "/api/extensions/registry/a.b/dependencies", ""},
	})
}

func TestExtensionUI(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"extensionBundles":[{"extensionId":"a","version":"1","jsBundleUrl":"/x.js"}],"themes":[{"id":"t"}],"pages":[],"frontendRuntimeVersion":"v1","jsBundleUrl":null}`)
	u := must(c.ExtensionUI(ctx))(t)
	if *u.RuntimeVersion != "v1" || *u.Bundles[0].ScriptURL != "/x.js" || u.ScriptURL != nil || len(u.Contributions) != 2 || string(u.Contributions["themes"][0]) != `{"id":"t"}` {
		t.Errorf("ExtensionUI = %+v", u)
	}
	for _, m := range []Media{MediaExtensionScript(), MediaExtensionStyles(), MediaExtensionAsset("a.b", "/img/a b.png")} {
		s := must(c.OpenMedia(ctx, m, 0))(t)
		_, _ = io.Copy(io.Discard, s)
		_ = s.Close()
	}
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/extensions/manifest", ""},
		{"GET", "/api/extensions/bundles/ui.mjs", ""},
		{"GET", "/api/extensions/bundles/ui.css", ""},
		{"GET", "/api/extensions/assets/a.b/img/a%20b.png", ""},
	})
}

func TestPluginRequests(t *testing.T) {
	ctx := context.Background()
	l, gotL := replier(t, 200, `[{"id":"p","name":"P","tasks":[{"name":"t","description":"d"}],"settings":null}]`)
	if ps := must(l.Plugins(ctx))(t); ps[0].Tasks[0].Name != "t" {
		t.Errorf("Plugins = %+v", ps)
	}
	if ts := must(l.PluginTasks(ctx))(t); ts[0].Name != "P" {
		t.Errorf("PluginTasks = %+v", ts)
	}
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/plugins", ""}, {"GET", "/api/plugins/tasks", ""}})

	c, got := replier(t, 200, `{"jobId":"j-1","key":"v"}`)
	if id := must(c.RunPluginTask(ctx, "p", "t", map[string]string{"a": "1"}))(t); id != "j-1" {
		t.Errorf("RunPluginTask = %q", id)
	}
	_ = must(c.RunPluginTask(ctx, "p", "t", nil))(t)
	noErr(t, c.SetPluginsEnabled(ctx, map[string]bool{"p": false}))
	if m := must(c.PluginConfig(ctx, "p"))(t); m["key"] != "v" {
		t.Errorf("PluginConfig = %v", m)
	}
	noErr(t, c.SetPluginConfig(ctx, "p", map[string]any{"key": 1}))
	noErr(t, c.SetPluginConfig(ctx, "p", map[string]any{}))
	noErr(t, c.ReloadPlugins(ctx))
	wantReqs(t, *got, []reqCase{
		{"POST", "/api/plugins/run-task", `{"args":{"a":"1"},"pluginId":"p","taskName":"t"}`},
		{"POST", "/api/plugins/run-task", `{"args":null,"pluginId":"p","taskName":"t"}`},
		{"POST", "/api/plugins/settings", `{"enabledMap":{"p":false}}`},
		{"GET", "/api/plugins/p/config", ""},
		{"POST", "/api/plugins/p/config", `{"key":1}`},
		{"POST", "/api/plugins/p/config", `{}`},
		{"POST", "/api/plugins/reload", ""},
	})
}

func TestExtensionRefusals(t *testing.T) {
	ctx := context.Background()
	c := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("a refused call sent a request") })
	second := func(_ any, err error) error { return err }
	search := func(s RegistrySearch, o ListOptions) error {
		_, _, err := c.SearchRegistry(ctx, s, o)
		return err
	}
	for i, err := range []error{
		second(c.EnableExtension(ctx, " ")),
		second(c.DisableExtension(ctx, "")),
		second(c.ExtensionData(ctx, "")),
		c.SetExtensionData(ctx, "a", "", "v"),
		c.SetExtensionData(ctx, "a", "k/1", "v"),
		second(c.UninstallExtension(ctx, ExtensionUninstall{})),
		second(c.InstallExtension(ctx, ExtensionInstall{})),
		second(c.RegistryExtension(ctx, "")),
		second(c.RunPluginTask(ctx, "", "t", nil)),
		search(RegistrySearch{Type: "scrapers"}, ListOptions{}),
		search(RegistrySearch{}, ListOptions{Sort: "downloads"}),
		search(RegistrySearch{}, ListOptions{PerPage: 101}),
		c.SetPluginsEnabled(ctx, nil),
		c.SetPluginConfig(ctx, "p", nil),
		c.SetPluginConfig(ctx, "", map[string]any{}),
	} {
		if err == nil {
			t.Errorf("refusal %d accepted", i)
		}
	}
}
