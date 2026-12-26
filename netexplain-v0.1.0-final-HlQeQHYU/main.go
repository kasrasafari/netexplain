package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"slices"
)

const version = "0.1.0"

const usage = `NetExplain — diagnose a single HTTP or HTTPS destination
  netexplain check TARGET [--ipv4 | --ipv6] [--timeout 5s]
                          [--verbose] [--no-color] [--json]
  netexplain help | version

Bare targets use HTTPS. Use brackets around IPv6 with a port.
Timeout applies per stage (1ms to 1m). Redirects are never followed.
Use only for authorized targets. Paths and queries are sent to the service.`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	d := net.Dialer{}
	info, err := os.Stdout.Stat()
	_, noColor := os.LookupEnv("NO_COLOR")
	color := err == nil && info.Mode()&os.ModeCharDevice != 0 && !noColor && os.Getenv("TERM") != "dumb"
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, color, engine{net.DefaultResolver.LookupNetIP, d.DialContext, nil})
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, stderr io.Writer, color bool, e engine) int {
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
		message := "expected check, help or version"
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
		r = e.check(ctx, o)
		if r.Status != "PASS" && os.Getenv("WSL_DISTRO_NAME") != "" {
			r.add("WSL", "info", "WSL environment indicated.", "WSL marker present.",
				"Windows and Linux network paths or trust stores may differ.", "Compare with a native Windows check.")
		}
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
