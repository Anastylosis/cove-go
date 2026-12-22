package cove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DashboardSummary is one of the user's dashboards without its widgets.
type DashboardSummary struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"isDefault"`
	Version   int       `json:"version"` // goes up with every save
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Dashboard is a page of widgets, such as the web UI's home page.
type Dashboard struct {
	DashboardSummary
	Widgets []DashboardWidget `json:"widgets"`
}

// DashboardWidget is one widget of a dashboard.
type DashboardWidget struct {
	InstanceID string `json:"instanceId"` // any text, unique in the dashboard
	Owner      string `json:"owner"`      // "cove.core" or an extension's id
	Key        string `json:"widgetKey"`  // such as "collection"
	Label      string `json:"label"`
	// Configuration is the widget's own JSON, {} at least.
	Configuration json.RawMessage `json:"configuration"`
	// Presentation is "flow" (the default) or "canvas", which must be the
	// dashboard's only widget.
	Presentation string           `json:"presentation,omitempty"`
	Layout       *DashboardLayout `json:"layout,omitempty"`
}

// DashboardLayout sizes a flow widget; nil leaves a value to Cove. Rows,
// CardSize and Pages only matter to a grid of cards.
type DashboardLayout struct {
	Width    *int `json:"width,omitempty"`    // 1 the full row, 2 half of it, … 5 a fifth
	Rows     *int `json:"rows,omitempty"`     // 1 to 20
	CardSize *int `json:"cardSize,omitempty"` // 0 to 8
	Pages    *int `json:"pages,omitempty"`    // 1 to 20
}

// DashboardView is what the web UI's home page shows.
type DashboardView struct {
	Dashboards []DashboardSummary `json:"dashboards"`
	Dashboard  *Dashboard         `json:"dashboard"` // nil when the user has none
	// RequestedFound is false when Dashboard is the default one because the
	// one asked for is not there, or when there is none at all.
	RequestedFound bool          `json:"requestedFound"`
	SavedFilters   []SavedFilter `json:"savedFilters"` // those the widgets use
}

const dashboardsPath = "/api/dashboards"

func dashboardPath(id int) string { return fmt.Sprintf("%s/%d", dashboardsPath, id) }

// Dashboards returns the user's dashboards, the default one first.
func (c *Client) Dashboards(ctx context.Context) ([]DashboardSummary, error) {
	var out []DashboardSummary
	return out, c.do(ctx, http.MethodGet, dashboardsPath, nil, &out)
}

// GetDashboard returns one of the user's dashboards; another user's gives
// [ErrNotFound].
func (c *Client) GetDashboard(ctx context.Context, id int) (*Dashboard, error) {
	return itemCall[Dashboard](ctx, c, http.MethodGet, dashboardPath(id), nil)
}

// DashboardView returns a dashboard, the default one when id is 0 or not
// there, with the list of all and the saved filters it uses.
func (c *Client) DashboardView(ctx context.Context, id int) (*DashboardView, error) {
	path := dashboardsPath + "/view"
	if id != 0 {
		path += fmt.Sprintf("?id=%d", id)
	}
	return itemCall[DashboardView](ctx, c, http.MethodGet, path, nil)
}

// BootstrapDashboard returns the user's default dashboard. A user without
// any first gets one named "Home" with widgets, or with Cove's own choice
// when widgets is nil.
func (c *Client) BootstrapDashboard(ctx context.Context, widgets []DashboardWidget) (*Dashboard, error) {
	if err := checkWidgets(widgets); err != nil {
		return nil, err
	}
	return itemCall[Dashboard](ctx, c, http.MethodPost, dashboardsPath+"/bootstrap", map[string]any{"widgets": widgets})
}

// CreateDashboard adds an empty dashboard; the user's first becomes the
// default. A name the user already has, in any case, gives [ErrConflict].
func (c *Client) CreateDashboard(ctx context.Context, name string) (*Dashboard, error) {
	return c.nameDashboard(ctx, dashboardsPath, name)
}

// DuplicateDashboard copies a dashboard under a new name.
func (c *Client) DuplicateDashboard(ctx context.Context, id int, name string) (*Dashboard, error) {
	return c.nameDashboard(ctx, dashboardPath(id)+"/duplicate", name)
}

func (c *Client) nameDashboard(ctx context.Context, path, name string) (*Dashboard, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errNoDashboardName
	}
	return itemCall[Dashboard](ctx, c, http.MethodPost, path, map[string]string{"name": name})
}

var errNoDashboardName = errors.New("cove: a dashboard needs a name")

// SaveDashboard saves the name and widgets of a dashboard read before, and
// returns it as saved. It gives [ErrConflict] when the dashboard was saved
// since (an [HTTPError] with the code DASHBOARD_VERSION_CONFLICT) or the
// name is taken. Nil Widgets are refused; empty ones empty the dashboard.
func (c *Client) SaveDashboard(ctx context.Context, d Dashboard) (*Dashboard, error) {
	if strings.TrimSpace(d.Name) == "" {
		return nil, errNoDashboardName
	}
	if d.Widgets == nil {
		return nil, errors.New("cove: saving a dashboard needs its widgets; read it with GetDashboard first")
	}
	if err := checkWidgets(d.Widgets); err != nil {
		return nil, err
	}
	return itemCall[Dashboard](ctx, c, http.MethodPut, dashboardPath(d.ID), map[string]any{
		"name": d.Name, "expectedVersion": d.Version, "widgets": d.Widgets,
	})
}

// checkWidgets refuses a widget without a configuration: it would be saved
// as null.
func checkWidgets(ws []DashboardWidget) error {
	for _, w := range ws {
		if len(w.Configuration) == 0 {
			return fmt.Errorf("cove: dashboard widget %q needs a configuration, {} at least", w.InstanceID)
		}
	}
	return nil
}

// SetDefaultDashboard makes a dashboard the user's default.
func (c *Client) SetDefaultDashboard(ctx context.Context, id int) (*Dashboard, error) {
	return itemCall[Dashboard](ctx, c, http.MethodPut, dashboardPath(id)+"/default", nil)
}

// DeleteDashboard deletes a dashboard. When it was the default, the oldest
// other one becomes it; the user's last one gives [ErrConflict].
func (c *Client) DeleteDashboard(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, dashboardPath(id), nil, nil)
}
