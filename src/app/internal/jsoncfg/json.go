package jsoncfg

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/lazebird/xlauncher/src/lib/config"
)

func Load(path string) (config.LauncherConfig, error) {
	var cfg config.LauncherConfig

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}

	return cfg, nil
}
