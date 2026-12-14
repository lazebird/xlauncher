//go:build windows

package log

import "io"

// Stderr is io.Discard on Windows.
//
// xlauncher is always built as a GUI-subsystem binary on Windows
// (-H windowsgui in the build scripts). A GUI process has no console, so
// os.Stderr carries an invalid OS handle: every Write returns an error.
// Because io.MultiWriter short-circuits on the first error, including
// os.Stderr in the launcher's log chain would silently drop every
// subsequent write, leaving xlauncher.log and the per-program log files
// empty. Replacing stderr with io.Discard at compile time keeps the chain
// flowing without hiding real errors elsewhere.
//
// Using the plain `windows` build constraint (rather than an ad-hoc
// `windowsgui` tag) means any ordinary `go build ./src/app`, `go run`,
// IDE build, or `go install` on Windows gets the right behavior — the
// caller does not need to pass `-tags=...` manually.
//
// Child-process output is NOT affected by this variable: managed programs
// have their stdout/stderr piped into the per-program logger via
// exec.Cmd.Stdout/Stderr (see src/lib/platform/exec.go), so their logs
// flow into the log files whether or not the launcher itself has stderr.
var Stderr io.Writer = io.Discard
