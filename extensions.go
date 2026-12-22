package cove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Extension is an extension installed in Cove, one that failed to load
// included.
type Extension struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	Description *string `json:"description"`
	Author      *string `json:"author"`
	URL         *string `json:"url"`
	IconURL     *string `json:"iconUrl"`
	Enabled     bool    `json:"enabled"`
	// What it adds to Cove.
	HasUI         bool     `json:"hasUI"`
	HasAPI        bool     `json:"hasApi"`
	HasState      bool     `json:"hasState"` // see [Client.ExtensionData]
	HasJobs       bool     `json:"hasJobs"`  // see Jobs
	HasEvents     bool     `json:"hasEvents"`
	HasData       bool     `json:"hasData"`
	HasMiddleware bool     `json:"hasMiddleware"`
	HasActions    bool     `json:"hasActions"`
	Categories    []string `json:"categories"`
	// What it needs; Dependencies maps the id of an extension to a version
	// range.
	MinCoveVersion       *string              `json:"minCoveVersion"`
	Dependencies         map[string]string    `json:"dependencies"`
	ExternalDependencies []ExternalDependency `json:"externalDependencies"`
	Settings             []ExtensionSetting   `json:"settings"`
	Kind                 string               `json:"kind"`   // "extension", "bundle", "scraper-pack", …
	Source               string               `json:"source"` // "builtin", "registry", "url", "upload", …
	InstalledAt          *time.Time           `json:"installedAt"`
	Jobs                 []ExtensionJob       `json:"jobs"`
	// RestartRequiredReason and FailureReason say why it does not run.
	RestartRequiredReason *string `json:"restartRequiredReason"`
	FailureReason         *string `json:"failureReason"`
}

// ExtensionJob is a job an extension offers, for [Client.RunExtensionJob].
type ExtensionJob struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

// ExternalDependency is a tool or service outside Cove an extension uses.
type ExternalDependency struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Kind                 string   `json:"kind"`
	Required             bool     `json:"required"`
	Description          *string  `json:"description"`
	VersionRequirement   *string  `json:"versionRequirement"`
	Executables          []string `json:"executables"`
	EnvironmentVariables []string `json:"environmentVariables"`
	ConfigurationKeys    []string `json:"configurationKeys"`
	InstallHint          *string  `json:"installHint"`
	NativeHint           *string  `json:"nativeHint"`
	DockerHint           *string  `json:"dockerHint"`
	URL                  *string  `json:"url"`
	ExtensionIDs         []string `json:"extensionIds"`
	SettingsKey          *string  `json:"settingsKey"`
}

// ExtensionSetting is a setting an extension declares; its value is among
// the [Client.PluginConfig].
type ExtensionSetting struct {
	Name         string   `json:"name"`
	Type         string   `json:"type"`
	DisplayName  *string  `json:"displayName"`
	Description  *string  `json:"description"`
	ExtensionIDs []string `json:"extensionIds"`
	Key          *string  `json:"key"`
	Label        *string  `json:"label"`
	DefaultValue *string  `json:"defaultValue"`
	Scope        *string  `json:"scope"`
}

const extensionsPath = "/api/extensions"

func extensionPath(id, rest string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", errors.New("cove: an extension needs its id")
	}
	return extensionsPath + "/" + url.PathEscape(id) + rest, nil
}

// Extensions returns the installed extensions, of one category when it is
// not empty.
func (c *Client) Extensions(ctx context.Context, category string) ([]Extension, error) {
	v := url.Values{}
	if category != "" {
		v.Set("category", category)
	}
	var out []Extension
	return out, c.do(ctx, http.MethodGet, withQuery(extensionsPath, v), nil, &out)
}

// ExtensionCategories returns the categories of the installed extensions.
func (c *Client) ExtensionCategories(ctx context.Context) ([]string, error) {
	var out []string
	return out, c.do(ctx, http.MethodGet, extensionsPath+"/categories", nil, &out)
}

