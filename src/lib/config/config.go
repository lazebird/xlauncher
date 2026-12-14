// Package config defines the core types for xlauncher program configuration.
// It has zero external dependencies and is the only shared type contract
// that all other packages import.
package config

import (
	"fmt"
	"time"
)

// LauncherConfig is the top-level configuration for the launcher.
type LauncherConfig struct {
	// Programs is the list of programs to manage.
	Programs []ProgramDef `yaml:"programs" json:"programs"`

	// LogDir is the directory for program log files.
	// Defaults to "data" if empty.
	LogDir string `yaml:"log_dir" json:"log_dir"`

	// HomePageURL is the URL opened when the user clicks the home button in GUI mode.
	HomePageURL string `yaml:"homepage_url" json:"homepage_url"`

	// Detail is optional supplementary info shown in the GUI info area when non-empty.
	Detail string `yaml:"detail" json:"detail"`

	// Note is optional hint text shown on the last GUI row when non-empty.
	Note string `yaml:"note" json:"note"`

	// WindowTitle is the title of the GUI window.
	WindowTitle string `yaml:"window_title" json:"window_title"`

	// IconPath is the path to the window icon file (.png or .ico).
	IconPath string `yaml:"icon_path" json:"icon_path"`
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

	// HealthCheck overrides health check parameters (period/retry).
	// If nil, health check auto-enables when URL is set using package defaults.
	HealthCheck *HealthCheckDef `yaml:"health_check,omitempty" json:"health_check,omitempty"`

	// LogFile is the filename for this program's log (within LogDir).
	// Defaults to "{id}.log" if empty.
	LogFile string `yaml:"log_file,omitempty" json:"log_file,omitempty"`

	// URL is the program's access URL.
	// Used by the GUI Open button and as the health check probe target.
	// The host and port are extracted from this URL for TCP probing.
	URL string `yaml:"url,omitempty" json:"url,omitempty"`
}

// HealthCheckDef overrides health check parameters.
type HealthCheckDef struct {
	// Period overrides the interval between health check retries.
	// If 0, the package-level healthPeriod (500ms) is used.
	Period time.Duration `yaml:"period,omitempty" json:"period,omitempty"`

	// Retry overrides the default health check retry count.
	// If > 0, this value is used instead of the package-level healthRetry constant.
	// This allows per-program tuning (e.g., extending timeout for cold-start scenarios).
	Retry int `yaml:"retry,omitempty" json:"retry,omitempty"`
}

// ProcessStatus represents the runtime status of a managed program.
type ProcessStatus int

const (
	StatusStarting ProcessStatus = iota + 1
	StatusRunning
	StatusStopped
)

// Validate checks the configuration for required fields and logical errors.
func (c *LauncherConfig) Validate() error {
	if len(c.Programs) == 0 {
		return errAtLeastOneProgram()
	}
	ids := make(map[string]int)
	for i, p := range c.Programs {
		if p.ID == "" {
			return errMissingID(i)
		}
		if _, dup := ids[p.ID]; dup {
			return errDuplicateID(p.ID)
		}
		ids[p.ID] = i
		if p.Cmd == "" {
			return errMissingCmd(p.ID)
		}
		// HealthCheck overrides are optional; no further validation needed.
	}
	return nil
}

// Error helpers kept minimal — used only by Validate().
func errAtLeastOneProgram() error    { return fmt.Errorf("at least one program is required") }
func errMissingID(i int) error       { return fmt.Errorf("program[%d].id is required", i) }
func errDuplicateID(id string) error { return fmt.Errorf("duplicate program id: %s", id) }
func errMissingCmd(id string) error  { return fmt.Errorf("program %q: cmd is required", id) }
