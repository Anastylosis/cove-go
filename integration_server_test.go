//go:build integration || integration_rw

package cove

import (
	"context"
	"errors"
	"testing"
)

// These only read; what changes the server is pinned offline (see
// docs/testing.md).
func TestIntegrationServerAdminReads(t *testing.T) {
	ctx := context.Background()
	c := client(t)
	if l := must(c.LogLevel(ctx))(t); l.Level == "" || l.Configured == "" {
		t.Errorf("LogLevel = %+v", l)
	}
	if f := must(c.FFmpegCapabilities(ctx, false))(t); !f.Found || f.ProbedAt.IsZero() {
		t.Errorf("FFmpegCapabilities = %+v", f)
	}
	if ds := must(c.Downloaders(ctx))(t); len(ds) == 0 || len(ds[0].URLPatterns) == 0 {
		t.Errorf("Downloaders = %+v", ds)
	}
	if u := must(c.UpdateStatus(ctx))(t); u.CurrentVersion == "" || u.ApplyState == "" || u.Settings.Channel == "" {
		t.Errorf("UpdateStatus = %+v", u)
	}
	h := must(c.HTTPSStatus(ctx))(t)
	if _, err := c.HTTPSAuthority(ctx); h.Enabled != (err == nil) || (err != nil && !errors.Is(err, ErrNotFound)) {
		t.Errorf("HTTPS enabled %v, authority: %v", h.Enabled, err)
	}
	if _, err := c.StashImportResult(ctx, "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown import = %v", err)
	}
	checks, fixes, err := c.FileHealthChecks(ctx)
	if err != nil || len(checks) == 0 || len(fixes) == 0 {
		t.Errorf("FileHealthChecks = %v, %v, %v", checks, fixes, err)
	}
	if ss := must(c.FileHealthSettings(ctx))(t); len(ss) != len(checks) {
		t.Errorf("%d settings for %d checks", len(ss), len(checks))
	}
	if vs := must(c.RandomVideos(ctx, "", 1))(t); len(vs) != 1 || vs[0].ID == 0 {
		t.Errorf("RandomVideos = %+v", vs)
	}
	es, total, err := c.VideosWithGroups(ctx, VideoListFilter{}, ListOptions{PerPage: 2})
	if err != nil || total < 2 || len(es) != 2 || es[0].Video == nil {
		t.Errorf("VideosWithGroups = %+v, %d, %v", es, total, err)
	}
}
