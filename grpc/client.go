// Package grpc provides a gRPC-based mcache client.
package grpc

import (
	"context"
	"encoding/json"
	"time"

	mcache "github.com/mcache-team/mcache-sdk-go"
	pb "github.com/mcache-team/mcache-sdk-go/grpc/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// Client communicates with mcache over gRPC.
type Client struct {
	conn   *grpc.ClientConn
	inner  pb.CacheServiceClient
}

// New dials the mcache gRPC server at addr (e.g. "localhost:9090").
func New(addr string, opts ...grpc.DialOption) (*Client, error) {
	if len(opts) == 0 {
		opts = []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	}
	//nolint:staticcheck // grpc.Dial is deprecated in newer versions but widely used
	conn, err := grpc.Dial(addr, opts...)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, inner: pb.NewCacheServiceClient(conn)}, nil
}

var _ mcache.Client = (*Client)(nil)

func (c *Client) Insert(ctx context.Context, prefix string, data interface{}, opts ...mcache.InsertOption) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	req := &pb.InsertRequest{Prefix: prefix, Data: b}
	if len(opts) > 0 && opts[0].TTL > 0 {
		req.TtlSeconds = int64(opts[0].TTL / time.Second)
	}
	_, err = c.inner.Insert(ctx, req)
	return mapErr(err)
}

func (c *Client) Get(ctx context.Context, prefix string) (*mcache.Item, error) {
	resp, err := c.inner.Get(ctx, &pb.GetRequest{Prefix: prefix})
	if err != nil {
		return nil, mapErr(err)
	}
	return fromGetResponse(resp), nil
}

func (c *Client) Update(ctx context.Context, prefix string, data interface{}, opts ...mcache.InsertOption) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	req := &pb.UpdateRequest{Prefix: prefix, Data: b}
	if len(opts) > 0 && opts[0].TTL > 0 {
		req.TtlSeconds = int64(opts[0].TTL / time.Second)
	}
	_, err = c.inner.Update(ctx, req)
	return mapErr(err)
}

func (c *Client) Delete(ctx context.Context, prefix string) error {
	_, err := c.inner.Delete(ctx, &pb.DeleteRequest{Prefix: prefix})
	return mapErr(err)
}

func (c *Client) ListByPrefix(ctx context.Context, prefix string) ([]*mcache.Item, error) {
	resp, err := c.inner.ListByPrefix(ctx, &pb.ListByPrefixRequest{Prefix: prefix})
	if err != nil {
		return nil, mapErr(err)
	}
	items := make([]*mcache.Item, 0, len(resp.Items))
	for _, r := range resp.Items {
		items = append(items, fromGetResponse(r))
	}
	return items, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

// ---- helpers ----

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch st.Code() {
	case codes.NotFound:
		return mcache.ErrNotFound
	case codes.AlreadyExists:
		return mcache.ErrAlreadyExists
	default:
		return err
	}
}

func fromGetResponse(r *pb.GetResponse) *mcache.Item {
	item := &mcache.Item{
		Prefix:    r.Prefix,
		CreatedAt: time.Unix(r.CreatedAt, 0),
		UpdatedAt: time.Unix(r.UpdatedAt, 0),
	}
	if r.ExpireTime > 0 {
		item.ExpireTime = time.Unix(r.ExpireTime, 0)
	}
	// unmarshal data back to interface{}
	var d interface{}
	if err := json.Unmarshal(r.Data, &d); err == nil {
		item.Data = d
	} else {
		item.Data = string(r.Data)
	}
	return item
}
