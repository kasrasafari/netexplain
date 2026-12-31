// Package netexplain implements the local network diagnostics application.
package netexplain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"runtime"
	"slices"
)

const version = "2.0.0"

const usage = `NetExplain — diagnose a single HTTP or HTTPS destination
  netexplain check TARGET [--ipv4 | --ipv6] [--timeout 5s]
                          [--verbose] [--no-color] [--json]
  netexplain menu | help | version

Double-click the Windows executable to open the local graphical dashboard.
Use netexplain menu for the terminal menu, or netexplain desktop on other systems.

Bare targets use HTTPS. Use brackets around IPv6 with a port.
Timeout applies per stage (1ms to 1m). Redirects are never followed.
Use only for authorized targets. Paths and queries are sent to the service.

` + diagnosticsUsage

// Main runs the interactive dashboard or command-line entry point.
func Main() {
	d := net.Dialer{}
	info, err := os.Stdout.Stat()
	_, noColor := os.LookupEnv("NO_COLOR")
	color := err == nil && info.Mode()&os.ModeCharDevice != 0 && !noColor && os.Getenv("TERM") != "dumb"
	e := engine{net.DefaultResolver.LookupNetIP, d.DialContext, nil}
	args := os.Args[1:]
	input, inputErr := os.Stdin.Stat()
	terminal := inputErr == nil && input.Mode()&os.ModeCharDevice != 0 && err == nil && info.Mode()&os.ModeCharDevice != 0
	if desktopRequested(args, terminal, runtime.GOOS) {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		err := serveDashboardWith(ctx, os.Stdout, e, openBrowser)
		cancel()
		if err != nil {
			os.Exit(1)
		}
		return
	}
	if menuRequested(args, terminal) {
		// Default interrupt handling exits even while waiting for console input.
		// The menu uses ANSI colors only in terminals that advertise support.
		if runtime.GOOS == "windows" && os.Getenv("WT_SESSION") == "" {
			color = false
		}
		os.Exit(menu(context.Background(), os.Stdin, os.Stdout, color, e, func(r report) (string, error) {
			return saveReport(".", r)
		}))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	if slices.Equal(args, []string{"dashboard"}) {
		if err := serveDashboard(ctx, os.Stdout, e); err != nil {
			stop()
			os.Exit(1)
		}
		stop()
		return
	}
	code := run(ctx, args, os.Stdout, os.Stderr, color, e)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, stderr io.Writer, color bool, e engine) int {
	if code, handled := runDiagnostic(ctx, args, out, stderr, e); handled {
		return code
	}
	if len(args) == 0 || len(args) == 1 && (args[0] == "help" || args[0] == "--help") || slices.Equal(args, []string{"check", "--help"}) {
		if _, err := fmt.Fprintln(out, usage); err != nil {
			return 6
		}
		return 0
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		if _, err := fmt.Fprintln(out, "NetExplain", version); err != nil {
			return 6
		}
		return 0
	}
	o, err := parse(args[1:])
	r := newReport()
	if args[0] != "check" || err != nil {
		message := "expected check, menu (terminal only), help or version"
		if args[0] == "check" {
			message = err.Error()
		}
		if !slices.Contains(args, "--json") {
			if _, err := fmt.Fprintf(stderr, "%s\n%s\n", message, usage); err != nil {
				return 6
			}
			return 2
		}
		o.json = true
		r.Status = "INVALID"
		r.Errors = append(r.Errors, message)
	} else {
		r = checkedReport(ctx, e, o)
	}
	var buf bytes.Buffer
	if o.json {
		if err := json.NewEncoder(&buf).Encode(r); err != nil {
			return 6
		}
	} else if err := r.render(&buf, o.verbose, color && !o.plain); err != nil {
		return 6
	}
	if _, err := buf.WriteTo(out); err != nil {
		return 6
	}
	switch r.Status {
	case "PASS":
		return 0
	case "INVALID":
		return 2
	case "PARTIAL":
		return 3
	case "TIMEOUT":
		return 4
	case "CANCELED":
		return 5
	default:
		return 1
	}
}

func checkedReport(ctx context.Context, e engine, o options) report {
	r := e.check(ctx, o)
	if r.Status != "PASS" && os.Getenv("WSL_DISTRO_NAME") != "" {
		r.add("WSL", "info", "WSL environment indicated.", "WSL marker present.",
			"Windows and Linux network paths or trust stores may differ.", "Compare with a native Windows check.")
	}
	return r
}
