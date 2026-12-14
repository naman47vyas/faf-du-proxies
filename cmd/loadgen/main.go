package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/naman47vyas/faf-du-proxies/internal/loadgen"
)

func main() {
	defaults := loadgen.DefaultConfig()

	var (
		configPath = flag.String("config", "", "path to a JSON config file (flags below override its fields)")
		target     = flag.String("target", defaults.Target, "base URL of the fleet manager")
		collectors = flag.Int("collectors", defaults.Collectors, "number of virtual collectors to simulate")
		duration   = flag.Duration("duration", defaults.Duration, "total run duration")
		rampUp     = flag.Duration("ramp-up", defaults.RampUp, "spread initial registrations over this window")
		hbInterval = flag.Duration("heartbeat-interval", defaults.HeartbeatInterval, "per-collector heartbeat interval")
		jitter     = flag.Float64("jitter", defaults.Jitter, "heartbeat interval jitter, fraction in [0,1]")
		churnRate  = flag.Float64("churn-rate", defaults.ChurnRate, "probability per tick a collector deregisters+re-registers instead of heartbeating")
		readers    = flag.Int("readers", defaults.Readers, "number of concurrent reader goroutines")
		readerRPS  = flag.Float64("reader-rps", defaults.ReaderRPS, "total read requests/sec across all readers")
		readSingle = flag.Float64("read-single-ratio", defaults.ReadSingleRatio, "fraction of reads that are GET /collectors/{id} vs GET /collectors")
		timeout    = flag.Duration("timeout", defaults.RequestTimeout, "per-request timeout")
		reportInt  = flag.Duration("report-interval", defaults.ReportInterval, "live stats print interval (0 disables)")
		seed       = flag.Int64("seed", defaults.Seed, "RNG seed, for reproducible runs")
		prefix     = flag.String("label-prefix", defaults.LabelPrefix, "prefix for synthetic collector IDs (use distinct prefixes per VM to avoid collisions)")
		outPath    = flag.String("out", "", "optional path to write the final report as JSON")
	)
	flag.Parse()

	cfg := defaults
	if *configPath != "" {
		merged, err := loadgen.MergeConfigFile(cfg, *configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		cfg = merged
	}

	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })

	if set["target"] {
		cfg.Target = *target
	}
	if set["collectors"] {
		cfg.Collectors = *collectors
	}
	if set["duration"] {
		cfg.Duration = *duration
	}
	if set["ramp-up"] {
		cfg.RampUp = *rampUp
	}
	if set["heartbeat-interval"] {
		cfg.HeartbeatInterval = *hbInterval
	}
	if set["jitter"] {
		cfg.Jitter = *jitter
	}
	if set["churn-rate"] {
		cfg.ChurnRate = *churnRate
	}
	if set["readers"] {
		cfg.Readers = *readers
	}
	if set["reader-rps"] {
		cfg.ReaderRPS = *readerRPS
	}
	if set["read-single-ratio"] {
		cfg.ReadSingleRatio = *readSingle
	}
	if set["timeout"] {
		cfg.RequestTimeout = *timeout
	}
	if set["report-interval"] {
		cfg.ReportInterval = *reportInt
	}
	if set["seed"] {
		cfg.Seed = *seed
	}
	if set["label-prefix"] {
		cfg.LabelPrefix = *prefix
	}

	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, "invalid config:", err)
		os.Exit(1)
	}

	fmt.Printf("target=%s collectors=%d duration=%s heartbeat=%s(±%.0f%%) churn=%.0f%% readers=%d@%.1frps seed=%d\n",
		cfg.Target, cfg.Collectors, cfg.Duration, cfg.HeartbeatInterval, cfg.Jitter*100, cfg.ChurnRate*100, cfg.Readers, cfg.ReaderRPS, cfg.Seed)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gen := loadgen.New(cfg)
	err := gen.Run(ctx, func(elapsed time.Duration, snaps []loadgen.OpSnapshot) {
		loadgen.PrintReport(os.Stdout, "live", elapsed, snaps)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	finalSnaps := gen.Stats().Snapshot()
	loadgen.PrintReport(os.Stdout, "final", gen.Stats().Elapsed(), finalSnaps)

	if *outPath != "" {
		if err := writeJSONReport(*outPath, cfg, gen.Stats().Elapsed(), finalSnaps); err != nil {
			fmt.Fprintln(os.Stderr, "error writing report:", err)
			os.Exit(1)
		}
	}
}

func writeJSONReport(path string, cfg loadgen.Config, elapsed time.Duration, snaps []loadgen.OpSnapshot) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"target":     cfg.Target,
		"collectors": cfg.Collectors,
		"elapsed_ms": elapsed.Milliseconds(),
		"seed":       cfg.Seed,
		"operations": snaps,
	})
}
