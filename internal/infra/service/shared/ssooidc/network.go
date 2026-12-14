package ssooidc

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const oidcHTTPTimeout = 8 * time.Second

var errUnsafeOIDCEndpoint = errors.New("unsafe oidc endpoint")

type oidcNetwork struct {
	client       *http.Client
	lookupIP     func(ctx context.Context, network, host string) ([]netip.Addr, error)
	trustedHosts map[string]struct{}
}

func newOIDCNetwork(trustedHosts []string) *oidcNetwork {
	network := &oidcNetwork{
		lookupIP:     net.DefaultResolver.LookupNetIP,
		trustedHosts: make(map[string]struct{}, len(trustedHosts)),
	}
	for _, host := range trustedHosts {
		authority := strings.TrimSpace(host)
		parsed, err := endpointURL("https://" + authority)
		if err == nil && parsed.Host == authority && parsed.Path == "" && parsed.RawQuery == "" && !parsed.ForceQuery {
			network.trustedHosts[endpointAuthority(parsed)] = struct{}{}
		}
	}
	transport := &http.Transport{
		DialContext:           network.dialContext,
		ForceAttemptHTTP2:     true,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          32,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: oidcHTTPTimeout,
	}
	network.client = &http.Client{
		Transport: secureOIDCTransport{transport: transport},
		Timeout:   oidcHTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return network
}

type secureOIDCTransport struct {
	transport *http.Transport
}

func (t secureOIDCTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if _, err := endpointURL(request.URL.String()); err != nil {
		return nil, err
	}
	return t.transport.RoundTrip(request)
}

func endpointURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Opaque != "" || strings.Contains(raw, "#") {
		return nil, errUnsafeOIDCEndpoint
	}
	host := parsed.Hostname()
	if host == "" || strings.ContainsAny(host, "*%\\") {
		return nil, errUnsafeOIDCEndpoint
	}
	if strings.Contains(host, ":") {
		if _, err := netip.ParseAddr(host); err != nil {
			return nil, errUnsafeOIDCEndpoint
		}
	}
	if port := parsed.Port(); port != "" {
		portNumber, err := strconv.ParseUint(port, 10, 16)
		if err != nil || portNumber == 0 {
			return nil, errUnsafeOIDCEndpoint
		}
	}
	return parsed, nil
}

func endpointAuthority(parsed *url.URL) string {
	port := parsed.Port()
	if port == "" {
		port = "443"
	}
	return net.JoinHostPort(strings.ToLower(parsed.Hostname()), port)
}

func (n *oidcNetwork) validateEndpoint(ctx context.Context, parsed *url.URL) error {
	ctx, cancel := context.WithTimeout(ctx, oidcHTTPTimeout)
	defer cancel()
	host, port, err := net.SplitHostPort(endpointAuthority(parsed))
	if err != nil {
		return errUnsafeOIDCEndpoint
	}
	_, err = n.resolve(ctx, host, port)
	return err
}

func (n *oidcNetwork) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errUnsafeOIDCEndpoint
	}
	addresses, err := n.resolve(ctx, strings.ToLower(host), port)
	if err != nil {
		return nil, err
	}

	// Use the vetted address directly so the TLS dial cannot resolve a different address.
	dialer := net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}
	for _, ip := range addresses {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("oidc endpoint connection failed")
}

func (n *oidcNetwork) resolve(ctx context.Context, host, port string) ([]netip.Addr, error) {
	_, trusted := n.trustedHosts[net.JoinHostPort(host, port)]
	if ip, err := netip.ParseAddr(host); err == nil {
		if !allowedOIDCAddress(ip, trusted) {
			return nil, errUnsafeOIDCEndpoint
		}
		return []netip.Addr{ip}, nil
	}
	if !trusted {
		host = strings.TrimSuffix(host, ".")
		if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") ||
			strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return nil, errUnsafeOIDCEndpoint
		}
		host += "."
	}
	addresses, err := n.lookupIP(ctx, "ip", host)
	if err != nil || len(addresses) == 0 {
		return nil, errors.New("oidc endpoint DNS lookup failed")
	}
	for _, ip := range addresses {
		if !allowedOIDCAddress(ip, trusted) {
			return nil, errUnsafeOIDCEndpoint
		}
	}
	return addresses, nil
}

// IsGlobalUnicast also matches these special-purpose ranges.
var specialOIDCNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("168.63.129.16/32"),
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

var globalIPv6Network = netip.MustParsePrefix("2000::/3")

func allowedOIDCAddress(ip netip.Addr, trusted bool) bool {
	ip = ip.Unmap()
	if ip.Zone() != "" {
		return false
	}
	if trusted && (ip.IsLoopback() || ip.IsPrivate()) {
		return true
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalIPv6Network.Contains(ip) {
		return false
	}
	for _, network := range specialOIDCNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}