// ExtensionProblem is a requirement of an extension that is not met.
type ExtensionProblem struct {
	ExtensionID  string  `json:"extensionId"`
	DependencyID *string `json:"dependencyId"` // nil when it is Cove's version
	Message      string  `json:"message"`
}

// ExtensionProblems returns the unmet requirements of all loaded extensions.
func (c *Client) ExtensionProblems(ctx context.Context) ([]ExtensionProblem, error) {
	var out []ExtensionProblem
	return out, c.do(ctx, http.MethodGet, extensionsPath+"/dependencies/validate", nil, &out)
}

// MissingDependencies returns the ids of the extensions a loaded one needs,
// at any remove, that are not installed. One without code of its own, such as
// a scraper pack, gives [ErrNotFound].
func (c *Client) MissingDependencies(ctx context.Context, id string) ([]string, error) {
	path, err := extensionPath(id, "/dependencies/missing")
	if err != nil {
		return nil, err
	}
	var out []string
	return out, c.do(ctx, http.MethodGet, path, nil, &out)
}

// EnableExtension turns an extension on, and those it depends on, and
// returns the ids of all it turned on. It is an error when Cove leaves the
// extension off, as it does without saying so when a dependency is missing.
// Whether it then started is in its [Extension].FailureReason.
func (c *Client) EnableExtension(ctx context.Context, id string) ([]string, error) {
	path, err := extensionPath(id, "/enable")
	if err != nil {
		return nil, err
	}
	var out struct {
		IDs []string `json:"enabledExtensions"`
	}
	if err := c.do(ctx, http.MethodPost, path, nil, &out); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(out.IDs, func(x string) bool { return strings.EqualFold(x, id) }) {
		return out.IDs, fmt.Errorf("cove: extension %s stays disabled; an extension it depends on may be missing", id)
	}
	return out.IDs, nil
}

// DisableExtension turns an extension off, **and every one that depends on
// it**, and returns the ids of all it turned off.
func (c *Client) DisableExtension(ctx context.Context, id string) ([]string, error) {
	path, err := extensionPath(id, "/disable")
	if err != nil {
		return nil, err
	}
	var out struct {
		IDs []string `json:"disabledExtensions"`
	}
	return out.IDs, c.do(ctx, http.MethodPost, path, nil, &out)
}

// ExtensionData returns what an extension stored, by key. One that stores
// nothing by design (HasState is false) gives [ErrNotFound].
func (c *Client) ExtensionData(ctx context.Context, id string) (map[string]string, error) {
	path, err := extensionPath(id, "/data")
	if err != nil {
		return nil, err
	}
	var out map[string]string
	return out, c.do(ctx, http.MethodGet, path, nil, &out)
}

// SetExtensionData changes one value an extension stored. Cove cannot take
// a key with a slash.
func (c *Client) SetExtensionData(ctx context.Context, id, key, value string) error {
	if strings.TrimSpace(key) == "" || strings.Contains(key, "/") {
		return errors.New("cove: extension data needs a key, without slashes")
	}
	path, err := extensionPath(id, "/data/"+url.PathEscape(key))
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, path, value, nil)
}

// RunExtensionJob starts one of an extension's Jobs and returns the job id,
// for [Client.WaitJob]. params are the extension's own and may be nil.
func (c *Client) RunExtensionJob(ctx context.Context, id, jobID string, params map[string]string) (string, error) {
	path, err := extensionPath(id, "/jobs/"+url.PathEscape(jobID)+"/run")
	if err != nil {
		return "", err
	}
	return c.startJob(ctx, path, params)
}

// ExtensionDependencyError means Cove did nothing, because the extension
// needs others (on an install) or others need it (on an uninstall). Set
// WithDependencies or WithDependents to go ahead.
type ExtensionDependencyError struct {
	ExtensionID string
	Missing     []RegistryDependency // on an install
	Dependents  []DependentExtension // on an uninstall
}

