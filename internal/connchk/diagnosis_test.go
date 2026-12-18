package connchk

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/DelineaXPM/delinea-netconfig/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "dial tcp 203.0.113.1:443: operation timed out" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestTLSFailureKind(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want FailureKind
	}{
		{"unknown CA", x509.UnknownAuthorityError{}, KindTLSUntrustedCert},
		{"hostname mismatch", x509.HostnameError{Host: "wrong.example.com"}, KindTLSHostnameMismatch},
		{"expired", x509.CertificateInvalidError{Reason: x509.Expired}, KindTLSCertInvalid},
		{"deadline", context.DeadlineExceeded, KindTLSNoResponse},
		{"i/o timeout", errors.New("read tcp 10.0.0.1:443: i/o timeout"), KindTLSNoResponse},
		{"net timeout", &net.OpError{Op: "read", Err: timeoutErr{}}, KindTLSNoResponse},
		{"alert", tls.AlertError(40), KindTLSAlert},
		{"remote alert text", errors.New("remote error: tls: handshake failure"), KindTLSAlert},
		{"not TLS", tls.RecordHeaderError{Msg: "first record does not look like a TLS handshake"}, KindTLSNotTLS},
		{"reset", &net.OpError{Op: "read", Err: os.NewSyscallError("read", syscall.ECONNRESET)}, KindTLSReset},
		{"EOF", io.EOF, KindTLSReset},
		{"windows reset", errors.New("wsarecv: An existing connection was forcibly closed by the remote host."), KindTLSReset},
		{"other", errors.New("something else"), KindTLSFailed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tlsFailureKind(tc.err))
		})
	}
}

func TestClassifyTCPErr(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want FailureKind
	}{
		{"refused", &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}, KindTCPRefused},
		{"windows refused", errors.New("connectex: No connection could be made because the target machine actively refused it."), KindTCPRefused},
		{"timeout", &net.OpError{Op: "dial", Err: timeoutErr{}}, KindTCPTimeout},
		{"deadline", fmt.Errorf("dial: %w", context.DeadlineExceeded), KindTCPTimeout},
		{"no route", &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.EHOSTUNREACH)}, KindTCPUnreachable},
		{"dns not found", &net.OpError{Op: "dial", Err: &net.DNSError{Name: "x.invalid", IsNotFound: true}}, KindDNSNotFound},
		{"other", errors.New("something else"), KindTCPFailed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, classifyTCPErr(tc.err))
		})
	}
}

func TestClassifyDNSErr(t *testing.T) {
	assert.Equal(t, KindDNSNotFound, classifyDNSErr(&net.DNSError{IsNotFound: true}))
	assert.Equal(t, KindDNSFailed, classifyDNSErr(&net.DNSError{IsTimeout: true}))
	assert.Equal(t, KindDNSFailed, classifyDNSErr(errors.New("boom")))
}

func TestEveryKindHasGuidance(t *testing.T) {
	assert.Len(t, guidance, len(kindOrder), "every kind with guidance must have a place in kindOrder")
	for _, kind := range KindOrder() {
		g, ok := GuidanceFor(kind)
		require.Truef(t, ok, "no guidance for %s", kind)
		assert.NotEmptyf(t, g.Hint, "%s: hint", kind)
		assert.NotEmptyf(t, g.Title, "%s: title", kind)
		assert.NotEmptyf(t, g.Meaning, "%s: meaning", kind)
		assert.NotEmptyf(t, g.Actions, "%s: actions", kind)
	}
	_, ok := GuidanceFor(KindNone)
	assert.False(t, ok)
}

