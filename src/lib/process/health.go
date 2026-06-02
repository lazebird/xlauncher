package process

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/lazebird/xlauncher/src/lib/config"
)

// runHealthCheck probes a running process's health according to its HealthCheckDef.
// It returns nil if the health check passes or if no health check is configured.
// The ctx is used for cancellation during shutdown.
// If logWriter is non-nil, individual probe errors are logged as they occur.
func runHealthCheck(ctx context.Context, cfg config.ProgramDef, logWriter io.Writer) error {
	hc := cfg.HealthCheck
	if hc == nil || hc.Type == config.HealthCheckNone {
		return nil
	}

	delay := hc.Delay.Duration
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	period := hc.Period.Duration
	if period <= 0 {
		period = 500 * time.Millisecond
	}
	retries := hc.Retry
	if retries <= 0 {
		retries = 10
	}

	timer := time.NewTimer(delay)
	select {
	case <-ctx.Done():
		timer.Stop()
		return ctx.Err()
	case <-timer.C:
	}
	timer.Stop()

	var lastProbeErr error
	for i := 0; i < retries; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		var probeErr error
		switch hc.Type {
		case config.HealthCheckTCP:
			probeErr = probeTCP(cfg, hc)
		case config.HealthCheckHTTP:
			probeErr = probeHTTP(cfg, hc)
		default:
			return fmt.Errorf("unknown health check type: %s", hc.Type)
		}

		if probeErr == nil {
			return nil
		}

		lastProbeErr = probeErr
		if logWriter != nil {
			fmt.Fprintf(logWriter, "health probe %d/%d failed: %v\n", i+1, retries, probeErr)
		}

		if i < retries-1 {
			timer.Reset(period)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}

	return fmt.Errorf("health check failed for %s after %d retries: %w", cfg.ID, retries, lastProbeErr)
}

func probeTCP(cfg config.ProgramDef, hc *config.HealthCheckDef) error {
	port := hc.Port
	if port == 0 {
		port = cfg.Port
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return fmt.Errorf("tcp probe %s: %w", addr, err)
	}
	conn.Close()
	return nil
}

func probeHTTP(cfg config.ProgramDef, hc *config.HealthCheckDef) error {
	url := hc.URL
	if url == "" {
		port := hc.Port
		if port == 0 {
			port = cfg.Port
		}
		url = fmt.Sprintf("http://127.0.0.1:%d/", port)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("http probe %s: %w", url, err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return nil
	}
	return fmt.Errorf("http probe %s: status %d", url, resp.StatusCode)
}