func (e *ExtensionDependencyError) Error() string {
	var ids []string
	if len(e.Dependents) > 0 {
		for _, d := range e.Dependents {
			ids = append(ids, d.ID)
		}
		return fmt.Sprintf("cove: extension %s not uninstalled: %s need it", e.ExtensionID, strings.Join(ids, ", "))
	}
	for _, d := range e.Missing {
		ids = append(ids, d.ID)
	}
	return fmt.Sprintf("cove: extension %s not installed: it needs %s", e.ExtensionID, strings.Join(ids, ", "))
}

// DependentExtension is an installed extension that depends on another.
type DependentExtension struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Enabled bool   `json:"enabled"`
	Kind    string `json:"kind"`
	Source  string `json:"source"`
}

// InstalledExtension is what an install did.
type InstalledExtension struct {
	ID           string   `json:"extensionId"`
	Version      string   `json:"version"` // empty from the registry unless asked for
	Path         string   `json:"path"`    // on the server
	Dependencies []string `json:"installedDependencies"`
}

// InstallExtensionFromURL has Cove download an extension's ZIP and install
// it, replacing the one installed. **An extension is code that runs in Cove
// with all its rights**, and Cove does not check this one: calling this is
// the confirmation Cove asks for. It is not held to the HTTP client's
// timeout.
func (c *Client) InstallExtensionFromURL(ctx context.Context, packageURL string) (*InstalledExtension, error) {
	return itemCall[InstalledExtension](context.WithValue(ctx, noTimeout{}, true), c, http.MethodPost, extensionsPath+"/install-from-url",
		map[string]any{"url": packageURL, "trustUnverified": true})
}

