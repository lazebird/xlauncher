package main

import (
	"embed"
	"os"
	"path/filepath"

	"github.com/lazebird/xlauncher/src/lib/config"
	"github.com/lazebird/xlauncher/src/lib"
)

//go:embed backend/backend web/web
var serverBinaries embed.FS

func extractBinary(name string) (string, error) {
	data, err := serverBinaries.ReadFile(name)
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
	backendPath, err := extractBinary("backend/backend")
	if err != nil {
		panic(err)
	}
	frontendPath, err := extractBinary("web/web")
	if err != nil {
		panic(err)
	}

	cfg := config.LauncherConfig{
		GUIMode:     true,
		WindowTitle: "xlauncher - Multi App",
		Programs: []config.ProgramDef{
			{
				ID:  "backend",
				Cmd: backendPath,
				Port: 4103,
				HealthCheck: &config.HealthCheckDef{
					Type: config.HealthCheckHTTP,
					URL:  "http://localhost:4103/health",
				},
			},
			{
				ID:  "frontend",
				Cmd: frontendPath,
				Port:      4104,
				HealthCheck: &config.HealthCheckDef{
					Type: config.HealthCheckHTTP,
					URL:  "http://localhost:4104/",
				},
			},
		},
		HomePageURL: "http://localhost:4104",
		LogDir:      "./data",
	}

	if err := xlauncher.Run(cfg); err != nil {
		panic(err)
	}
}
