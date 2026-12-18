package connchk

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
)

// FailureKind names the way a probe failed, in terms a network team can act
// on. The empty kind means the probe did not fail.
type FailureKind string

const (
	KindNone FailureKind = ""

	KindDNSNotFound FailureKind = "dns_not_found"
	KindDNSFailed   FailureKind = "dns_failed"

	KindTCPRefused     FailureKind = "tcp_refused"
	KindTCPTimeout     FailureKind = "tcp_timeout"
	KindTCPUnreachable FailureKind = "tcp_unreachable"
	KindTCPFailed      FailureKind = "tcp_failed"

	KindTLSNoResponse       FailureKind = "tls_no_response"
	KindTLSReset            FailureKind = "tls_reset"
	KindTLSAlert            FailureKind = "tls_alert"
	KindTLSNotTLS           FailureKind = "tls_not_tls"
	KindTLSUntrustedCert    FailureKind = "tls_untrusted_cert"
	KindTLSHostnameMismatch FailureKind = "tls_hostname_mismatch"
	KindTLSCertInvalid      FailureKind = "tls_cert_invalid"
	KindTLSFailed           FailureKind = "tls_failed"
)

// Guidance explains a FailureKind to someone who has to fix it.
//
// Hint is a one-line reading printed under the failed probe. Title, Meaning
// and Actions are printed once per kind in the "Action required" section, so a
// run with many failures of the same kind does not repeat the explanation.
type Guidance struct {
	Hint    string
	Title   string
	Meaning string
	Actions []string
}

const allowByFQDN = "Allow these hostnames by name (FQDN), not by IP address: the IP addresses behind Delinea hostnames can change."

// kindOrder is the order in which kinds are reported: along the path a
// connection takes (DNS, then TCP, then TLS), most specific first.
var kindOrder = []FailureKind{
	KindDNSNotFound,
	KindDNSFailed,
	KindTCPRefused,
	KindTCPTimeout,
	KindTCPUnreachable,
	KindTCPFailed,
	KindTLSNoResponse,
	KindTLSReset,
	KindTLSAlert,
	KindTLSNotTLS,
	KindTLSUntrustedCert,
	KindTLSHostnameMismatch,
	KindTLSCertInvalid,
	KindTLSFailed,
}

