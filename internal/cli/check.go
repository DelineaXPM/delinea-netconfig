package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/DelineaXPM/delinea-netconfig/internal/connchk"
	"github.com/DelineaXPM/delinea-netconfig/internal/fetcher"
	"github.com/DelineaXPM/delinea-netconfig/internal/parser"
	"github.com/DelineaXPM/delinea-netconfig/pkg/types"
	"github.com/spf13/cobra"
)

var (
	checkInputFile     string
	checkInputURL      string
	checkTenantName    string
	checkRegionFilter  string
	checkServiceFilter string
	checkTimeout       time.Duration
	checkConcurrency   int
	checkInsecure      bool
)

// ErrProbesFailed is returned by `check` when any probe (DNS, TCP, or TLS)
// failed. main.go translates this into a non-zero exit code without dumping
// the cobra usage screen.
var ErrProbesFailed = errors.New("one or more connectivity probes failed")

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Test DNS, TCP, and TLS connectivity to network requirement endpoints",
	Long: `Probe the endpoints declared in network-requirements.json from the
machine running this command. For each unique hostname/IP the check performs:

  - DNS resolution (hostnames only)
  - TCP connect against every published port
  - TLS handshake on TLS-typical ports (443, 5671, 8883, 636, 993, 995, 465,
    5986, 8443), with SNI when the target is a hostname

CIDR ranges are skipped (they describe allowed source IPs, not dialable
endpoints). Values still containing the <tenant> placeholder are skipped unless
--tenant is provided.

Examples:
  # Check every endpoint from the default URL
  delinea-netconfig check

  # Check only the EU region against a local file
  delinea-netconfig check -f network-requirements.json --region eu

  # Check a single service across all its regions
  delinea-netconfig check --service platform_engine_messaging

  # Substitute tenant placeholder before probing
  delinea-netconfig check --tenant mycompany --region us

  # Tighten the timeout and increase parallelism on a fast network
  delinea-netconfig check --timeout 3s --concurrency 20`,
	RunE: runCheck,
	// Runtime failures (probes failing, malformed flags) shouldn't dump the
	// cobra usage screen on top of an already-rendered report. The one-line
	// "Error: ..." that cobra prints after RunE returns is enough.
	SilenceUsage: true,
}

func init() {
	checkCmd.Flags().StringVarP(&checkInputFile, "file", "f", "", "path to network-requirements.json file")
	checkCmd.Flags().StringVarP(&checkInputURL, "url", "u", "", "URL to fetch network-requirements.json")
	checkCmd.Flags().StringVarP(&checkTenantName, "tenant", "t", "", "substitute <tenant> placeholder with this value")
	checkCmd.Flags().StringVarP(&checkRegionFilter, "region", "r", "", "limit checks to global + a single region (e.g. eu, au, us)")
	checkCmd.Flags().StringVarP(&checkServiceFilter, "service", "s", "", "limit checks to a single service id (e.g. platform_engine_messaging)")
	checkCmd.Flags().DurationVar(&checkTimeout, "timeout", connchk.DefaultTimeout, "per-probe timeout (DNS, TCP, TLS)")
	checkCmd.Flags().IntVar(&checkConcurrency, "concurrency", connchk.DefaultConcurrency, "number of targets probed in parallel")
	checkCmd.Flags().BoolVar(&checkInsecure, "insecure", false, "skip TLS certificate validation (report handshake reachability only)")

	checkCmd.MarkFlagsMutuallyExclusive("file", "url")

	rootCmd.AddCommand(checkCmd)
}

