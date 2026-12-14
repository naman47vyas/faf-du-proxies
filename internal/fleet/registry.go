package fleet

import (
	"errors"
	"sync"
	"time"
)

// ErrNotFound is returned when a collector ID is not present in the registry.
var ErrNotFound = errors.New("collector not found")

// HeartbeatTimeout is how long a collector can go without a heartbeat before
// it's considered unhealthy.
const HeartbeatTimeout = 15 * time.Second

// Registry is a concurrency-safe, in-memory store of known collectors.
type Registry struct {
	mu         sync.RWMutex
	collectors map[string]*Collector
	now        func() time.Time
}

func NewRegistry() *Registry {
	return &Registry{
		collectors: make(map[string]*Collector),
		now:        time.Now,
	}
}

// Register adds a new collector or overwrites an existing one with the same ID.
func (r *Registry) Register(id, endpoint string, labels map[string]string) *Collector {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	c := &Collector{
		ID:            id,
		Endpoint:      endpoint,
		Labels:        labels,
		RegisteredAt:  now,
		LastHeartbeat: now,
	}
	r.collectors[id] = c
	return c
}

// Heartbeat marks the collector as checked-in at the current time.
func (r *Registry) Heartbeat(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	c, ok := r.collectors[id]
	if !ok {
		return ErrNotFound
	}
	c.LastHeartbeat = r.now()
	return nil
}

// Get returns a single collector's view, including derived status.
func (r *Registry) Get(id string) (View, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	c, ok := r.collectors[id]
	if !ok {
		return View{}, ErrNotFound
	}
	return r.view(c), nil
}

// List returns every collector's view, including derived status.
func (r *Registry) List() []View {
	r.mu.RLock()
	defer r.mu.RUnlock()

	views := make([]View, 0, len(r.collectors))
	for _, c := range r.collectors {
		views = append(views, r.view(c))
	}
	return views
}

// Deregister removes a collector from the fleet.
func (r *Registry) Deregister(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.collectors[id]; !ok {
		return ErrNotFound
	}
	delete(r.collectors, id)
	return nil
}

func (r *Registry) view(c *Collector) View {
	status := StatusHealthy
	if r.now().Sub(c.LastHeartbeat) > HeartbeatTimeout {
		status = StatusUnhealthy
	}
	return View{Collector: *c, Status: status}
}
