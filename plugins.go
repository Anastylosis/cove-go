package cove

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Plugin is a Python plugin in Cove's plugins folder, or an [Extension] seen
// through the older plugin calls.
type Plugin struct {
	ID          string `json:"id"` // a Python plugin's folder
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	// Enabled is only what [Client.SetPluginsEnabled] set. Whether an extension
	// runs is [Extension].Enabled.
	Enabled  bool            `json:"enabled"`
	Tasks    []PluginTask    `json:"tasks"`
	Settings []PluginSetting `json:"settings"`
	URL      *string         `json:"url"`
}

// PluginTask is a task a plugin offers. For an extension's job, Name is the
// job's id and Description its name.
type PluginTask struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// PluginSetting is a setting a plugin declares.
type PluginSetting struct {
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	DisplayName *string `json:"displayName"`
	Description *string `json:"description"`
}

// Plugins returns the plugins and loaded extensions.
func (c *Client) Plugins(ctx context.Context) ([]Plugin, error) {
	var out []Plugin
	return out, c.do(ctx, http.MethodGet, "/api/plugins", nil, &out)
}

// PluginTasks returns every plugin's tasks, without saying whose: that is in
// [Plugin].Tasks.
func (c *Client) PluginTasks(ctx context.Context) ([]PluginTask, error) {
	var out []PluginTask
	return out, c.do(ctx, http.MethodGet, "/api/plugins/tasks", nil, &out)
}

// RunPluginTask starts a plugin's task and returns the job id, for
// [Client.WaitJob]. args may be nil. A disabled plugin gives [ErrConflict].
// The job of a Python plugin completes whatever comes of it, a task it does
// not have included: only Cove's log tells.
func (c *Client) RunPluginTask(ctx context.Context, pluginID, task string, args map[string]string) (string, error) {
	if strings.TrimSpace(pluginID) == "" || strings.TrimSpace(task) == "" {
		return "", errors.New("cove: running a plugin needs its id and a task")
	}
	return c.startJob(ctx, "/api/plugins/run-task", map[string]any{"pluginId": pluginID, "taskName": task, "args": args})
}

// SetPluginsEnabled turns plugins on or off by id. It is meant for Python
// plugins; use [Client.EnableExtension] and [Client.DisableExtension] for
// extensions. **It turns an extension off with all that depend on it**, or on
// with what it depends on, and does not tell which. Cove also remembers it
// apart: an extension turned off here gives [ErrConflict] in [Client.RunPluginTask]
// until it is turned on here, and one without code, such as a bundle, is not
// turned on here at all. One that does not start gives [ErrConflict], with the
// ones after it not looked at. An unknown id is no error.
func (c *Client) SetPluginsEnabled(ctx context.Context, enabled map[string]bool) error {
	if len(enabled) == 0 {
		return errors.New("cove: no plugins to turn on or off")
	}
	return c.do(ctx, http.MethodPost, "/api/plugins/settings", map[string]any{"enabledMap": enabled}, nil)
}

// PluginConfig returns the settings of a plugin or extension, empty when it
// has none. Numbers are [json.Number], so that they go back as they came.
func (c *Client) PluginConfig(ctx context.Context, id string) (map[string]any, error) {
	path, err := pluginConfigPath(id)
	if err != nil {
		return nil, err
	}
	var raw rawBody
	if err := c.do(ctx, http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, decodeNumbers(raw, &out)
}

// SetPluginConfig replaces all settings of a plugin or extension: start from
// [Client.PluginConfig]. Cove keeps settings for an id it does not know too. A nil map is refused; an empty one clears them.
func (c *Client) SetPluginConfig(ctx context.Context, id string, values map[string]any) error {
	path, err := pluginConfigPath(id)
	if err != nil {
		return err
	}
	if values == nil {
		return errors.New("cove: nil plugin settings would clear them all; pass an empty map for that")
	}
	return c.do(ctx, http.MethodPost, path, values, nil)
}

func pluginConfigPath(id string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", errors.New("cove: a plugin needs its id")
	}
	return "/api/plugins/" + url.PathEscape(id) + "/config", nil
}

// ReloadPlugins starts the enabled extensions that are not running and
// forgets those whose files are gone.
func (c *Client) ReloadPlugins(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/api/plugins/reload", nil, nil)
}