var guidance = map[FailureKind]Guidance{
	KindDNSNotFound: {
		Hint:    "this machine's DNS says the name does not exist",
		Title:   "DNS: hostname does not resolve",
		Meaning: "This machine's DNS resolver answered that the name does not exist. Internal DNS zones, split-horizon DNS or DNS filtering can hide public names.",
		Actions: []string{
			"Compare 'nslookup <hostname>' on this machine with the same lookup against a public resolver.",
			"Make sure your internal DNS forwards these names to public DNS and that DNS filtering does not block them.",
		},
	},
	KindDNSFailed: {
		Hint:    "the DNS resolver did not answer or returned an error",
		Title:   "DNS: lookup failed",
		Meaning: "The DNS resolver did not answer in time or returned an error, so no connection could be attempted.",
		Actions: []string{
			"Check that this machine can reach its configured DNS servers.",
			"Check DNS filtering or endpoint security software on this machine.",
		},
	},
	KindTCPRefused: {
		Hint:    "the connection was actively refused, usually by a firewall rule",
		Title:   "TCP: connection refused",
		Meaning: "Something in the path answered the connection attempt with a refusal. This is usually a firewall rule that rejects the traffic.",
		Actions: []string{
			"Allow outbound TCP from this machine to these hostnames on the ports listed.",
			allowByFQDN,
		},
	},
	KindTCPTimeout: {
		Hint:    "no reply to the connection attempt; packets are likely dropped by a firewall",
		Title:   "TCP: no reply to the connection attempt",
		Meaning: "The connection attempt got no answer at all. Packets are most likely dropped silently by a firewall, or this machine has no route to the internet.",
		Actions: []string{
			"Allow outbound TCP from this machine to these hostnames on the ports listed.",
			allowByFQDN,
			"Search your firewall logs for this machine's IP and the destination IPs shown above.",
		},
	},
	KindTCPUnreachable: {
		Hint:    "the network reports no route to the destination",
		Title:   "TCP: destination unreachable",
		Meaning: "The network reported that there is no route to the destination. This machine's routing or default gateway does not lead to the internet for this traffic.",
		Actions: []string{
			"Check this machine's default gateway and routes for outbound internet traffic.",
			"Check whether outbound traffic must go through a specific egress point or proxy.",
		},
	},
	KindTCPFailed: {
		Hint:    "the TCP connection failed",
		Title:   "TCP: connection failed",
		Meaning: "The TCP connection could not be opened. The error shown on each line gives the detail.",
		Actions: []string{
			"Allow outbound TCP from this machine to these hostnames on the ports listed.",
			allowByFQDN,
		},
	},
	KindTLSNoResponse: {
		Hint:    "the port is open but the TLS request got no reply; likely SSL inspection, IPS or a hostname-based firewall rule",
		Title:   "TLS: no reply after the connection opened (likely SSL inspection, IPS or a hostname-based firewall rule)",
		Meaning: "The TCP connection opened, so the port is not blocked by IP address. The TLS request was then sent; it names the hostname in clear text (SNI). No reply came back. Firewalls, proxies and IPS that filter by hostname or application let the TCP connection open, read that hostname, and only then decide. This pattern usually means such a device in your network held or dropped the request. A passing TCP check does not show that this traffic is allowed.",
		Actions: []string{
			"Search your firewall, proxy and IPS logs for these hostnames and this machine's IP, and note the rule or policy that matched.",
			"Exclude these hostnames from SSL/TLS decryption and IPS inspection, or change the matched rule to allow them.",
			allowByFQDN,
			"If the link is slow, retry with a longer --timeout (for example --timeout 15s) to rule out latency.",
		},
	},
	KindTLSReset: {
		Hint:    "the connection was closed during the TLS handshake; likely a firewall or IPS rejecting the hostname",
		Title:   "TLS: connection closed during the handshake",
		Meaning: "The TCP connection opened, then was closed or reset before the server sent its certificate. Firewalls and IPS that reject a request by hostname (SNI) often do this.",
		Actions: []string{
			"Search your firewall, proxy and IPS logs for these hostnames and this machine's IP, and note the rule or policy that matched.",
			"Exclude these hostnames from SSL/TLS decryption and IPS inspection, or change the matched rule to allow them.",
			allowByFQDN,
		},
	},
	KindTLSAlert: {
		Hint:    "the TLS handshake was rejected with an alert",
		Title:   "TLS: handshake rejected",
		Meaning: "The other side rejected the TLS handshake with an alert. Either the two ends could not agree on a TLS version or cipher, or a security device in the path rejected the request.",
		Actions: []string{
			"Make sure TLS 1.2 or TLS 1.3 with modern ciphers (ECDHE with AES-GCM) can pass end to end, including through any proxy or inspection device.",
			"Search your firewall and proxy logs for these hostnames.",
		},
	},
	KindTLSNotTLS: {
		Hint:    "something answered that does not speak TLS; likely a proxy, block page or captive portal",
		Title:   "TLS: the reply was not TLS",
		Meaning: "Something answered on the port but did not speak TLS. A proxy, web filter block page or captive portal is probably answering instead of the Delinea server.",
		Actions: []string{
			"Check whether a proxy or web filter intercepts these hostnames, and let them pass through.",
		},
	},
	KindTLSUntrustedCert: {
		Hint:    "the certificate is not trusted; likely SSL inspection re-signing the traffic",
		Title:   "TLS: certificate not trusted (likely SSL inspection re-signing the traffic)",
		Meaning: "The server presented a certificate this machine does not trust. Most often an SSL inspection proxy decrypted the traffic and re-signed it with your organization's own certificate authority (shown as the issuer).",
		Actions: []string{
			"Exclude these hostnames from SSL/TLS decryption on your proxy or firewall.",
			"Compare the issuer shown above with your organization's inspection CA to confirm.",
		},
	},
	KindTLSHostnameMismatch: {
		Hint:    "the certificate was issued for a different name; something else may be answering for this hostname",
		Title:   "TLS: certificate issued for a different name",
		Meaning: "The certificate is trusted but was issued for a different name. A proxy, block page or wrong DNS entry is probably answering for this hostname.",
		Actions: []string{
			"Check that DNS for these hostnames on this machine matches public DNS.",
			"Check whether a proxy or web filter answers for these hostnames.",
		},
	},
	KindTLSCertInvalid: {
		Hint:    "the certificate is not valid (expired or not yet valid)",
		Title:   "TLS: certificate not valid",
		Meaning: "The certificate is not valid, for example expired or not yet valid. A wrong system clock is the most common cause.",
		Actions: []string{
			"Make sure this machine's date, time and time zone are correct.",
			"If the clock is right, check whether a proxy or SSL inspection device presents its own certificate for these hostnames.",
		},
	},
	KindTLSFailed: {
		Hint:    "the TLS handshake failed",
		Title:   "TLS: handshake failed",
		Meaning: "The TLS handshake failed. The error shown on each line gives the detail.",
		Actions: []string{
			"Search your firewall, proxy and IPS logs for these hostnames and this machine's IP.",
			allowByFQDN,
		},
	},
}

