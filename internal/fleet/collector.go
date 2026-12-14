package fleet

import "time"

// Status is the derived health of a collector based on how recently it checked in.
type Status string

const (
	StatusHealthy   Status = "healthy"
	StatusUnhealthy Status = "unhealthy"
)

// Collector is a single OTel collector instance known to the fleet.
type Collector struct {
	ID            string            `json:"id"`
	Endpoint      string            `json:"endpoint"`
	Labels        map[string]string `json:"labels,omitempty"`
	RegisteredAt  time.Time         `json:"registered_at"`
	LastHeartbeat time.Time         `json:"last_heartbeat"`
}

// View is the JSON-facing snapshot of a Collector, including derived status.
type View struct {
	Collector
	Status Status `json:"status"`
}
