//go:build !windows

package log

import "os"

// Stderr is the real os.Stderr for non-Windows platforms.
//
// Child-process output is NOT affected by this variable: managed programs
// have their stdout/stderr piped into the per-program logger via
// exec.Cmd.Stdout/Stderr (see src/lib/platform/exec.go), so their logs
// flow into the log files regardless of the launcher's own stderr.
var Stderr = os.Stderr
