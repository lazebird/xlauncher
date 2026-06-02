package main

import (
	"embed"
	"os"
	"path/filepath"

	"github.com/lazebird/xlauncher/src/lib/config"
	"github.com/lazebird/xlauncher/src/lib"
)

//go:embed node-bin/node server/index.js
var embedded embed.FS

func extractFile(name string) (string, error) {
	data, err := embedded.ReadFile(name)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(os.TempDir(), "xlauncher-examples")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, filepath.Base(name))
	if err := os.WriteFile(path, data, 0755); err != nil {
		return "", err
	}
	return path, nil
}

func main() {
	nodePath, err := extractFile("node-bin/node")
	if err != nil {
		panic(err)
	}
	jsPath, err := extractFile("server/index.js")
	if err != nil {
		panic(err)
	}

	cfg := config.LauncherConfig{
		Programs: []config.ProgramDef{
			{
				ID:  "node-api",
				Cmd: nodePath,
				Args: []string{
					jsPath,
				},
				Port: 4101,
				HealthCheck: &config.HealthCheckDef{
					Type: config.HealthCheckHTTP,
					URL:  "http://localhost:4101/health",
				},
			},
		},
		GUIMode:     true,
		WindowTitle: "xlauncher - Node Service",
		HomePageURL: "http://localhost:4101",
		LogDir:      "./data",
	}

	if err := xlauncher.Run(cfg); err != nil {
		panic(err)
	}
}
