package main

import (
	"embed"
	"os"
	"path/filepath"

	"github.com/lazebird/xlauncher/src/lib/config"
	"github.com/lazebird/xlauncher/src/lib"
)

//go:embed server/server
var serverBinary embed.FS

func extractBinary(name string) (string, error) {
	data, err := serverBinary.ReadFile(name)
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
	serverPath, err := extractBinary("server/server")
	if err != nil {
		panic(err)
	}

	cfg := config.LauncherConfig{
		Programs: []config.ProgramDef{
			{
				ID:  "go-api",
				Cmd: serverPath,
				Port:    4102,
				HealthCheck: &config.HealthCheckDef{
					Type: config.HealthCheckHTTP,
					URL:  "http://localhost:4102/health",
				},
			},
		},
		GUIMode:     true,
		WindowTitle: "xlauncher - Go Service",
		HomePageURL: "http://localhost:4102",
		LogDir:      "./data",
	}

	if err := xlauncher.Run(cfg); err != nil {
		panic(err)
	}
}
