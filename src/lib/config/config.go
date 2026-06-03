// Package config defines the core types for xlauncher program configuration.
// It has zero external dependencies and is the only shared type contract
// that all other packages import.
package config

import "fmt"

// LauncherConfig is the top-level configuration for the launcher.
type LauncherConfig struct {
	// Programs is the list of programs to manage.
	Programs []ProgramDef `yaml:"programs" json:"programs"`

	// LogDir is the directory for program log files.
	// Defaults to "data" if empty.
	LogDir string `yaml:"log_dir" json:"log_dir"`

	// HomePageURL is the URL opened when the user clicks the home button in GUI mode.
	HomePageURL string `yaml:"homepage_url" json:"homepage_url"`

	// GUIMode enables the Fyne-based GUI if true.
	GUIMode bool `yaml:"gui_mode" json:"gui_mode"`

	// GUIBinaryPath is an optional explicit path to the xlauncher-gui binary.
	// If set, it is used directly instead of searching next to the executable or PATH.
	GUIBinaryPath string `yaml:"gui_binary_path,omitempty" json:"gui_binary_path,omitempty"`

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

	// HealthCheck defines how to verify the program is healthy.
	HealthCheck *HealthCheckDef `yaml:"health_check,omitempty" json:"health_check,omitempty"`

	// LogFile is the filename for this program's log (within LogDir).
	// Defaults to "{id}.log" if empty.
	LogFile string `yaml:"log_file,omitempty" json:"log_file,omitempty"`

	// Port is the primary port the program listens on (for health checks).
	Port int `yaml:"port,omitempty" json:"port,omitempty"`
}

// HealthCheckDef defines health check parameters.
type HealthCheckDef struct {
	Type HealthCheckType `yaml:"type" json:"type"`
	URL  string          `yaml:"url,omitempty" json:"url,omitempty"`
	Port int             `yaml:"port,omitempty" json:"port,omitempty"`
}

// HealthCheckType enumerates health check strategies.
type HealthCheckType string

const (
	HealthCheckNone HealthCheckType = "none"
	HealthCheckTCP  HealthCheckType = "tcp"
	HealthCheckHTTP HealthCheckType = "http"
)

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
		if p.HealthCheck != nil {
			switch p.HealthCheck.Type {
			case HealthCheckTCP, HealthCheckHTTP, HealthCheckNone:
			default:
				return errInvalidHealthCheckType(p.ID, p.HealthCheck.Type)
			}
			if p.HealthCheck.Type == HealthCheckHTTP && p.HealthCheck.URL == "" {
				return errHealthCheckURL(p.ID)
			}
			if p.HealthCheck.Type == HealthCheckTCP && p.HealthCheck.Port == 0 && p.Port == 0 {
				return errHealthCheckPort(p.ID)
			}
		}
	}
	return nil
}

// Error helpers kept minimal — used only by Validate().
func errAtLeastOneProgram() error       { return fmt.Errorf("at least one program is required") }
func errMissingID(i int) error           { return fmt.Errorf("program[%d].id is required", i) }
func errDuplicateID(id string) error     { return fmt.Errorf("duplicate program id: %s", id) }
func errMissingCmd(id string) error      { return fmt.Errorf("program %q: cmd is required", id) }
func errInvalidHealthCheckType(id string, t HealthCheckType) error {
	return fmt.Errorf("program %q: invalid health check type %q", id, t)
}
func errHealthCheckURL(id string) error  { return fmt.Errorf("program %q: http health check requires url", id) }
func errHealthCheckPort(id string) error { return fmt.Errorf("program %q: tcp health check requires port", id) }
