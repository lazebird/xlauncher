package main

import (
	_ "embed"
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"

	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/app/internal/jsoncfg"
	"codeup.aliyun.com/60e7f4fa52743a5162b61dd9/lazebird/xlauncher/src/lib"
)

//go:embed default-config.json
var defaultConfig []byte

func main() {
	configPath := flag.String("config", "config.json", "path to json config file")
	headless := flag.Bool("headless", false, "run without gui")
	flag.Parse()

	logDir := "data"
	_ = os.MkdirAll(logDir, 0755)

	logFile, _ := os.OpenFile(filepath.Join(logDir, "xlauncher.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	var logWriter io.Writer = os.Stderr
	if logFile != nil {
		logWriter = io.MultiWriter(os.Stderr, logFile)
		defer logFile.Close()
	}
	logger := log.New(logWriter, "[xlauncher] ", log.LstdFlags)

	explicitConfig := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			explicitConfig = true
		}
	})

	if !explicitConfig {
		if _, err := os.Stat(*configPath); os.IsNotExist(err) {
			logger.Printf("config not found at %q, generating default...", *configPath)
			if err := os.WriteFile(*configPath, defaultConfig, 0644); err != nil {
				logger.Fatalf("failed to write default config %q: %v", *configPath, err)
			}
			logger.Printf("default config written to %q", *configPath)
			logger.Printf("edit it to suit your needs, then restart xlauncher")
		}
	}

	cfg, err := jsoncfg.Load(*configPath)
	if err != nil {
		logger.Fatalf("load config: %v", err)
	}

	if *headless {
		cfg.GUIMode = false
	}

	if err := xlauncher.Run(cfg); err != nil {
		logger.Fatalf("runtime error: %v", err)
	}
}
