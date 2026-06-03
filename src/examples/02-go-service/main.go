package main

import (
	"embed"
	"os"
	"path/filepath"
	"runtime"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib"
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
	binName := filepath.Base(name)
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	path := filepath.Join(dir, binName)
	os.Remove(path) // 清除旧文件，避免 text file busy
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
