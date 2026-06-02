package platform

import (
	"io"
	"os"
	"os/exec"
)

// ProcessHandle wraps an os.Process for cross-platform management.
type ProcessHandle struct {
	Cmd *exec.Cmd
}

// StartProcess starts a program with the given configuration.
// applyPlatformAttributes (defined per platform) sets up process group,
// job object, or window hiding attributes before starting.
// If stdWriter is non-nil, the process's stdout and stderr are piped to it;
// otherwise they inherit the parent's stdout/stderr.
func StartProcess(cmdPath string, args, env []string, workDir string, stdWriter io.Writer) (*ProcessHandle, error) {
	cmd := exec.Command(cmdPath, args...)
	if stdWriter != nil {
		cmd.Stdout = stdWriter
		cmd.Stderr = stdWriter
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}

	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	} else {
		cmd.Env = os.Environ()
	}

	if workDir != "" {
		cmd.Dir = workDir
	}

	applyPlatformAttributes(cmd)

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &ProcessHandle{Cmd: cmd}, nil
}
