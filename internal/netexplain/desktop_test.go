package netexplain

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesktopSelection(t *testing.T) {
	if !desktopRequested(nil, true, "windows") || !desktopRequested([]string{"desktop"}, false, "linux") || desktopRequested(nil, false, "windows") || desktopRequested(nil, true, "linux") || desktopRequested([]string{"menu"}, true, "windows") {
		t.Fatal("incorrect desktop dispatch")
	}
	for _, platform := range []string{"windows", "darwin", "linux"} {
		root := t.TempDir()
		path, args, err := browserCommand(platform, root, "http://127.0.0.1:1234/#abc")
		if err != nil || len(args) == 0 || !filepath.IsAbs(path) && platform == "windows" || args[len(args)-1] != "http://127.0.0.1:1234/#abc" {
			t.Fatal(platform, path, args, err)
		}
	}
	if _, _, err := browserCommand("windows", "relative", ""); err == nil {
		t.Fatal("relative system path")
	}
	if _, _, err := browserCommand("unknown", "", ""); err == nil {
		t.Fatal("unsupported platform")
	}
}

func TestDesktopLaunchFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	read, write := io.Pipe()
	defer func() { _ = read.Close() }()
	done := make(chan error, 1)
	go func() {
		err := serveDashboardWith(ctx, write, engine{}, func(link string) error {
			if !strings.HasPrefix(link, "http://127.0.0.1:") {
				return errors.New("invalid link")
			}
			cancel()
			return os.ErrNotExist
		})
		done <- errors.Join(err, write.Close())
	}()
	data, err := io.ReadAll(read)
	if err != nil || !strings.Contains(string(data), "Automatic browser launch failed") {
		t.Fatal("missing fallback message", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("launcher did not stop")
	}
}
