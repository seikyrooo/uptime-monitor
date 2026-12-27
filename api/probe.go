package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
)

// result is what one check found.
type result struct {
	OK      bool
	MS      *int
	Message string
}

func failed(message string) result { return result{Message: message} }

func took(start time.Time) *int {
	ms := int(time.Since(start).Milliseconds())
	return &ms
}

// probeClient follows a few redirects and checks certificates, as a browser
// would. Each request brings its own timeout.
var probeClient = &http.Client{
	Transport: &http.Transport{
		Proxy:               nil,
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 10 * time.Second,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

// probe checks an http or tcp monitor once.
func probe(ctx context.Context, m *monitor) result {
	timeout := time.Duration(m.Timeout) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch m.Kind {
	case "http":
		return probeHTTP(ctx, m)
	case "tcp":
		start := time.Now()
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", m.Target)
		if err != nil {
			return failed(describe(err, m.Timeout))
		}
		conn.Close()
		return result{OK: true, MS: took(start), Message: "Port terbuka"}
	}
	return failed("Jenis tidak dikenal")
}

func probeHTTP(ctx context.Context, m *monitor) result {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.Target, nil)
	if err != nil {
		return failed("Alamat tidak valid")
	}
	req.Header.Set("User-Agent", "uptime-monitor")
	start := time.Now()
	res, err := probeClient.Do(req)
	if err != nil {
		return failed(describe(err, m.Timeout))
	}
	defer res.Body.Close()
	// The time to the first byte; a keyword below needs the body as well.
	ms := took(start)
	status := fmt.Sprintf("HTTP %d", res.StatusCode)
	switch {
	case m.Expect != nil && res.StatusCode != *m.Expect:
		return result{MS: ms, Message: fmt.Sprintf("%s, harusnya %d", status, *m.Expect)}
	case m.Expect == nil && (res.StatusCode < 200 || res.StatusCode >= 400):
		return result{MS: ms, Message: status}
	}
	if m.Keyword != "" {
		body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if err != nil {
			return result{MS: ms, Message: describe(err, m.Timeout)}
		}
		if !strings.Contains(string(body), m.Keyword) {
			return result{MS: ms, Message: fmt.Sprintf("%s, tapi kata %q tidak ada di halaman", status, m.Keyword)}
		}
	}
	return result{OK: true, MS: ms, Message: status}
}

// describe says in a few words why a connection failed.
func describe(err error, timeout int) string {
	var dns *net.DNSError
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var verify *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		return fmt.Sprintf("Tidak ada jawaban dalam %d detik", timeout)
	case errors.As(err, &dns):
		return "Nama host tidak ditemukan"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "Koneksi ditolak"
	case errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH):
		return "Host tidak bisa dijangkau"
	case errors.As(err, &unknown) || errors.As(err, &host) || errors.As(err, &invalid) || errors.As(err, &verify):
		return "Sertifikat TLS tidak valid"
	case errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return "Koneksi diputus"
	}
	return "Gagal terhubung"
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}
