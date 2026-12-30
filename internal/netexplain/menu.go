package netexplain

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const menuItems = `01  Full network diagnostics
02  DNS analysis (focused view)
03  TCP connectivity (focused view)
04  TLS certificate analysis (focused view)
05  HTTP / HTTPS analysis (focused view)
06  IPv4 diagnostics
07  IPv6 diagnostics
08  Compare IPv4 and IPv6
09  Export JSON report
10  Settings
11  Help
00  Exit`

func menuRequested(args []string, terminal bool) bool {
	return terminal && (len(args) == 0 || slices.Equal(args, []string{"menu"}))
}

type menuOutput struct {
	w   io.Writer
	err error
}

func (m *menuOutput) print(format string, args ...any) {
	if m.err == nil {
		_, m.err = fmt.Fprintf(m, format, args...)
	}
}

func (m *menuOutput) Write(p []byte) (int, error) {
	if m.err != nil {
		return 0, m.err
	}
	n, err := m.w.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	m.err = err
	return n, err
}

func menu(ctx context.Context, in io.Reader, out io.Writer, color bool, e engine, save func(report) (string, error)) int {
	s := bufio.NewScanner(in)
	s.Buffer(make([]byte, 256), 4098)
	m := &menuOutput{w: out}
	read := func(prompt string) (string, bool) {
		m.print("%s", prompt)
		if m.err != nil || !s.Scan() {
			return "", false
		}
		v := s.Text()
		if len(v) > 4096 || unsafeText(v) {
			m.print("Invalid input.\n")
			return "", true
		}
		return strings.TrimSpace(v), true
	}
	finish := func() int {
		if m.err != nil {
			return 6
		}
		if s.Err() != nil {
			m.print("Input too long or unreadable.\n")
			if m.err != nil {
				return 6
			}
			return 2
		}
		return 0
	}
	timeout := 5 * time.Second
	for {
		if color {
			m.print("\n\033[1;36mNetExplain v%s | Network diagnostics\033[0m\n", version)
		} else {
			m.print("\nNetExplain v%s | Network diagnostics\n", version)
		}
		m.print("Use only authorized targets. Stage timeout: %s\n\n", timeout)
		if color {
			m.print("\033[36m%s\033[0m\n", menuItems)
		} else {
			m.print("%s\n", menuItems)
		}
		choice, ok := read("Select an option: ")
		if !ok {
			return finish()
		}
		switch choice {
		case "0", "00":
			m.print("Goodbye.\n")
			return finish()
		case "10":
			raw, ok := read("Stage timeout (1ms to 1m; blank keeps current): ")
			if !ok {
				return finish()
			}
			if raw != "" {
				d, err := time.ParseDuration(raw)
				if err != nil || d < time.Millisecond || d > time.Minute {
					m.print("Invalid timeout.\n")
				} else {
					timeout = d
					m.print("Timeout updated: %s\n", timeout)
				}
			}
			continue
		case "11":
			m.print("%s\nFocused views perform the same bounded HTTP(S) probe and select relevant results.\nBlank target returns to the menu. Ctrl+C exits. Reports are saved only with confirmation.\n", usage)
			continue
		case "1", "01", "2", "02", "3", "03", "4", "04", "5", "05", "6", "06", "7", "07", "8", "08", "9", "09":
		default:
			m.print("Invalid option. Choose 00-11.\n")
			continue
		}
		choice = strings.TrimLeft(choice, "0")
		if choice == "2" || choice == "3" || choice == "4" || choice == "5" {
			m.print("Runs a full bounded probe; displays the selected stage.\n")
		}
		raw, ok := read("Target (host, IP or HTTP(S) URL; blank to go back): ")
		if !ok {
			return finish()
		}
		if raw == "" {
			continue
		}
		args := []string{raw, "--timeout=" + timeout.String()}
		switch choice {
		case "6":
			args = append(args, "--ipv4")
		case "7":
			args = append(args, "--ipv6")
		}
		o, err := parse(args)
		if err != nil {
			m.print("Invalid target: %s\n", err)
			continue
		}
		m.print("Checking target...\n")
		if m.err != nil {
			return 6
		}
		r := checkedReport(ctx, e, o)
		switch choice {
		case "2", "3", "4", "5":
			renderFocus(m, r, choice)
		default:
			if err := r.render(m, true, color); err != nil {
				return 6
			}
		}
		if choice == "9" {
			answer, ok := read("Save JSON in the current folder? It may contain addresses and certificate identities. [y/N]: ")
			if !ok {
				return finish()
			}
			if strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes") {
				if name, err := save(r); err == nil {
					m.print("Saved: %s\n", name)
				} else {
					m.print("Could not save report. Check folder permissions.\n")
				}
			} else {
				m.print("Report not saved.\n")
			}
		}
		if m.err != nil {
			return 6
		}
	}
}

func renderFocus(m *menuOutput, r report, choice string) {
	m.print("\n%s\nDestination policy: %s\n", r.Target, r.Policy)
	row := func(name string, s stage) {
		m.print("%s: %s (%s)\n", name, s.Status, duration(s.MS))
	}
	row("DNS", r.DNS)
	for i, f := range []family{r.V4, r.V6} {
		name := []string{"IPv4", "IPv6"}[i]
		m.print("%s: %s | %s\n", name, f.Status, strings.Join(f.Addresses, ", "))
		if choice == "2" {
			continue
		}
		for _, a := range f.Attempts {
			m.print("  %s %s\n", a.Address, a.Method)
			switch choice {
			case "3":
				row("TCP", a.TCP)
			case "4":
				row("TLS", a.TLS)
				if c := a.Cert; c != nil {
					m.print("  %s %s verified=%t hostname=%t\n  Subject %s\n  Issuer %s\n  Valid %s to %s\n", c.Version, c.Cipher, c.Trusted, c.Hostname, c.Subject, c.Issuer, c.From, c.Until)
				}
			case "5":
				row("HTTP", a.HTTP)
				m.print("  Status %d | %s | TTFB %s\n", a.Code, a.Service, duration(a.First))
				if a.Location != "" {
					m.print("  Redirect origin %s\n", a.Location)
				}
			}
		}
	}
	m.print("Overall full-probe status: %s\n", r.Status)
	for _, f := range r.Findings {
		m.print("- %s %s\n", f.Observation, f.Next)
	}
}

// Use a newly allocated file; never follow a caller-supplied filename or overwrite.
func saveReport(dir string, r report) (string, error) {
	f, err := os.CreateTemp(dir, "netexplain-report-*.json")
	if err != nil {
		return "", err
	}
	err = errors.Join(json.NewEncoder(f).Encode(r), f.Close())
	if err != nil {
		return "", errors.Join(err, os.Remove(f.Name()))
	}
	return filepath.Base(f.Name()), nil
}
