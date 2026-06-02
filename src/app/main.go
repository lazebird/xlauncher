package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/lazebird/xlauncher/src/app/internal/yamlcfg"
	"github.com/lazebird/xlauncher/src/lib"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to yaml config file")
	headless := flag.Bool("headless", false, "run without gui")
	flag.Parse()

	cfg, err := yamlcfg.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: load config: %v\n", err)
		os.Exit(1)
	}

	if *headless {
		cfg.GUIMode = false
	}

	if err := xlauncher.Run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