// GuidanceFor returns the explanation for a failure kind. ok is false for
// KindNone and unknown kinds.
func GuidanceFor(kind FailureKind) (Guidance, bool) {
	g, ok := guidance[kind]
	return g, ok
}

// KindOrder returns the order in which failure kinds should be reported.
func KindOrder() []FailureKind {
	return append([]FailureKind(nil), kindOrder...)
}

// Failure is one failed probe that needs action: a hostname whose DNS lookup
// failed (Port is 0), or a target and port whose TCP or TLS probe failed.
// RemoteIP is set for TLS failures, where the TCP connection did open.
type Failure struct {
	Kind     FailureKind
	Target   string
	Port     int
	RemoteIP string
}

// CollectFailures lists the failures in results that need action, reporting
// each target and port once at the first step that failed: a DNS failure hides
// the TCP failures it caused, and a TCP failure means no TLS was attempted.
func CollectFailures(results []ProbeResult) []Failure {
	var out []Failure
	for _, r := range results {
		if r.DNS.Status == StatusFail {
			out = append(out, Failure{Kind: r.DNS.Kind, Target: r.Target})
			continue
		}
		for _, t := range r.TCP {
			switch {
			case t.Status == StatusFail:
				out = append(out, Failure{Kind: t.Kind, Target: r.Target, Port: t.Port})
			case t.TLS != nil && t.TLS.Status == StatusFail:
				out = append(out, Failure{Kind: t.TLS.Kind, Target: r.Target, Port: t.Port, RemoteIP: t.RemoteIP})
			}
		}
	}
	return out
}

func classifyDNSErr(err error) FailureKind {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return KindDNSNotFound
	}
	return KindDNSFailed
}

func classifyTCPErr(err error) FailureKind {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return classifyDNSErr(err)
	}
	if isTimeout(err) {
		return KindTCPTimeout
	}
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, syscall.ECONNREFUSED), strings.Contains(msg, "refused"):
		return KindTCPRefused
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH),
		strings.Contains(msg, "unreachable"), strings.Contains(msg, "no route to host"):
		return KindTCPUnreachable
	default:
		return KindTCPFailed
	}
}

func tlsFailureKind(err error) FailureKind {
	var (
		unknownCA  x509.UnknownAuthorityError
		hostnameMM x509.HostnameError
		certBad    x509.CertificateInvalidError
		alert      tls.AlertError
		recordErr  tls.RecordHeaderError
	)
	// Certificate errors are matched by type before err.Error() is read.
	switch {
	case errors.As(err, &unknownCA):
		return KindTLSUntrustedCert
	case errors.As(err, &hostnameMM):
		return KindTLSHostnameMismatch
	case errors.As(err, &certBad):
		return KindTLSCertInvalid
	}
	msg := strings.ToLower(err.Error())
	switch {
	case isTimeout(err):
		return KindTLSNoResponse
	case errors.As(err, &alert), strings.Contains(msg, "remote error: tls:"):
		return KindTLSAlert
	case errors.As(err, &recordErr):
		return KindTLSNotTLS
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF),
		strings.Contains(msg, "connection reset"), strings.Contains(msg, "forcibly closed"):
		return KindTLSReset
	default:
		return KindTLSFailed
	}
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	return strings.Contains(err.Error(), "i/o timeout")
}
