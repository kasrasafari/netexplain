package netexplain

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type finding struct {
	ID          string `json:"id"`
	Severity    string `json:"severity"`
	Observation string `json:"observation"`
	Evidence    string `json:"evidence"`
	Possible    string `json:"possible_explanation"`
	Next        string `json:"next_step"`
	Limit       string `json:"limitation"`
}

func assess(code int) string {
	switch code {
	case 0:
		return "UNAVAILABLE"
	case 301, 302, 303, 307, 308:
		return "REDIRECT"
	case 401:
		return "AUTH_REQUIRED"
	case 403:
		return "FORBIDDEN"
	case 404:
		return "NOT_FOUND"
	case 405:
		return "METHOD_NOT_ALLOWED"
	case 429:
		return "RATE_LIMITED"
	}
	switch {
	case code >= 500:
		return "SERVER_ERROR"
	case code >= 400:
		return "CLIENT_ERROR"
	case code >= 300:
		return "OTHER_3XX"
	case code >= 200:
		return "SUCCESS"
	default:
		return "INFORMATIONAL"
	}
}

func newReport() report {
	empty := func() family {
		return family{Network: "SKIPPED", Status: "SKIPPED", Addresses: []string{}, Attempts: []attempt{}}
	}
	return report{Schema: 1, Policy: "SKIPPED", Version: version, Timestamp: time.Now().UTC(), DNS: stage{Status: "SKIPPED"},
		V4: empty(), V6: empty(), Findings: []finding{}, Errors: []string{}}
}