func TestCollectFailuresReportsFirstFailingStep(t *testing.T) {
	results := []ProbeResult{
		{
			Target: "nodns.example.com",
			DNS:    DNSProbe{Status: StatusFail, Kind: KindDNSNotFound},
			TCP:    []TCPProbe{{Port: 443, Status: StatusFail, Kind: KindDNSNotFound}},
		},
		{
			Target: "blocked.example.com",
			DNS:    DNSProbe{Status: StatusOK},
			TCP:    []TCPProbe{{Port: 443, Status: StatusFail, Kind: KindTCPTimeout}},
		},
		{
			Target: "inspected.example.com",
			DNS:    DNSProbe{Status: StatusOK},
			TCP: []TCPProbe{{
				Port: 443, Status: StatusOK, RemoteIP: "203.0.113.7",
				TLS: &TLSProbe{Status: StatusFail, Kind: KindTLSNoResponse},
			}},
		},
		{
			Target: "fine.example.com",
			DNS:    DNSProbe{Status: StatusOK},
			TCP:    []TCPProbe{{Port: 443, Status: StatusOK, TLS: &TLSProbe{Status: StatusOK}}},
		},
	}

	assert.Equal(t, []Failure{
		{Kind: KindDNSNotFound, Target: "nodns.example.com"},
		{Kind: KindTCPTimeout, Target: "blocked.example.com", Port: 443},
		{Kind: KindTLSNoResponse, Target: "inspected.example.com", Port: 443, RemoteIP: "203.0.113.7"},
	}, CollectFailures(results))
}

// serveTCP accepts connections on a loopback listener and hands each one to
// handle. It returns the port.
func serveTCP(t *testing.T, handle func(net.Conn)) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go handle(c)
		}
	}()
	_, portStr, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return port
}

func probeLoopbackTLS(t *testing.T, port int) TCPProbe {
	t.Helper()
	entries := []types.NetworkEntry{{Service: "svc", Region: "local", Values: []string{"localhost"}, Ports: []int{port}}}
	results, _ := Run(context.Background(), entries, CheckOptions{Timeout: 500 * time.Millisecond, TLSPorts: []int{port}})
	require.Len(t, results, 1)
	require.Len(t, results[0].TCP, 1)
	tcp := results[0].TCP[0]
	require.Equal(t, StatusOK, tcp.Status, "TCP should connect: %s", tcp.Err)
	require.NotNil(t, tcp.TLS)
	return tcp
}

// TestRunTLSStallIsNoResponse reproduces a device that lets the TCP connection
// open and then holds the TLS request without answering.
func TestRunTLSStallIsNoResponse(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	port := serveTCP(t, func(c net.Conn) {
		defer c.Close()
		<-release
	})

	tcp := probeLoopbackTLS(t, port)
	assert.Equal(t, StatusFail, tcp.TLS.Status)
	assert.Equal(t, KindTLSNoResponse, tcp.TLS.Kind)
	assert.Contains(t, tcp.TLS.Err, "TLS handshake timed out")
	assert.Equal(t, "127.0.0.1", tcp.RemoteIP)
}

// TestRunTLSCloseIsReset reproduces a device that closes the connection as soon
// as it sees the TLS request.
func TestRunTLSCloseIsReset(t *testing.T) {
	port := serveTCP(t, func(c net.Conn) {
		buf := make([]byte, 1)
		_, _ = c.Read(buf)
		_ = c.Close()
	})

	tcp := probeLoopbackTLS(t, port)
	assert.Equal(t, StatusFail, tcp.TLS.Status)
	assert.Equal(t, KindTLSReset, tcp.TLS.Kind)
}

// TestRunTLSPlaintextIsNotTLS reproduces a proxy or block page answering in
// plain HTTP on a TLS port.
func TestRunTLSPlaintextIsNotTLS(t *testing.T) {
	port := serveTCP(t, func(c net.Conn) {
		defer c.Close()
		_, _ = c.Write([]byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n"))
		buf := make([]byte, 1024)
		_, _ = c.Read(buf)
	})

	tcp := probeLoopbackTLS(t, port)
	assert.Equal(t, StatusFail, tcp.TLS.Status)
	assert.Equal(t, KindTLSNotTLS, tcp.TLS.Kind)
}
