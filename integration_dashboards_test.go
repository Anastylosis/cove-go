//go:build integration || integration_rw

package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestIntegrationDashboards(t *testing.T) {
	ctx := context.Background()
	c := writeClient(t)
	name := "cove-go-it-" + randHex(3)

	home := must(c.BootstrapDashboard(ctx, nil))(t)
	if !home.IsDefault || home.Widgets == nil {
		t.Errorf("BootstrapDashboard = %+v", home)
	}
	if again := must(c.BootstrapDashboard(ctx, []DashboardWidget{}))(t); again.ID != home.ID || len(again.Widgets) != len(home.Widgets) {
		t.Errorf("a second bootstrap = %+v, want the same dashboard", again)
	}

	f := must(c.CreateSavedFilter(ctx, SavedFilterCreate{Mode: "videos", Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteSavedFilter(context.Background(), f.ID) })
	d := must(c.CreateDashboard(ctx, name))(t)
	t.Cleanup(func() { _ = c.DeleteDashboard(context.Background(), d.ID) })
	if d.IsDefault || d.Widgets == nil || len(d.Widgets) != 0 || d.CreatedAt.IsZero() {
		t.Errorf("CreateDashboard = %+v", d)
	}
	if _, err := c.CreateDashboard(ctx, name); !errors.Is(err, ErrConflict) {
		t.Errorf("a taken name = %v, want ErrConflict", err)
	}

	stale := *d
	d.Name += " b"
	d.Widgets = []DashboardWidget{{InstanceID: "one", Owner: "cove.core", Key: "collection", Label: "Filter",
		Configuration: json.RawMessage(fmt.Sprintf(`{"source":"saved","savedFilterId":%d}`, f.ID)), Layout: &DashboardLayout{Width: ptr(2), Rows: ptr(1), CardSize: ptr(0), Pages: ptr(3)}}}
	s := must(c.SaveDashboard(ctx, *d))(t)
	if s.Name != d.Name || s.Version <= d.Version || len(s.Widgets) != 1 || s.Widgets[0].Presentation != "flow" || *s.Widgets[0].Layout.Pages != 3 {
		t.Errorf("SaveDashboard = %+v", s)
	}
	var he *HTTPError
	if _, err := c.SaveDashboard(ctx, stale); !errors.Is(err, ErrConflict) || !errors.As(err, &he) || he.Code != "DASHBOARD_VERSION_CONFLICT" {
		t.Errorf("saving an old version = %v, want ErrConflict", err)
	}
	if v := must(c.DashboardView(ctx, d.ID))(t); !v.RequestedFound || v.Dashboard.ID != d.ID || len(v.SavedFilters) != 1 || v.SavedFilters[0].ID != f.ID || !v.Dashboards[0].IsDefault {
		t.Errorf("DashboardView = %+v", v)
	}
	if v := must(c.DashboardView(ctx, 1<<30))(t); v.RequestedFound || v.Dashboard == nil || v.Dashboard.ID != home.ID {
		t.Errorf("a view of a missing dashboard = %+v, want the default", v)
	}

	dup := must(c.DuplicateDashboard(ctx, d.ID, name+" c"))(t)
	t.Cleanup(func() { _ = c.DeleteDashboard(context.Background(), dup.ID) })
	if len(dup.Widgets) != 1 || dup.Widgets[0].InstanceID == "one" || dup.IsDefault {
		t.Errorf("DuplicateDashboard = %+v", dup)
	}
	if x := must(c.SetDefaultDashboard(ctx, dup.ID))(t); !x.IsDefault {
		t.Errorf("SetDefaultDashboard = %+v", x)
	}
	if ds := must(c.Dashboards(ctx))(t); ds[0].ID != dup.ID || ds[1].IsDefault {
		t.Errorf("Dashboards = %+v", ds)
	}
	noErr(t, c.DeleteDashboard(ctx, dup.ID))
	if x := must(c.GetDashboard(ctx, home.ID))(t); !x.IsDefault {
		t.Error("the oldest dashboard did not become the default")
	}
	noErr(t, c.DeleteDashboard(ctx, d.ID))
	if ds := must(c.Dashboards(ctx))(t); len(ds) == 1 {
		if err := c.DeleteDashboard(ctx, home.ID); !errors.Is(err, ErrConflict) {
			t.Errorf("deleting the last dashboard = %v, want ErrConflict", err)
		}
	}
}
