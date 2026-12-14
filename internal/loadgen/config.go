package loadgen

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Config controls every dial on the load generator.
type Config struct {
	Target            string        `json:"target"`
	Collectors        int           `json:"collectors"`
	Duration          time.Duration `json:"-"`
	RampUp            time.Duration `json:"-"`
	HeartbeatInterval time.Duration `json:"-"`
	Jitter            float64       `json:"jitter"`
	ChurnRate         float64       `json:"churn_rate"`
	Readers           int           `json:"readers"`
	ReaderRPS         float64       `json:"reader_rps"`
	ReadSingleRatio   float64       `json:"read_single_ratio"`
	RequestTimeout    time.Duration `json:"-"`
	ReportInterval    time.Duration `json:"-"`
	Seed              int64         `json:"seed"`
	LabelPrefix       string        `json:"label_prefix"`
}

// DefaultConfig returns a sane, moderate-load starting point.
func DefaultConfig() Config {
	return Config{
		Target:            "http://localhost:8080",
		Collectors:        50,
		Duration:          30 * time.Second,
		RampUp:            5 * time.Second,
		HeartbeatInterval: 5 * time.Second,
		Jitter:            0.2,
		ChurnRate:         0,
		Readers:           2,
		ReaderRPS:         5,
		ReadSingleRatio:   0.5,
		RequestTimeout:    5 * time.Second,
		ReportInterval:    5 * time.Second,
		Seed:              time.Now().UnixNano(),
		LabelPrefix:       "",
	}
}

func (c Config) Validate() error {
	if c.Target == "" {
		return fmt.Errorf("target must not be empty")
	}
	if c.Collectors < 0 {
		return fmt.Errorf("collectors must be >= 0")
	}
	if c.Readers < 0 {
		return fmt.Errorf("readers must be >= 0")
	}
	if c.ReaderRPS < 0 {
		return fmt.Errorf("reader-rps must be >= 0")
	}
	if c.Jitter < 0 || c.Jitter > 1 {
		return fmt.Errorf("jitter must be within [0,1]")
	}
	if c.ChurnRate < 0 || c.ChurnRate > 1 {
		return fmt.Errorf("churn-rate must be within [0,1]")
	}
	if c.ReadSingleRatio < 0 || c.ReadSingleRatio > 1 {
		return fmt.Errorf("read-single-ratio must be within [0,1]")
	}
	if c.Duration <= 0 {
		return fmt.Errorf("duration must be > 0")
	}
	return nil
}

// fileConfig mirrors Config but with string durations and pointer fields so
// we can tell "set in file" apart from "zero value", and merge file < flags.
type fileConfig struct {
	Target            *string  `json:"target"`
	Collectors        *int     `json:"collectors"`
	Duration          *string  `json:"duration"`
	RampUp            *string  `json:"ramp_up"`
	HeartbeatInterval *string  `json:"heartbeat_interval"`
	Jitter            *float64 `json:"jitter"`
	ChurnRate         *float64 `json:"churn_rate"`
	Readers           *int     `json:"readers"`
	ReaderRPS         *float64 `json:"reader_rps"`
	ReadSingleRatio   *float64 `json:"read_single_ratio"`
	RequestTimeout    *string  `json:"request_timeout"`
	ReportInterval    *string  `json:"report_interval"`
	Seed              *int64   `json:"seed"`
	LabelPrefix       *string  `json:"label_prefix"`
}

// MergeConfigFile reads a JSON config file and overlays any fields it sets
// onto base, returning the merged result. Fields absent from the file are
// left untouched.
func MergeConfigFile(base Config, path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return base, fmt.Errorf("reading config file: %w", err)
	}

	var fc fileConfig
	if err := json.Unmarshal(data, &fc); err != nil {
		return base, fmt.Errorf("parsing config file: %w", err)
	}

	out := base
	if fc.Target != nil {
		out.Target = *fc.Target
	}
	if fc.Collectors != nil {
		out.Collectors = *fc.Collectors
	}
	if fc.Duration != nil {
		d, err := time.ParseDuration(*fc.Duration)
		if err != nil {
			return base, fmt.Errorf("parsing duration: %w", err)
		}
		out.Duration = d
	}
	if fc.RampUp != nil {
		d, err := time.ParseDuration(*fc.RampUp)
		if err != nil {
			return base, fmt.Errorf("parsing ramp_up: %w", err)
		}
		out.RampUp = d
	}
	if fc.HeartbeatInterval != nil {
		d, err := time.ParseDuration(*fc.HeartbeatInterval)
		if err != nil {
			return base, fmt.Errorf("parsing heartbeat_interval: %w", err)
		}
		out.HeartbeatInterval = d
	}
	if fc.Jitter != nil {
		out.Jitter = *fc.Jitter
	}
	if fc.ChurnRate != nil {
		out.ChurnRate = *fc.ChurnRate
	}
	if fc.Readers != nil {
		out.Readers = *fc.Readers
	}
	if fc.ReaderRPS != nil {
		out.ReaderRPS = *fc.ReaderRPS
	}
	if fc.ReadSingleRatio != nil {
		out.ReadSingleRatio = *fc.ReadSingleRatio
	}
	if fc.RequestTimeout != nil {
		d, err := time.ParseDuration(*fc.RequestTimeout)
		if err != nil {
			return base, fmt.Errorf("parsing request_timeout: %w", err)
		}
		out.RequestTimeout = d
	}
	if fc.ReportInterval != nil {
		d, err := time.ParseDuration(*fc.ReportInterval)
		if err != nil {
			return base, fmt.Errorf("parsing report_interval: %w", err)
		}
		out.ReportInterval = d
	}
	if fc.Seed != nil {
		out.Seed = *fc.Seed
	}
	if fc.LabelPrefix != nil {
		out.LabelPrefix = *fc.LabelPrefix
	}
	return out, nil
}
