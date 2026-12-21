// Package kvclient is a small client for the key/value config service.
package kvclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-resty/resty/v2"
)

// Client talks to the key/value service.
type Client struct {
	rc *resty.Client
}

// NewClient returns a client for baseURL that authenticates with token.
func NewClient(baseURL, token string) (*Client, error) {
	if baseURL == "" {
		return nil, errors.New("base url is required")
	}
	if token == "" {
		return nil, errors.New("token is required")
	}
	return &Client{rc: newRestyClient(baseURL, token)}, nil
}

func newRestyClient(baseURL, token string) *resty.Client {
	c := resty.New()
	c.SetBaseURL(baseURL)
	c.SetHeader("Accept", "application/json")
	c.SetHeader("X-API-Token", token)
	return c
}

// Set stores value under key.
func (c *Client) Set(ctx context.Context, key, value string) error {
	resp, err := c.rc.R().SetContext(ctx).SetBody(map[string]string{"value": value}).Put("/v1/kv/" + key)
	if err != nil {
		return fmt.Errorf("setting %s: %w", key, err)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return fmt.Errorf("setting %s: unexpected status %d", key, resp.StatusCode())
	}
	return nil
}

// Get returns the value stored under key.
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	var out struct {
		Value string `json:"value"`
	}
	resp, err := c.rc.R().SetContext(ctx).SetResult(&out).Get("/v1/kv/" + key)
	if err != nil {
		return "", fmt.Errorf("getting %s: %w", key, err)
	}
	if resp.StatusCode() == http.StatusNotFound {
		return "", fmt.Errorf("getting %s: not found", key)
	}
	if resp.StatusCode() != http.StatusOK {
		return "", fmt.Errorf("getting %s: unexpected status %d", key, resp.StatusCode())
	}
	return out.Value, nil
}

// Delete removes key.
func (c *Client) Delete(ctx context.Context, key string) error {
	resp, err := c.rc.R().SetContext(ctx).Delete("/v1/kv/" + key)
	if err != nil {
		return fmt.Errorf("deleting %s: %w", key, err)
	}
	if resp.StatusCode() != http.StatusNoContent && resp.StatusCode() != http.StatusNotFound {
		return fmt.Errorf("deleting %s: unexpected status %d", key, resp.StatusCode())
	}
	return nil
}