func safe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= 256 {
			break
		}
		if r < 32 || r > 126 {
			r = '?'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (r *report) add(id, level, what, evidence, possible, next string) {
	r.Findings = append(r.Findings, finding{id, level, what, evidence, possible, next,
		"Applies only to this target, environment and sample."})
	if level == "error" {
		r.Errors = append(r.Errors, id)
	}
}

func (r *report) failure(name, step string, s stage, detail string) {
	why, next := "The operation did not complete.", "Check the selected service and local network settings."
	switch s.Status {
	case "TIMEOUT":
		why, next = "The deadline may be too short or the path slow.", "Repeat with a longer timeout."
	case "PERMISSION_DENIED":
		why, next = "The local operation was denied.", "Review the application permissions for this environment."
	case "REFUSED":
		why, next = "The port may have no listener.", "Confirm the port and service configuration."
	case "LOCAL_UNAVAILABLE":
		why, next = "This environment could not use the requested address family or address.", "Check local address and family support."
	case "UNREACHABLE":
		why, next = "A local address or route may be unavailable.", "Check the route for this address family."
	case "HOSTNAME_MISMATCH":
		why, next = "The certificate does not cover this name.", "Confirm the hostname and certificate names."
	case "EXPIRED", "NOT_YET_VALID":
		why, next = "A certificate is outside its validity window.", "Check the clock and certificate chain dates."
	case "UNTRUSTED", "INVALID_CERTIFICATE":
		why, next = "Chain verification failed.", "Check the served chain and system trust store."
	case "POLICY_BLOCKED", "ADDRESS_LIMIT":
		why, next = "Destination safety limits prevented dialing.", "Review the address set and destination policy."
	case "CANCELED":
		why, next = "The check was interrupted.", "Run again if needed."
	default:
		if step == "DNS" {
			why, next = "The resolver could not provide usable addresses.", "Check spelling and local resolver configuration."
		}
	}
	if s.Status == "TIMEOUT" && r.Status != "CANCELED" || r.Status == "" {
		r.Status = s.Status
	}
	if s.Status == "CANCELED" {
		r.Status = "CANCELED"
	}
	r.add(name+"_"+step+"_"+s.Status, "error", name+" "+step+" "+s.Status,
		detail+" duration "+duration(s.MS), why, next)
}

func (r *report) analyze() {
	if r.Policy == "POLICY_BLOCKED" {
		r.add("POLICY_BLOCKED", "error", "Address rejected by destination policy.", "No connection attempted.",
			"Restricted addresses block the entire set, including DNS-derived loopback.", "For authorized local checks use a loopback literal such as 127.0.0.1 or [::1].")
	}
	if r.DNS.Status != "PASS" && r.DNS.Status != "SKIPPED" {
		r.failure("TARGET", "DNS", r.DNS, "Lookup")
	}
	success := 0
	fallbackFailed := false
	var slowest float64
	failedFamilies := 0
	var longest string
	track := func(name string, s stage) {
		if s.Status == "PASS" && s.MS != nil && *s.MS > slowest {
			slowest, longest = *s.MS, name
		}
	}
	track("DNS", r.DNS)
	for i, f := range []family{r.V4, r.V6} {
		name := []string{"IPv4", "IPv6"}[i]
		switch f.Status {
		case "MISSING":
			r.add(name+"_MISSING", "info", "No "+name+" address available.", "Empty address list.",
				"This target may use another family.", "Check the target records if this family is expected.")
		case "PASS":
			success++
		case "SKIPPED", "EXCLUDED":
			continue
		default:
			failedFamilies++
			if len(f.Attempts) == 0 || f.Attempts[len(f.Attempts)-1].HTTP.Status == "PASS" {
				r.failure(name, "CHECK", stage{Status: f.Status}, "No remaining attempt,")
			}
			if f.Status == "CANCELED" || f.Status == "TIMEOUT" && r.Status != "CANCELED" {
				r.Status = f.Status
			}
		}
		for _, a := range f.Attempts {
			detail := a.Address + " " + a.Method
			if a.Method == "HEAD" && a.HTTP.Status == "PASS" && f.Status != "PASS" {
				fallbackFailed = true
				r.add(name+"_GET_INCOMPLETE", "warning", name+" HEAD reached the service but GET did not complete.",
					fmt.Sprintf("%s %d, fallback %s", detail, a.Code, f.Status),
					"The fallback requires a separate connection.", "Compare the HEAD and GET stages.")
			}
			for j, s := range []stage{a.TCP, a.TLS, a.HTTP} {
				step := []string{"TCP", "TLS", "HTTP"}[j]
				track(name+" "+detail+" "+step, s)
				if s.Status != "PASS" && s.Status != "SKIPPED" {
					if f.Status == "PASS" {
						r.add(name+"_"+step+"_RECOVERED", "warning", name+" succeeded on another address.",
							detail+" "+step+" "+s.Status+" in "+duration(s.MS),
							"Addresses can use different paths.", "Compare the individual attempts.")
					} else {
						r.failure(name, step, s, detail)
					}
				}
			}
			if a.Cert != nil && a.Cert.Trusted && a.Cert.Remaining <= 14*86400 {
				r.add(name+"_EXPIRING", "warning", "Certificate expires within 14 days.", a.Cert.Until.UTC().String(),
					"Renewal may be due.", "Check the renewal schedule.")
			}
			if a.Code >= 300 {
				what, next := "The service returned a client error.", "Check the path and request method."
				switch {
				case a.Method == "HEAD" && (a.Code == 405 || a.Code == 501):
					what, next = "HEAD was rejected.", "Check the GET fallback result."
				case a.Redirect:
					what, next = "The service supplied a redirect.", "Review the destination before following it."
				case a.Code < 400:
					what = "The service returned a 3xx response."
				case a.Code == 401:
					what, next = "Authentication requested.", "Check the service access requirements."
				case a.Code == 403:
					what, next = "Access was refused.", "Check permissions with the service owner."
				case a.Code == 404:
					what, next = "The resource was not found.", "Confirm the requested path."
				case a.Code == 429:
					what, next = "The request was rate limited.", "Wait before trying again."
				case a.Code >= 500:
					what, next = "The service returned a server error.", "Check service health and logs."
				}
				r.add(fmt.Sprintf("%s_HTTP_%d", name, a.Code), "warning", what,
					fmt.Sprintf("%s %d", detail, a.Code), "HTTP was reachable for this request.", next)
			}
		}
	}
	threshold := 1000.0
	if r.budget > 0 {
		threshold = min(threshold, 0.8*float64(r.budget)/float64(time.Millisecond))
	}
	if slowest >= threshold {
		r.add("SLOW_STAGE", "warning", longest+" reached the timing advisory threshold.", duration(&slowest)+" (threshold "+duration(&threshold)+")",
			"One sample can include transient delays.", "Repeat and compare individual stage times.")
	}
	switch {
	case r.Status == "CANCELED":
	case fallbackFailed:
		r.Status = "PARTIAL"
	case success > 0 && failedFamilies > 0:
		r.Status = "PARTIAL"
		r.add("PARTIAL", "warning", "Only one family completed.", r.V4.Status+" / "+r.V6.Status,
			"The paths may differ.", "Compare the two families separately.")
	case success > 0:
		r.Status = "PASS"
	case r.Status != "TIMEOUT":
		r.Status = "FAIL"
		if len(r.Errors) == 0 {
			r.Errors = append(r.Errors, "NO_SELECTED_ADDRESS")
		}
	}
}

func duration(ms *float64) string {
	if ms == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f ms", *ms)
}

func (r report) render(w io.Writer, verbose, color bool) error {
	var err error
	printf := func(format string, args ...any) {
		if err == nil {
			_, err = fmt.Fprintf(w, format, args...)
		}
	}
	println := func(args ...any) {
		if err == nil {
			_, err = fmt.Fprintln(w, args...)
		}
	}
	printf("NetExplain  %s\n\n%-20s %-20s %s\n", r.Target, "CHECK", "STATUS", "DURATION")
	row := func(name string, s stage) {
		printf("%-20s %-20s %s\n", name, s.Status, duration(s.MS))
	}
	row("DNS", r.DNS)
	row("Destination policy", stage{Status: r.Policy})
	for i, f := range []family{r.V4, r.V6} {
		name := []string{"IPv4", "IPv6"}[i]
		if verbose && len(f.Addresses) > 0 {
			println(name, strings.Join(f.Addresses, ", "))
		}
		row(name, stage{Status: f.Status})
		if len(f.Attempts) > 0 {
			row(name+" connectivity", stage{Status: f.Network})
		}
		for _, a := range f.Attempts {
			println(name, a.Address, a.Method)
			row(name+" TCP", a.TCP)
			row(name+" TLS", a.TLS)
			if c := a.Cert; verbose && c != nil {
				printf("  %s %s verified=%t hostname=%t\n  Subject %s\n  Issuer %s\n  Valid %s to %s\n", c.Version, c.Cipher, c.Trusted, c.Hostname, c.Subject, c.Issuer, c.From, c.Until)
			}
			row(name+" HTTP "+a.Method, a.HTTP)
			if a.Code != 0 {
				printf("  %s %d %s  %s  TTFB %s\n", a.Protocol, a.Code, http.StatusText(a.Code), a.Service, duration(a.First))
			}
			if a.Location != "" {
				println("  Redirect origin", a.Location)
			}
		}
	}
	status := r.Status
	if color {
		code := map[string]string{"PASS": "32", "PARTIAL": "33"}[status]
		if code == "" {
			code = "31"
		}
		status = "\033[" + code + "m" + status + "\033[0m"
	}
	printf("\nOverall %s  (%s, transport only)\n", status, duration(&r.Duration))
	for _, f := range r.Findings {
		printf("- %s %s\n", f.Observation, f.Next)
		if verbose {
			printf("  %s | %s | %s | %s\n", f.ID, f.Evidence, f.Possible, f.Limit)
		}
	}
	return err
}
