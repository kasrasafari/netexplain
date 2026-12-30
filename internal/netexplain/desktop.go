package netexplain

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
)

func desktopRequested(args []string, terminal bool, platform string) bool {
	return slices.Equal(args, []string{"desktop"}) || (len(args) == 0 && terminal && platform == "windows")
}

// Only a generated local session URL is passed to the OS launcher, as one
// argument (never evaluated as a shell command). No browser is bundled.
func browserCommand(platform, systemRoot, link string) (string, []string, error) {
	switch platform {
	case "windows":
		if !filepath.IsAbs(systemRoot) {
			return "", nil, errors.New("system directory for Windows unavailable")
		}
		return filepath.Join(systemRoot, "System32", "rundll32.exe"), []string{"url.dll,FileProtocolHandler", link}, nil
	case "darwin":
		return "/usr/bin/open", []string{link}, nil
	case "linux":
		return "/usr/bin/xdg-open", []string{link}, nil
	default:
		return "", nil, errors.New("automatic browser launch unavailable")
	}
}

func openBrowser(link string) error {
	path, args, err := browserCommand(runtime.GOOS, os.Getenv("SystemRoot"), link)
	if err != nil {
		return err
	}
	// #nosec G204 -- fixed OS executable, generated loopback URL, no shell or user input.
	cmd := exec.Command(path, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
