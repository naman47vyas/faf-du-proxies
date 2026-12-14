package fleet

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned when a collector ID is not present in the store.
var ErrNotFound = errors.New("collector not found")

// HeartbeatTimeout is how long a collector can go without a heartbeat before
// it's considered unhealthy.
const HeartbeatTimeout = 15 * time.Second

// Store persists collectors and their heartbeats.
type Store interface {
	Register(ctx context.Context, id, endpoint string, labels map[string]string) (Collector, error)
	Heartbeat(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (View, error)
	List(ctx context.Context) ([]View, error)
	Deregister(ctx context.Context, id string) error
}
