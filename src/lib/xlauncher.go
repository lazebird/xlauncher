package xlauncher

import (
	"github.com/lazebird/xlauncher/src/lib/app"
	"github.com/lazebird/xlauncher/src/lib/config"
)

// Run validates the config and starts all programs with GUI mode.
func Run(cfg config.LauncherConfig) error {
	a, err := app.New(cfg)
	if err != nil {
		return err
	}
	return a.Run()
}

// RunHeadless validates the config and starts all programs without a GUI.
func RunHeadless(cfg config.LauncherConfig) error {
	a, err := app.New(cfg)
	if err != nil {
		return err
	}
	return a.RunHeadless()
}
