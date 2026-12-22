package cove

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestDashboardRequests(t *testing.T) {
	ctx := context.Background()
	c, got := replier(t, 200, `{"id":3,"name":"Home","isDefault":true,"version":2,"createdAt":"2026-12-20T20:00:37.4480547Z","updatedAt":"2026-12-20T20:00:37Z",
"widgets":[{"instanceId":"a","owner":"cove.core","widgetKey":"collection","label":"L","configuration":{"source":"group","groupId":1},"presentation":"flow","layout":{"width":2}}],
"dashboards":[{"id":3}],"dashboard":{"id":3,"widgets":[]},"requestedFound":true,"savedFilters":[{"id":8}]}`)
	d := must(c.GetDashboard(ctx, 3))(t)
	if d.Name != "Home" || !d.IsDefault || d.CreatedAt.IsZero() || d.Widgets[0].Key != "collection" || *d.Widgets[0].Layout.Width != 2 {
		t.Errorf("GetDashboard = %+v", d)
	}
	_ = must(c.SaveDashboard(ctx, *d))(t)
	d.Widgets = []DashboardWidget{}
	_ = must(c.SaveDashboard(ctx, *d))(t)
	if v := must(c.DashboardView(ctx, 3))(t); !v.RequestedFound || v.Dashboard.ID != 3 || v.Dashboards[0].ID != 3 || v.SavedFilters[0].ID != 8 {
		t.Errorf("DashboardView = %+v", v)
	}
	_ = must(c.DashboardView(ctx, 0))(t)
	_ = must(c.BootstrapDashboard(ctx, nil))(t)
	_ = must(c.BootstrapDashboard(ctx, []DashboardWidget{{InstanceID: "a", Owner: "o", Key: "k", Label: "l", Configuration: json.RawMessage(`{}`)}}))(t)
	_ = must(c.CreateDashboard(ctx, "Work"))(t)
	_ = must(c.DuplicateDashboard(ctx, 3, "Copy"))(t)
	_ = must(c.SetDefaultDashboard(ctx, 3))(t)
	noErr(t, c.DeleteDashboard(ctx, 3))
	wantReqs(t, *got, []reqCase{
		{"GET", "/api/dashboards/3", ""},
		{"PUT", "/api/dashboards/3", `{"expectedVersion":2,"name":"Home","widgets":[{"instanceId":"a","owner":"cove.core","widgetKey":"collection","label":"L","configuration":{"source":"group","groupId":1},"presentation":"flow","layout":{"width":2}}]}`},
		{"PUT", "/api/dashboards/3", `{"expectedVersion":2,"name":"Home","widgets":[]}`},
		{"GET", "/api/dashboards/view?id=3", ""},
		{"GET", "/api/dashboards/view", ""},
		{"POST", "/api/dashboards/bootstrap", `{"widgets":null}`},
		{"POST", "/api/dashboards/bootstrap", `{"widgets":[{"instanceId":"a","owner":"o","widgetKey":"k","label":"l","configuration":{}}]}`},
		{"POST", "/api/dashboards", `{"name":"Work"}`},
		{"POST", "/api/dashboards/3/duplicate", `{"name":"Copy"}`},
		{"PUT", "/api/dashboards/3/default", ""},
		{"DELETE", "/api/dashboards/3", ""},
	})

	n := len(*got)
	for _, err := range []error{
		func() error { _, err := c.CreateDashboard(ctx, " "); return err }(),
		func() error { _, err := c.SaveDashboard(ctx, Dashboard{Widgets: d.Widgets}); return err }(),
		func() error {
			_, err := c.SaveDashboard(ctx, Dashboard{DashboardSummary: DashboardSummary{ID: 3, Name: "x"}})
			return err
		}(),
	} {
		if err == nil {
			t.Error("refusal accepted")
		}
	}
	if len(*got) != n {
		t.Error("refused calls sent requests")
	}

	l, gotL := replier(t, 200, `[{"id":3,"name":"Home"}]`)
	if ds := must(l.Dashboards(ctx))(t); len(ds) != 1 || ds[0].Name != "Home" {
		t.Errorf("Dashboards = %+v", ds)
	}
	wantReqs(t, *gotL, []reqCase{{"GET", "/api/dashboards", ""}})
}

func TestDashboardWidgetNeedsConfiguration(t *testing.T) {
	c := serve(t, func(http.ResponseWriter, *http.Request) { t.Error("a refused call sent a request") })
	ws := []DashboardWidget{{InstanceID: "a"}}
	if _, err := c.BootstrapDashboard(context.Background(), ws); err == nil {
		t.Error("BootstrapDashboard accepted a widget without a configuration")
	}
	if _, err := c.SaveDashboard(context.Background(), Dashboard{DashboardSummary: DashboardSummary{ID: 1, Name: "n"}, Widgets: ws}); err == nil {
		t.Error("SaveDashboard accepted a widget without a configuration")
	}
}
