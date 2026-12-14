package loadgen

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Generator drives simulated fleet traffic against a target server:
// N virtual collectors that register once and heartbeat on a jittered
// interval (occasionally churning - deregister + re-register), plus a
// pool of readers polling the list/get endpoints at a fixed rate.
type Generator struct {
	cfg    Config
	client *FleetClient
	stats  *Stats
}

func New(cfg Config) *Generator {
	return &Generator{
		cfg:    cfg,
		client: NewFleetClient(cfg.Target, cfg.RequestTimeout),
		stats:  NewStats(),
	}
}

func (g *Generator) Stats() *Stats { return g.stats }

// Run blocks until cfg.Duration elapses or ctx is cancelled, whichever
// comes first. If reportFn is non-nil, it's called with a live snapshot
// every cfg.ReportInterval.
func (g *Generator) Run(ctx context.Context, reportFn func(elapsed time.Duration, snaps []OpSnapshot)) error {
	runCtx, cancel := context.WithTimeout(ctx, g.cfg.Duration)
	defer cancel()

	var wg sync.WaitGroup

	if reportFn != nil && g.cfg.ReportInterval > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g.reportLoop(runCtx, reportFn)
		}()
	}

	rampStep := time.Duration(0)
	if g.cfg.Collectors > 0 && g.cfg.RampUp > 0 {
		rampStep = g.cfg.RampUp / time.Duration(g.cfg.Collectors)
	}

	for i := 0; i < g.cfg.Collectors; i++ {
		delay := time.Duration(i) * rampStep
		wg.Add(1)
		go func(idx int, startDelay time.Duration) {
			defer wg.Done()
			select {
			case <-time.After(startDelay):
			case <-runCtx.Done():
				return
			}
			g.runCollector(runCtx, idx)
		}(i, delay)
	}

	if g.cfg.Readers > 0 && g.cfg.ReaderRPS > 0 {
		limiter := rate.NewLimiter(rate.Limit(g.cfg.ReaderRPS), max(1, int(g.cfg.ReaderRPS)))
		for i := 0; i < g.cfg.Readers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				g.runReader(runCtx, idx, limiter)
			}(i)
		}
	}

	wg.Wait()
	return nil
}

func (g *Generator) collectorID(idx int) string {
	return fmt.Sprintf("%scollector-%d", g.cfg.LabelPrefix, idx)
}

func (g *Generator) runCollector(ctx context.Context, idx int) {
	rng := rand.New(rand.NewSource(g.cfg.Seed + int64(idx) + 1))
	id := g.collectorID(idx)
	endpoint := fmt.Sprintf("10.%d.%d.%d:4317", (idx>>16)&0xff, (idx>>8)&0xff, idx&0xff)
	labels := map[string]string{"zone": fmt.Sprintf("zone-%d", idx%4)}

	status, lat, err := g.client.Register(ctx, id, endpoint, labels)
	g.stats.Record("register", lat, status, err)

	for {
		wait := jittered(g.cfg.HeartbeatInterval, g.cfg.Jitter, rng)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}

		if g.cfg.ChurnRate > 0 && rng.Float64() < g.cfg.ChurnRate {
			status, lat, err := g.client.Deregister(ctx, id)
			g.stats.Record("deregister", lat, status, err)

			status, lat, err = g.client.Register(ctx, id, endpoint, labels)
			g.stats.Record("register", lat, status, err)
			continue
		}

		status, lat, err := g.client.Heartbeat(ctx, id)
		g.stats.Record("heartbeat", lat, status, err)
	}
}

func (g *Generator) runReader(ctx context.Context, idx int, limiter *rate.Limiter) {
	rng := rand.New(rand.NewSource(g.cfg.Seed - int64(idx) - 1))
	for {
		if err := limiter.Wait(ctx); err != nil {
			return // ctx cancelled
		}

		if g.cfg.Collectors > 0 && rng.Float64() < g.cfg.ReadSingleRatio {
			id := g.collectorID(rng.Intn(g.cfg.Collectors))
			status, lat, err := g.client.Get(ctx, id)
			g.stats.Record("get", lat, status, err)
			continue
		}

		status, lat, err := g.client.List(ctx)
		g.stats.Record("list", lat, status, err)
	}
}

func (g *Generator) reportLoop(ctx context.Context, reportFn func(time.Duration, []OpSnapshot)) {
	ticker := time.NewTicker(g.cfg.ReportInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			reportFn(g.stats.Elapsed(), g.stats.Snapshot())
		}
	}
}

// jittered returns base scaled by a random factor in [1-jitter, 1+jitter].
func jittered(base time.Duration, jitter float64, rng *rand.Rand) time.Duration {
	if jitter <= 0 {
		return base
	}
	factor := 1 + (rng.Float64()*2-1)*jitter
	d := time.Duration(float64(base) * factor)
	if d < 0 {
		d = 0
	}
	return d
}
