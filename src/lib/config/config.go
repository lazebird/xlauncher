// Package config defines the core types for xlauncher program configuration.
// It has zero external dependencies and is the only shared type contract
// that all other packages import.
package config

import (
	"time"
)

// LauncherConfig is the top-level configuration for the launcher.
type LauncherConfig struct {
	// Programs is the list of programs to manage.
	Programs []ProgramDef `yaml:"programs" json:"programs"`

	// LogDir is the directory for program log files.
	// Defaults to the launcher's working directory if empty.
	LogDir string `yaml:"log_dir" json:"log_dir"`

	// HomePageURL is the URL opened when the user clicks the home button in GUI mode.
	HomePageURL string `yaml:"homepage_url" json:"homepage_url"`

	// GUIMode enables the Fyne-based GUI if true.
	GUIMode bool `yaml:"gui_mode" json:"gui_mode"`

	// WindowTitle is the title of the GUI window (GUI mode only).
	WindowTitle string `yaml:"window_title" json:"window_title"`
}

// ProgramDef defines a single managed program.
type ProgramDef struct {
	// ID is a unique identifier for this program.
	ID string `yaml:"id" json:"id"`

	// Cmd is the executable path or command.
	Cmd string `yaml:"cmd" json:"cmd"`

	// Args are the command-line arguments.
	Args []string `yaml:"args,omitempty" json:"args,omitempty"`

	// Env is additional environment variables in "KEY=VALUE" format.
	Env []string `yaml:"env,omitempty" json:"env,omitempty"`

	// WorkDir is the working directory for the program.
	// Empty means inherit from parent.
	WorkDir string `yaml:"work_dir,omitempty" json:"work_dir,omitempty"`

	// DependsOn lists program IDs that must start before this one.
	DependsOn []string `yaml:"depends_on,omitempty" json:"depends_on,omitempty"`

	// HealthCheck defines how to verify the program is healthy.
	HealthCheck *HealthCheckDef `yaml:"health_check,omitempty" json:"health_check,omitempty"`

	// Restart defines the restart policy.
	Restart *RestartDef `yaml:"restart,omitempty" json:"restart,omitempty"`

	// LogFile is the filename for this program's log (within LogDir).
	// Defaults to "{id}.log" if empty.
	LogFile string `yaml:"log_file,omitempty" json:"log_file,omitempty"`

	// Port is the primary port the program listens on (for health checks).
	Port int `yaml:"port,omitempty" json:"port,omitempty"`
}

// HealthCheckDef defines health check parameters.
type HealthCheckDef struct {
	Type   HealthCheckType `yaml:"type" json:"type"`
	URL    string          `yaml:"url,omitempty" json:"url,omitempty"`
	Port   int             `yaml:"port,omitempty" json:"port,omitempty"`
	Delay  Duration        `yaml:"delay" json:"delay"`
	Period Duration        `yaml:"period" json:"period"`
	Retry  int             `yaml:"retry" json:"retry"`
}

// HealthCheckType enumerates health check strategies.
type HealthCheckType string

const (
	HealthCheckNone HealthCheckType = "none"
	HealthCheckTCP  HealthCheckType = "tcp"
	HealthCheckHTTP HealthCheckType = "http"
)

// RestartDef defines restart policy.
type RestartDef struct {
	Mode   RestartMode `yaml:"mode" json:"mode"`
	Delay  Duration    `yaml:"delay" json:"delay"`
	MaxRetry int       `yaml:"max_retry" json:"max_retry"`
}

// RestartMode enumerates restart strategies.
type RestartMode string

const (
	RestartAlways RestartMode = "always"
	RestartOnFail RestartMode = "on_fail"
	RestartNever  RestartMode = "never"
)

// ProcessStatus represents the runtime status of a managed program.
type ProcessStatus int

const (
	StatusUnknown   ProcessStatus = iota
	StatusStarting
	StatusRunning
	StatusStopped
	StatusError
	StatusRestarting
)

// Duration is a wrapper around time.Duration that supports YAML/JSON parsing.
type Duration struct {
	time.Duration
}

// StatusChangeEvent is emitted when a program's status changes.
type StatusChangeEvent struct {
	ProgramID string
	From, To  ProcessStatus
	Err       error
}
