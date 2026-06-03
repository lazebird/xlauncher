package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib/config"
)

//go:embed server/index.js
var jsData []byte

func extractNode() (string, error) {
	r, err := gzip.NewReader(bytes.NewReader(nodeBinaryData))
	if err != nil {
		return "", err
	}
	defer r.Close()

	dir := filepath.Join(os.TempDir(), "xlauncher-examples")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	binName := "node"
	if runtime.GOOS == "windows" {
		binName = "node.exe"
	}
	path := filepath.Join(dir, binName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return "", err
	}
	return path, nil
}

func extractJS() (string, error) {
	dir := filepath.Join(os.TempDir(), "xlauncher-examples")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "index.js")
	if err := os.WriteFile(path, jsData, 0644); err != nil {
		return "", err
	}
	return path, nil
}

func main() {
	nodePath, err := extractNode()
	if err != nil {
		panic(err)
	}
	jsPath, err := extractJS()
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
