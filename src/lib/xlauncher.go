package xlauncher

import (
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/app"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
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
