package process

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
)

// Fixed health check parameters.
const (
	healthDelay  = 500 * time.Millisecond
	healthPeriod = 500 * time.Millisecond
	healthRetry  = 10
	healthTimeout = 2 * time.Second
)

// runHealthCheck probes a running process's health according to its HealthCheckDef.
// Returns nil if healthy or no health check configured.
func runHealthCheck(ctx context.Context, cfg config.ProgramDef, logWriter io.Writer) error {
	hc := cfg.HealthCheck
	if hc == nil || hc.Type == config.HealthCheckNone {
		return nil
	}

	timer := time.NewTimer(healthDelay)
	select {
	case <-ctx.Done():
		timer.Stop()
		return ctx.Err()
	case <-timer.C:
	}
	timer.Stop()

	var lastProbeErr error
	for i := 0; i < healthRetry; i++ {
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
			fmt.Fprintf(logWriter, "health probe %d/%d failed: %v\n", i+1, healthRetry, probeErr)
		}

		if i < healthRetry-1 {
			timer.Reset(healthPeriod)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}

	return fmt.Errorf("health check failed for %s after %d retries: %w", cfg.ID, healthRetry, lastProbeErr)
}

func probeTCP(cfg config.ProgramDef, hc *config.HealthCheckDef) error {
	port := hc.Port
	if port == 0 {
		port = cfg.Port
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp", addr, healthTimeout)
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
	client := &http.Client{Timeout: healthTimeout}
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
