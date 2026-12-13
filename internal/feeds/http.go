package feeds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const userAgent = "SoYes/0.2.1 (Mac podcast and radio player)"

var errPublicURL = errors.New("enter a public HTTP or HTTPS URL without embedded credentials")

// IsGlobalUnicast also accepts private, documentary, carrier NAT and some
// transition addresses. Keep these off the public feed and media transports.
var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && ip.As16()[0]&0xe0 != 0x20 {
		return false // includes IPv4-compatible and NAT64 ranges
	}
	for _, prefix := range nonPublic {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// PublicURL checks syntax, hostnames and IP literals. Pair with PublicClient
// to enforce this policy on resolved IPs at connect time, including redirects.
func PublicURL(raw string) bool {
	if len(raw) == 0 || len(raw) > 8192 || strings.ContainsAny(raw, "\x00\r\n\t\\") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return false
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicIP(ip)
	}
	if len(host) > 253 || !strings.Contains(host, ".") {
		return false
	}
	for _, suffix := range []string{".local", ".lan", ".localhost", ".internal", ".home", ".home.arpa", ".localdomain"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	// Also reject alternate browser IPv4 forms such as 127.1 and 0x7f.0.0.1.
	labels := strings.Split(host, ".")
	last := labels[len(labels)-1]
	if last == "" || last[0] < 'a' || last[0] > 'z' {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

type publicTransport struct{ *http.Transport }

func (t publicTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !PublicURL(req.URL.String()) {
		return nil, errPublicURL
	}
	return t.Transport.RoundTrip(req)
}

// PublicClient validates each actual socket address after DNS resolution.
// The default proxy is deliberately omitted to prevent proxy-side re-resolution.
func PublicClient(timeout time.Duration) *http.Client {
	d := &net.Dialer{
		Timeout: 6 * time.Second, KeepAlive: 30 * time.Second,
		ControlContext: func(_ context.Context, _, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !publicIP(ap.Addr()) {
				return errPublicURL
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: timeout,
		Transport: publicTransport{&http.Transport{
			DialContext: d.DialContext, ForceAttemptHTTP2: true,
			TLSHandshakeTimeout: 7 * time.Second, ResponseHeaderTimeout: 12 * time.Second,
			MaxResponseHeaderBytes: 512 << 10, IdleConnTimeout: 45 * time.Second,
			MaxIdleConns: 16, MaxConnsPerHost: 8,
		}},
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return errors.New("too many redirects")
			}
			if !PublicURL(next.URL.String()) {
				return errPublicURL
			}
			next.Header.Del("Referer") // private RSS URLs can contain subscription tokens
			return nil
		},
	}
}

func (f *Feeds) get(raw string, max int64, prev *show) ([]byte, *http.Response, error) {
	if !PublicURL(raw) {
		return nil, nil, errPublicURL
	}
	req, err := http.NewRequestWithContext(f.ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, nil, errPublicURL
	}
	req.Header.Set("User-Agent", userAgent)
	if prev != nil {
		if prev.ETag != "" {
			req.Header.Set("If-None-Match", prev.ETag)
		}
		if prev.Modified != "" {
			req.Header.Set("If-Modified-Since", prev.Modified)
		}
	}
	r, err := f.client.Do(req)
	if err != nil {
		// Never propagate *url.Error to the UI. Private URLs can contain tokens.
		if errors.Is(err, errPublicURL) {
			return nil, nil, errPublicURL
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, nil, errors.New("request timed out")
		}
		return nil, nil, errors.New("could not connect to " + req.URL.Hostname())
	}
	defer r.Body.Close()
	if prev != nil && r.StatusCode == http.StatusNotModified {
		return nil, r, nil
	}
	if r.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("%s returned HTTP %d", req.URL.Hostname(), r.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, max+1))
	if err != nil {
		return nil, nil, errors.New("download interrupted")
	}
	if int64(len(data)) > max {
		return nil, nil, fmt.Errorf("response exceeds %d MiB", max>>20)
	}
	return data, r, nil
}