// InstallExtensionFromZIP uploads an extension's ZIP and installs it, as
// [Client.InstallExtensionFromURL] does and with the same warning. The ZIP
// has an extension.json at its root or in its only folder. One that does not
// start is an error, but it stays installed.
func (c *Client) InstallExtensionFromZIP(ctx context.Context, file io.Reader) (*InstalledExtension, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", "extension.zip")
	if err == nil {
		_, err = io.Copy(part, file)
	}
	if err == nil {
		err = mw.WriteField("trustUnverified", "true")
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("cove: extension: %w", err)
	}
	var out InstalledExtension
	if err := c.doBody(context.WithValue(ctx, noTimeout{}, true), http.MethodPost, extensionsPath+"/install-from-zip", mw.FormDataContentType(), buf.Bytes(), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ExtensionUninstall names an extension to uninstall.
type ExtensionUninstall struct {
	ExtensionID string `json:"extensionId"`
	// WithDependents uninstalls those that depend on it too; without it they
	// make the call fail with an [ExtensionDependencyError].
	WithDependents bool `json:"uninstallDependents"`
}

// UninstallExtension removes an extension and its files, wherever it was
// installed from, and returns the ids of all it removed.
func (c *Client) UninstallExtension(ctx context.Context, u ExtensionUninstall) ([]string, error) {
	if strings.TrimSpace(u.ExtensionID) == "" {
		return nil, errors.New("cove: an extension needs its id")
	}
	var out struct {
		Blocked    bool                 `json:"requiresDependents"`
		Dependents []DependentExtension `json:"dependents"`
		IDs        []string             `json:"uninstalledExtensions"`
	}
	if err := c.do(ctx, http.MethodPost, extensionsPath+"/registry/uninstall", u, &out); err != nil {
		return nil, err
	}
	if out.Blocked {
		return nil, &ExtensionDependencyError{ExtensionID: u.ExtensionID, Dependents: out.Dependents}
	}
	return out.IDs, nil
}

// RegistryExtension is an extension in Cove's registry.
type RegistryExtension struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Version        string     `json:"version"` // the newest
	Description    *string    `json:"description"`
	Author         *string    `json:"author"`
	IconURL        *string    `json:"iconUrl"`
	Kind           string     `json:"kind"`
	Categories     []string   `json:"categories"`
	UpdatedAt      *time.Time `json:"updatedAt"`
	MinCoveVersion *string    `json:"minCoveVersion"`
	// Only [Client.RegistryExtension] fills these.
	URL                  *string              `json:"url"`
	Readme               *string              `json:"readme"`
	Changelog            *string              `json:"changelog"`
	Screenshots          []string             `json:"screenshots"`
	Dependencies         map[string]string    `json:"dependencies"`
	ExternalDependencies []ExternalDependency `json:"externalDependencies"`
	Settings             []ExtensionSetting   `json:"settings"`
	Versions             []RegistryVersion    `json:"versions"`
}

// RegistryVersion is one release of a [RegistryExtension].
type RegistryVersion struct {
	Version        string            `json:"version"`
	ReleasedAt     *time.Time        `json:"releasedAt"`
	Changelog      *string           `json:"changelog"`
	MinCoveVersion *string           `json:"minCoveVersion"`
	Checksum       *string           `json:"checksum"`
	Dependencies   map[string]string `json:"dependencies"`
}

// RegistryDependency is an extension another one needs before it installs.
type RegistryDependency struct {
	ID                string  `json:"id"`
	VersionConstraint string  `json:"versionConstraint"`
	Name              *string `json:"name"`
	ResolvedVersion   *string `json:"resolvedVersion"`
	Available         bool    `json:"available"` // the registry has a version that fits
	Installed         bool    `json:"installed"` // but in a version that does not fit
}

// RegistryUpdate is a newer version of an installed extension.
type RegistryUpdate struct {
	ExtensionID    string  `json:"extensionId"`
	CurrentVersion string  `json:"currentVersion"`
	LatestVersion  string  `json:"latestVersion"`
	Changelog      *string `json:"changelog"`
}

// RegistrySearch picks extensions in the registry; the zero value, all.
type RegistrySearch struct {
	Query    string
	Category string
	Type     string // "scraper", "downloader" or "extension"
	Sort     string // "relevance" (the default), "downloads", "updated" or "name"
}

// SearchRegistry returns one page (1-based, Cove's default 20 when perPage is
// not positive) of the extensions in Cove's registry on the internet, and how
// many match.
func (c *Client) SearchRegistry(ctx context.Context, s RegistrySearch, pageNum, perPage int) ([]RegistryExtension, int, error) {
	v := url.Values{}
	for k, x := range map[string]string{"q": s.Query, "category": s.Category, "type": s.Type, "sort": s.Sort} {
		if x != "" {
			v.Set(k, x)
		}
	}
	v.Set("page", strconv.Itoa(max(pageNum, 1)))
	if perPage > 0 {
		v.Set("pageSize", strconv.Itoa(perPage))
	}
	var out struct {
		Items []RegistryExtension `json:"items"`
		Total int                 `json:"totalCount"`
	}
	err := c.do(ctx, http.MethodGet, withQuery(extensionsPath+"/registry/search", v), nil, &out)
	return out.Items, out.Total, err
}

// RegistryExtension returns one extension of the registry with its versions.
func (c *Client) RegistryExtension(ctx context.Context, id string) (*RegistryExtension, error) {
	path, err := extensionPath(id, "")
	if err != nil {
		return nil, err
	}
	return itemCall[RegistryExtension](ctx, c, http.MethodGet, registryPath(path), nil)
}

// registryPath turns an extension's path into that of the registry's.
func registryPath(path string) string {
	return extensionsPath + "/registry" + strings.TrimPrefix(path, extensionsPath)
}

// RegistryCategories returns the registry's categories.
func (c *Client) RegistryCategories(ctx context.Context) ([]string, error) {
	var out []string
	return out, c.do(ctx, http.MethodGet, extensionsPath+"/registry/categories", nil, &out)
}

// RegistryUpdates returns the installed extensions the registry has a newer
// version of; [Client.InstallExtension] updates them.
func (c *Client) RegistryUpdates(ctx context.Context) ([]RegistryUpdate, error) {
	var out []RegistryUpdate
	return out, c.do(ctx, http.MethodGet, extensionsPath+"/registry/updates", nil, &out)
}

// RegistryDependencies returns what else installing the newest version of an
// extension that runs on this Cove would install.
func (c *Client) RegistryDependencies(ctx context.Context, id string) ([]RegistryDependency, error) {
	path, err := extensionPath(id, "/dependencies")
	if err != nil {
		return nil, err
	}
	var out []RegistryDependency
	return out, c.do(ctx, http.MethodGet, registryPath(path), nil, &out)
}

// ExtensionInstall names an extension of the registry to install.
type ExtensionInstall struct {
	ExtensionID string `json:"extensionId"`
	Version     string `json:"version"` // the newest that runs on this Cove when empty
	// WithDependencies installs what it needs too; without it that makes the
	// call fail with an [ExtensionDependencyError].
	WithDependencies bool `json:"installDependencies"`
}

// InstallExtension installs an extension from Cove's registry, or updates it.
// **An extension is code that runs in Cove with all its rights.** The call is
// not held to the HTTP client's timeout.
func (c *Client) InstallExtension(ctx context.Context, i ExtensionInstall) (*InstalledExtension, error) {
	if strings.TrimSpace(i.ExtensionID) == "" {
		return nil, errors.New("cove: an extension needs its id")
	}
	var out struct {
		InstalledExtension
		Blocked bool                 `json:"requiresDependencies"`
		Missing []RegistryDependency `json:"missingDependencies"`
	}
	if err := c.do(context.WithValue(ctx, noTimeout{}, true), http.MethodPost, extensionsPath+"/registry/install", i, &out); err != nil {
		return nil, err
	}
	if out.Blocked {
		return nil, &ExtensionDependencyError{ExtensionID: i.ExtensionID, Missing: out.Missing}
	}
	out.ID, out.Version = i.ExtensionID, i.Version
	return &out.InstalledExtension, nil
}

// ExtensionUI is what the enabled extensions add to the web UI.
type ExtensionUI struct {
	RuntimeVersion *string `json:"frontendRuntimeVersion"`
	// ScriptURL and StylesURL are paths on the server, nil when there is
	// nothing to load.
	ScriptURL *string             `json:"jsBundleUrl"`
	StylesURL *string             `json:"cssBundleUrl"`
	Bundles   []ExtensionUIBundle `json:"extensionBundles"`
	// Contributions are the rest as Cove's own JSON, by its names: "pages",
	// "themes", "actions", "dashboardWidgets", …
	Contributions map[string][]json.RawMessage `json:"-"`
}

// ExtensionUIBundle is one extension's script and styles.
type ExtensionUIBundle struct {
	ExtensionID  string   `json:"extensionId"`
	Version      string   `json:"version"`
	ScriptURL    *string  `json:"jsBundleUrl"`
	StylesURL    *string  `json:"cssBundleUrl"`
	Dependencies []string `json:"dependencies"`
}

// UnmarshalJSON sorts the lists it does not know into Contributions.
func (u *ExtensionUI) UnmarshalJSON(b []byte) error {
	type plain ExtensionUI
	if err := json.Unmarshal(b, (*plain)(u)); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return err
	}
	u.Contributions = map[string][]json.RawMessage{}
	for k, raw := range all {
		var list []json.RawMessage
		if k != "extensionBundles" && len(raw) > 0 && raw[0] == '[' && json.Unmarshal(raw, &list) == nil {
			u.Contributions[k] = list
		}
	}
	return nil
}

// ExtensionUI returns what the enabled extensions add to the web UI.
func (c *Client) ExtensionUI(ctx context.Context) (*ExtensionUI, error) {
	return itemCall[ExtensionUI](ctx, c, http.MethodGet, extensionsPath+"/manifest", nil)
}

// MediaExtensionScript is the JavaScript module that loads every enabled
// extension's.
func MediaExtensionScript() Media { return Media{extensionsPath + "/bundles/ui.mjs"} }

// MediaExtensionStyles is the style sheet that loads every enabled
// extension's.
func MediaExtensionStyles() Media { return Media{extensionsPath + "/bundles/ui.css"} }

// MediaExtensionAsset is a file of a loaded extension, by its path in the
// package.
func MediaExtensionAsset(id, path string) Media {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return Media{extensionsPath + "/assets/" + url.PathEscape(id) + "/" + strings.Join(parts, "/")}
}
