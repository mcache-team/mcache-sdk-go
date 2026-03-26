// Package mcache provides client interfaces for the mcache cache service.
// Two implementations are available: HTTP (mcache/http) and gRPC (mcache/grpc).
package mcache

import (
	"context"
	"time"
)

// Item represents a cache entry returned by the server.
type Item struct {
	Prefix     string      `json:"prefix"`
	Data       interface{} `json:"data"`
	ExpireTime time.Time   `json:"expireTime,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"UpdatedAt"`
}

// InsertOption configures an insert or update operation.
type InsertOption struct {
	// TTL sets the time-to-live for the cache entry. Zero means no expiry.
	TTL time.Duration
}

// Client is the unified interface for interacting with mcache.
type Client interface {
	// Insert creates a new cache entry. Returns ErrAlreadyExists if prefix exists.
	Insert(ctx context.Context, prefix string, data interface{}, opt ...InsertOption) error

	// Get retrieves a cache entry by exact prefix. Returns ErrNotFound if missing or expired.
	Get(ctx context.Context, prefix string) (*Item, error)

	// Update modifies an existing cache entry. Returns ErrNotFound if prefix does not exist.
	Update(ctx context.Context, prefix string, data interface{}, opt ...InsertOption) error

	// Delete removes a cache entry. Returns ErrNotFound if prefix does not exist.
	Delete(ctx context.Context, prefix string) error

	// ListByPrefix returns all direct child items under the given prefix path.
	ListByPrefix(ctx context.Context, prefix string) ([]*Item, error)

	// Close releases any underlying connections.
	Close() error
}

// Sentinel errors returned by Client methods.
var (
	ErrNotFound    = errorString("mcache: not found")
	ErrAlreadyExists = errorString("mcache: already exists")
)

type errorString string

func (e errorString) Error() string { return string(e) }
