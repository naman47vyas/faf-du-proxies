package loadgen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// FleetClient is an HTTP client tuned for many concurrent short-lived
// requests against a single fleet-manager target.
type FleetClient struct {
	baseURL string
	http    *http.Client
}

func NewFleetClient(baseURL string, timeout time.Duration) *FleetClient {
	transport := &http.Transport{
		MaxIdleConns:        2000,
		MaxIdleConnsPerHost: 2000,
		IdleConnTimeout:     90 * time.Second,
	}
	return &FleetClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: timeout, Transport: transport},
	}
}

func (c *FleetClient) Register(ctx context.Context, id, endpoint string, labels map[string]string) (int, time.Duration, error) {
	body, err := json.Marshal(map[string]any{"id": id, "endpoint": endpoint, "labels": labels})
	if err != nil {
		return 0, 0, err
	}
	return c.do(ctx, http.MethodPost, "/collectors", bytes.NewReader(body))
}

func (c *FleetClient) Heartbeat(ctx context.Context, id string) (int, time.Duration, error) {
	return c.do(ctx, http.MethodPost, "/collectors/"+url.PathEscape(id)+"/heartbeat", nil)
}

func (c *FleetClient) List(ctx context.Context) (int, time.Duration, error) {
	return c.do(ctx, http.MethodGet, "/collectors", nil)
}

func (c *FleetClient) Get(ctx context.Context, id string) (int, time.Duration, error) {
	return c.do(ctx, http.MethodGet, "/collectors/"+url.PathEscape(id), nil)
}

func (c *FleetClient) Deregister(ctx context.Context, id string) (int, time.Duration, error) {
	return c.do(ctx, http.MethodDelete, "/collectors/"+url.PathEscape(id), nil)
}

func (c *FleetClient) do(ctx context.Context, method, path string, body io.Reader) (int, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return 0, 0, fmt.Errorf("building request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	start := time.Now()
	resp, err := c.http.Do(req)
	latency := time.Since(start)
	if err != nil {
		return 0, latency, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, latency, nil
}
