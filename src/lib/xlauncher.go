package xlauncher

import (
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/app"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
)

// Run validates the config and starts all programs with the GUI.
func Run(cfg config.LauncherConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	return app.New(cfg).Run()
}
