// Package http provides an HTTP-based mcache client.
package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	mcache "github.com/mcache-team/mcache-sdk-go"
)

// Client communicates with mcache over HTTP REST.
type Client struct {
	base    string
	httpc   *http.Client
}

// New creates an HTTP client targeting the given base URL (e.g. "http://localhost:8080").
func New(baseURL string, opts ...Option) *Client {
	c := &Client{
		base:  baseURL,
		httpc: &http.Client{Timeout: 10 * time.Second},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Option configures the HTTP client.
type Option func(*Client)

// WithTimeout sets the HTTP request timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.httpc.Timeout = d }
}

// WithHTTPClient replaces the underlying http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.httpc = hc }
}

var _ mcache.Client = (*Client)(nil)

// ---- request/response types ----

type insertReq struct {
	Prefix  string      `json:"prefix"`
	Data    interface{} `json:"data"`
	Timeout int64       `json:"timeout,omitempty"` // nanoseconds
}

type updateReq struct {
	Data    interface{} `json:"data"`
	Timeout int64       `json:"timeout,omitempty"`
}

type itemResp struct {
	Prefix     string      `json:"prefix"`
	Data       interface{} `json:"data"`
	ExpireTime time.Time   `json:"expireTime"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"UpdatedAt"`
}

type errResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ---- Client methods ----

func (c *Client) Insert(ctx context.Context, prefix string, data interface{}, opts ...mcache.InsertOption) error {
	body := insertReq{Prefix: prefix, Data: data}
	if len(opts) > 0 && opts[0].TTL > 0 {
		body.Timeout = opts[0].TTL.Nanoseconds()
	}
	resp, err := c.do(ctx, http.MethodPut, "/v1/data", body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusCreated:
		return nil
	case http.StatusConflict:
		return mcache.ErrAlreadyExists
	default:
		return c.parseError(resp)
	}
}

func (c *Client) Get(ctx context.Context, prefix string) (*mcache.Item, error) {
	resp, err := c.do(ctx, http.MethodGet, "/v1/data/"+url.PathEscape(prefix), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, mcache.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, c.parseError(resp)
	}
	var item itemResp
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		return nil, err
	}
	return toItem(&item), nil
}

func (c *Client) Update(ctx context.Context, prefix string, data interface{}, opts ...mcache.InsertOption) error {
	body := updateReq{Data: data}
	if len(opts) > 0 && opts[0].TTL > 0 {
		body.Timeout = opts[0].TTL.Nanoseconds()
	}
	resp, err := c.do(ctx, http.MethodPost, "/v1/data/"+url.PathEscape(prefix), body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return mcache.ErrNotFound
	default:
		return c.parseError(resp)
	}
}

func (c *Client) Delete(ctx context.Context, prefix string) error {
	resp, err := c.do(ctx, http.MethodDelete, "/v1/data/"+url.PathEscape(prefix), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return mcache.ErrNotFound
	default:
		return c.parseError(resp)
	}
}

func (c *Client) ListByPrefix(ctx context.Context, prefix string) ([]*mcache.Item, error) {
	path := "/v1/data/listByPrefix?prefix=" + url.QueryEscape(prefix)
	resp, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, c.parseError(resp)
	}
	var items []itemResp
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		return nil, err
	}
	result := make([]*mcache.Item, 0, len(items))
	for i := range items {
		result = append(result, toItem(&items[i]))
	}
	return result, nil
}

func (c *Client) Close() error { return nil }

// ---- helpers ----

func (c *Client) do(ctx context.Context, method, path string, body interface{}) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.httpc.Do(req)
}

func (c *Client) parseError(resp *http.Response) error {
	var e errResp
	b, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(b, &e)
	if e.Message != "" {
		return fmt.Errorf("mcache http %d: %s", resp.StatusCode, e.Message)
	}
	return fmt.Errorf("mcache http %d", resp.StatusCode)
}

func toItem(r *itemResp) *mcache.Item {
	return &mcache.Item{
		Prefix:     r.Prefix,
		Data:       r.Data,
		ExpireTime: r.ExpireTime,
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
	}
}
