//go:build windows && windowsgui

package log

import "io"

// Stderr is io.Discard for Windows GUI-subsystem builds (-H windowsgui).
// A GUI process has no console, so the OS marks the stderr handle invalid;
// any write to os.Stderr returns an error and, inside io.MultiWriter,
// short-circuits the chain — subsequent writers (e.g. the log file) would
// never receive data. Replacing stderr with io.Discard keeps the chain
// flowing without silently swallowing real errors elsewhere.
var Stderr io.Writer = io.Discard
