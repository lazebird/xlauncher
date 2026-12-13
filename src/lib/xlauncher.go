package xlauncher

import (
	"github.com/lazebird/xlauncher/src/lib/app"
	"github.com/lazebird/xlauncher/src/lib/config"
)

// Run validates the config and starts all programs with the GUI.
func Run(cfg config.LauncherConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	return app.New(cfg).Run()
}
