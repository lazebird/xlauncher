package process

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"time"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
)

// Fixed health check parameters.
const (
	healthPeriod = 500 * time.Millisecond
	healthRetry  = 10
)

// runHealthCheck probes a running process's health.
// If URL is empty, health check is skipped.
// If HealthCheckDef is set, its Period/Retry overrides are used.
func runHealthCheck(ctx context.Context, cfg config.ProgramDef, logWriter io.Writer) error {
	if cfg.URL == "" {
		return nil
	}

	period := healthPeriod
	retry := healthRetry
	if hc := cfg.HealthCheck; hc != nil {
		if hc.Period > 0 {
			period = hc.Period
		}
		if hc.Retry > 0 {
			retry = hc.Retry
		}
	}
	return probeLoop(ctx, cfg, logWriter, period, retry)
}

// probeLoop runs the TCP probe in a retry loop with the given period and retry count.
func probeLoop(ctx context.Context, cfg config.ProgramDef, logWriter io.Writer, period time.Duration, retry int) error {
	var lastProbeErr error
	for i := 0; i < retry; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		probeErr := probeTCP(cfg, period)
		if probeErr == nil {
			return nil
		}

		lastProbeErr = probeErr
		if logWriter != nil {
			fmt.Fprintf(logWriter, "health probe %d/%d failed: %v\n", i+1, retry, probeErr)
		}

		if i < retry-1 {
			timer := time.NewTimer(period)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return fmt.Errorf("health check failed for %s after %d retries: %w", cfg.ID, retry, lastProbeErr)
}

// addrFromURL extracts host:port from a URL.
// If the URL has no explicit port, the scheme's default port is used (http→80, https→443).
func addrFromURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse url: %w", err)
	}
	host := u.Hostname()

	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		default:
			return "", fmt.Errorf("no port in url %q", rawURL)
		}
	}
	return net.JoinHostPort(host, port), nil
}

func probeTCP(cfg config.ProgramDef, timeout time.Duration) error {
	addr, err := addrFromURL(cfg.URL)
	if err != nil {
		return fmt.Errorf("tcp probe: %w", err)
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return fmt.Errorf("tcp probe %s: %w", addr, err)
	}
	conn.Close()
	return nil
}
