package platform

import (
	"fmt"
	"os/exec"
	"runtime"
)

// OpenURL opens a URL in the default browser.
func OpenURL(url string) error {
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("cmd", "/c", "start", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	default:
		err = exec.Command("xdg-open", url).Start()
	}
	if err != nil {
		return fmt.Errorf("open url %s: %w", url, err)
	}
	return nil
}

// OpenDir opens a directory in the file manager.
func OpenDir(dir string) error {
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("explorer", dir).Start()
	case "darwin":
		err = exec.Command("open", dir).Start()
	default:
		err = exec.Command("xdg-open", dir).Start()
	}
	if err != nil {
		return fmt.Errorf("open dir %s: %w", dir, err)
	}
	return nil
}
