package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// APIError is a non-2xx answer from the Gitea API.
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s %s: %d %s", e.Method, e.Path, e.StatusCode, e.Body)
}

// RepoPath returns the API path of a repository, with both names escaped.
func RepoPath(owner, repo string) string {
	return "repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
}

// JSON sends a request with a JSON body (if body is not nil) to path under
// /api/v1 and decodes a JSON response into out (if out is not nil). It is for
// API fields the Gitea SDK does not have. A non-2xx answer is an *APIError.
func (c *Client) JSON(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+"/api/v1/"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{Method: method, Path: path, StatusCode: resp.StatusCode, Body: string(data)}
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// RepoJSON returns the repository as Gitea's API reports it, with every field.
func (c *Client) RepoJSON(ctx context.Context, owner, repo string) (map[string]any, error) {
	var out map[string]any
	err := c.JSON(ctx, http.MethodGet, RepoPath(owner, repo), nil, &out)
	return out, err
}

// PatchRepo changes the given repository settings.
func (c *Client) PatchRepo(ctx context.Context, owner, repo string, fields map[string]any) error {
	return c.JSON(ctx, http.MethodPatch, RepoPath(owner, repo), fields, nil)
}

// BranchProtectionsJSON returns the repository's branch protection rules, in
// priority order, as Gitea's API reports them.
func (c *Client) BranchProtectionsJSON(ctx context.Context, owner, repo string) ([]map[string]any, error) {
	var out []map[string]any
	err := c.JSON(ctx, http.MethodGet, RepoPath(owner, repo)+"/branch_protections", nil, &out)
	return out, err
}

// CreateBranchProtectionJSON creates a branch protection rule.
func (c *Client) CreateBranchProtectionJSON(ctx context.Context, owner, repo string, rule map[string]any) error {
	return c.JSON(ctx, http.MethodPost, RepoPath(owner, repo)+"/branch_protections", rule, nil)
}

// EditBranchProtectionJSON changes the branch protection rule named name.
func (c *Client) EditBranchProtectionJSON(ctx context.Context, owner, repo, name string, rule map[string]any) error {
	return c.JSON(ctx, http.MethodPatch, RepoPath(owner, repo)+"/branch_protections/"+url.PathEscape(name), rule, nil)
}

// DeleteBranchProtectionJSON deletes the branch protection rule named name.
func (c *Client) DeleteBranchProtectionJSON(ctx context.Context, owner, repo, name string) error {
	return c.JSON(ctx, http.MethodDelete, RepoPath(owner, repo)+"/branch_protections/"+url.PathEscape(name), nil, nil)
}