func runCheck(cmd *cobra.Command, args []string) error {
	if checkTimeout <= 0 {
		return fmt.Errorf("--timeout must be > 0 (got %s)", checkTimeout)
	}
	if checkConcurrency <= 0 {
		return fmt.Errorf("--concurrency must be > 0 (got %d)", checkConcurrency)
	}

	logVerbose("Starting connectivity check")

	data, source, err := loadCheckInput()
	if err != nil {
		return err
	}
	logVerbose("Loaded %d bytes from %s", len(data), source)

	networkReqs, err := parser.Parse(data)
	if err != nil {
		return fmt.Errorf("failed to parse JSON: %w", err)
	}
	logInfo("Parsed network requirements version %s (updated: %s)", networkReqs.Version, networkReqs.UpdatedAt)

	entries := parser.Normalize(networkReqs)

	if checkTenantName != "" {
		entries = substituteTenant(entries, checkTenantName)
	}

	if checkServiceFilter != "" {
		entries = filterByService(entries, checkServiceFilter)
		if len(entries) == 0 {
			return fmt.Errorf("no entries match service id %q — run 'delinea-netconfig info' to list available services", checkServiceFilter)
		}
	}

	if checkRegionFilter != "" {
		region := strings.ToLower(strings.TrimSpace(checkRegionFilter))
		if region != "global" {
			before := len(entries)
			entries = filterByRegion(entries, region)
			logInfo("Filtered to global + %s: %d of %d entries", region, len(entries), before)
		}
	}

	opts := connchk.CheckOptions{
		Timeout:            checkTimeout,
		Concurrency:        checkConcurrency,
		InsecureSkipVerify: checkInsecure,
	}

	out := cmd.OutOrStdout()
	errOut := cmd.ErrOrStderr()

	if opts.InsecureSkipVerify {
		fmt.Fprintln(errOut, "WARNING: --insecure disables TLS certificate validation — handshakes will appear OK even against an SSL-inspecting proxy.")
	}

	fmt.Fprintf(out, "=== Connectivity Check ===\n")
	fmt.Fprintf(out, "Source:     %s\n", source)
	fmt.Fprintf(out, "Targets:    deriving from %d entries...\n", len(entries))
	fmt.Fprintf(out, "Timeout:    %s   Concurrency: %d   Insecure TLS: %v\n\n",
		opts.Timeout, opts.Concurrency, opts.InsecureSkipVerify)

	// Wire signal-driven cancellation so Ctrl-C aborts in-flight probes
	// instead of waiting for each per-probe timeout to elapse.
	parent := cmd.Context()
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	results, summary := connchk.Run(ctx, entries, opts)

	if len(results) == 0 {
		fmt.Fprintln(out, "No dialable targets found (only CIDR ranges or unsubstituted <tenant> values).")
		fmt.Fprintln(out, "Tip: pass --tenant <name> to substitute placeholders before probing.")
		return nil
	}

	renderResults(out, results)
	renderSummary(out, summary, opts.InsecureSkipVerify)
	renderActionRequired(out, connchk.CollectFailures(results))
	renderResult(out, summary)

	if connchk.HasFailures(summary) {
		return ErrProbesFailed
	}
	return nil
}

func loadCheckInput() ([]byte, string, error) {
	if checkInputFile != "" {
		logVerbose("Reading from file: %s", checkInputFile)
		data, err := fetcher.FetchFromFile(checkInputFile)
		if err != nil {
			return nil, "", fmt.Errorf("failed to read file: %w", err)
		}
		return data, checkInputFile, nil
	}

	url := checkInputURL
	if url == "" {
		url = defaultNetworkReqsURL
		logInfo("No file or URL specified, using default: %s", url)
	}
	logVerbose("Fetching from URL: %s", url)
	data, err := fetcher.FetchFromURL(url)
	if err != nil {
		return nil, "", fmt.Errorf("failed to fetch from URL: %w", err)
	}
	return data, url, nil
}

func filterByService(entries []types.NetworkEntry, service string) []types.NetworkEntry {
	target := strings.ToLower(strings.TrimSpace(service))
	out := make([]types.NetworkEntry, 0, len(entries))
	for _, entry := range entries {
		if strings.EqualFold(entry.Service, target) {
			out = append(out, entry)
		}
	}
	return out
}

