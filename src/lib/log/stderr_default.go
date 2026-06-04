//go:build !(windows && windowsgui)

package log

import "os"

// Stderr is the real os.Stderr for console-subsystem builds.
// On non-Windows platforms and Windows console builds, writes succeed normally.
var Stderr = os.Stderr
