package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	statusFile := flag.String("status-file", "", "path to the status JSON file")
	cmdDir := flag.String("cmd-dir", "", "directory for command files")
	flag.Parse()

	if *statusFile == "" || *cmdDir == "" {
		fmt.Fprintf(os.Stderr, "usage: xlauncher-gui --status-file <path> --cmd-dir <path>\n")
		os.Exit(1)
	}

	g := newGUI(*statusFile, *cmdDir)
	g.Run()
}