// renderResults prints one block per (direction, service, region) group with
// the per-target DNS, TCP, and TLS findings. The style mirrors the ✓/✗/⚠
// markers used by the validate subcommand.
func renderResults(out io.Writer, results []connchk.ProbeResult) {
	type groupKey struct{ direction, svc, region string }

	grouped := make(map[groupKey][]connchk.ProbeResult)
	order := make([]groupKey, 0)
	for _, r := range results {
		k := groupKey{r.Direction, r.Service, r.Region}
		if _, ok := grouped[k]; !ok {
			order = append(order, k)
		}
		grouped[k] = append(grouped[k], r)
	}
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].direction != order[j].direction {
			return order[i].direction < order[j].direction
		}
		if order[i].svc != order[j].svc {
			return order[i].svc < order[j].svc
		}
		return order[i].region < order[j].region
	})

	for _, k := range order {
		fmt.Fprintf(out, "[%s] %s / %s\n", k.direction, k.svc, k.region)
		for _, r := range grouped[k] {
			renderTarget(out, r)
		}
		fmt.Fprintln(out)
	}
}

func renderTarget(out io.Writer, r connchk.ProbeResult) {
	fmt.Fprintf(out, "  %s\n", r.Target)

	dnsFailed := r.DNS.Status == connchk.StatusFail
	switch r.DNS.Status {
	case connchk.StatusOK:
		fmt.Fprintf(out, "    ✓ DNS: %s   (%s)\n", strings.Join(r.DNS.Addresses, ", "), formatDuration(r.DNS.Duration))
	case connchk.StatusFail:
		fmt.Fprintf(out, "    ✗ DNS: %s\n", r.DNS.Err)
		renderHint(out, r.DNS.Kind)
	case connchk.StatusSkipped:
		addr := strings.Join(r.DNS.Addresses, ", ")
		fmt.Fprintf(out, "    – DNS: %s (IP literal)\n", addr)
	}

	for _, tcp := range r.TCP {
		switch tcp.Status {
		case connchk.StatusOK:
			via := ""
			if tcp.RemoteIP != "" && tcp.RemoteIP != r.Target {
				via = " via " + tcp.RemoteIP
			}
			fmt.Fprintf(out, "    ✓ TCP %d reachable%s   (%s)\n", tcp.Port, via, formatDuration(tcp.Duration))
		case connchk.StatusFail:
			fmt.Fprintf(out, "    ✗ TCP %d BLOCKED: %s\n", tcp.Port, tcp.Err)
			// A failed DNS lookup is what made the dial fail; its hint
			// already says what to do.
			if !dnsFailed {
				renderHint(out, tcp.Kind)
			}
		}

		if tcp.TLS == nil {
			continue
		}
		cert := ""
		if tcp.TLS.CertSubject != "" {
			cert = fmt.Sprintf("cert: %s (issuer: %s)", tcp.TLS.CertSubject, tcp.TLS.CertIssuer)
		}
		switch tcp.TLS.Status {
		case connchk.StatusOK:
			proto := ""
			if tcp.TLS.Version != "" {
				proto = fmt.Sprintf(" (%s, %s)", tcp.TLS.Version, tcp.TLS.CipherSuite)
			}
			if cert != "" {
				cert = "   " + cert
			}
			fmt.Fprintf(out, "    ✓ TLS %d handshake OK%s   (%s)%s\n", tcp.Port, proto, formatDuration(tcp.TLS.Duration), cert)
		case connchk.StatusFail:
			fmt.Fprintf(out, "    ✗ TLS %d FAILED after %s: %s\n", tcp.Port, formatDuration(tcp.TLS.Duration), tcp.TLS.Err)
			if cert != "" {
				fmt.Fprintf(out, "      presented %s\n", cert)
			}
			renderHint(out, tcp.TLS.Kind)
		case connchk.StatusSkipped:
			fmt.Fprintf(out, "    ⚠ TLS %d: %s\n", tcp.Port, tcp.TLS.Err)
		}
	}
}

