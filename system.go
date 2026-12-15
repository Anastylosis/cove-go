package cove

import (
	"context"
	"net/http"
)

// Status is Cove's /api/system/status, which needs no authentication.
type Status struct {
	Version           string `json:"version"`
	AuthEnabled       bool   `json:"authEnabled"`
	MigrationRequired bool   `json:"migrationRequired"`
}

// Status reports the server's version and whether authentication is on.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	var s Status
	if err := c.do(ctx, http.MethodGet, "/api/system/status", nil, &s); err != nil {
		return nil, err
	}
	return &s, nil
}