// renderHint prints the one-line reading of a failure under the probe line.
// The full explanation is printed once per kind in "Action required".
func renderHint(out io.Writer, kind connchk.FailureKind) {
	if g, ok := connchk.GuidanceFor(kind); ok {
		fmt.Fprintf(out, "      → %s\n", g.Hint)
	}
}

func renderSummary(out io.Writer, s connchk.Summary, insecure bool) {
	fmt.Fprintln(out, "=== Summary ===")
	fmt.Fprintf(out, "  Targets probed:   %d\n", s.Targets)
	fmt.Fprintf(out, "  DNS:              %d ok, %d failed\n", s.DNSOK, s.DNSFail)
	fmt.Fprintf(out, "  TCP:              %d ok, %d failed\n", s.TCPOK, s.TCPFail)
	fmt.Fprintf(out, "  TLS handshakes:   %d ok, %d failed, %d skipped\n", s.TLSOK, s.TLSFail, s.TLSSkipped)
	if insecure {
		fmt.Fprintln(out, "  Note: TLS certificate validation was disabled (--insecure).")
	}
}

// renderActionRequired explains each kind of failure once, lists the
// endpoints it affects, and says what the network team should do. It prints
// nothing when nothing failed.
func renderActionRequired(out io.Writer, failures []connchk.Failure) {
	if len(failures) == 0 {
		return
	}

	byKind := make(map[connchk.FailureKind][]connchk.Failure)
	for _, f := range failures {
		byKind[f.Kind] = append(byKind[f.Kind], f)
	}

	fmt.Fprintln(out, "\n=== Action required ===")
	n := 0
	for _, kind := range connchk.KindOrder() {
		affected := byKind[kind]
		g, ok := connchk.GuidanceFor(kind)
		if len(affected) == 0 || !ok {
			continue
		}
		n++
		fmt.Fprintln(out)
		writeWrapped(out, g.Title, fmt.Sprintf("%d. ", n), "   ")
		fmt.Fprintln(out, "   Affected:")
		for _, f := range affected {
			fmt.Fprintf(out, "     %s\n", formatEndpoint(f))
		}
		fmt.Fprintln(out, "   What this means:")
		writeWrapped(out, g.Meaning, "     ", "     ")
		fmt.Fprintln(out, "   What to do:")
		for _, action := range g.Actions {
			writeWrapped(out, action, "     • ", "       ")
		}
	}

	fmt.Fprintln(out)
	writeWrapped(out,
		"If you contact Delinea support, include this whole output, the public (egress) IP address of this machine, "+
			"and the firewall or proxy rule that matched the hostnames above.",
		"", "")
}

func renderResult(out io.Writer, s connchk.Summary) {
	if connchk.HasFailures(s) {
		fmt.Fprintln(out, "\nResult: ✗ one or more probes failed — see \"Action required\" above.")
	} else {
		fmt.Fprintln(out, "\nResult: ✓ all probes succeeded.")
	}
}

func formatEndpoint(f connchk.Failure) string {
	if f.Port == 0 {
		return f.Target
	}
	endpoint := fmt.Sprintf("%s:%d", f.Target, f.Port)
	if f.RemoteIP != "" && f.RemoteIP != f.Target {
		endpoint += fmt.Sprintf("   (connected to %s)", f.RemoteIP)
	}
	return endpoint
}

// wrapWidth is the column text is wrapped at in the "Action required"
// section, so it stays readable in a terminal and when pasted into email.
const wrapWidth = 80

// writeWrapped writes text word-wrapped at wrapWidth, starting the first line
// with first and every following line with rest.
func writeWrapped(out io.Writer, text, first, rest string) {
	line := first
	empty := true
	for _, word := range strings.Fields(text) {
		if !empty && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) > wrapWidth {
			fmt.Fprintln(out, line)
			line, empty = rest, true
		}
		if !empty {
			line += " "
		}
		line += word
		empty = false
	}
	fmt.Fprintln(out, line)
}

func formatDuration(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%dµs", d.Microseconds())
	}
	if d >= time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dms", d.Milliseconds())
}
