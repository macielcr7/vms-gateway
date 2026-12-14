package ssooidc

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestOIDCNetworkDefaultsAndExactTrustedAuthority(t *testing.T) {
	fixture := newOIDCFixture(t, nil, nil)
	defaultProvider := fixture.provider()
	defaultProvider.network = newOIDCNetwork(nil)
	fixture.trustTestCertificate(defaultProvider)
	if err := defaultProvider.CheckConnection(context.Background()); err == nil {
		t.Fatal("an untrusted loopback OIDC issuer was accepted")
	}
	if err := fixture.provider().CheckConnection(context.Background()); err != nil {
		t.Fatalf("the explicitly trusted HTTPS endpoint was rejected: %v", err)
	}

	network := newOIDCNetwork([]string{"idp.company.test:8443", "*.other.test"})
	network.lookupIP = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("10.12.0.7")}, nil
	}
	for _, tc := range []struct {
		host        string
		port        string
		wantAllowed bool
	}{
		{host: "idp.company.test", port: "8443", wantAllowed: true},
		{host: "idp.company.test", port: "443"},
		{host: "other.company.test", port: "8443"},
		{host: "idp.other.test", port: "443"},
	} {
		if _, err := network.resolve(context.Background(), tc.host, tc.port); (err == nil) != tc.wantAllowed {
			t.Errorf("destination %s:%s: allowed=%v", tc.host, tc.port, err == nil)
		}
	}
}

func TestOIDCDialRechecksEndpointResolution(t *testing.T) {
	network := newOIDCNetwork(nil)
	lookups := 0
	network.lookupIP = func(context.Context, string, string) ([]netip.Addr, error) {
		lookups++
		if lookups == 1 {
			return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("::ffff:127.0.0.1")}, nil
	}
	endpoint, err := endpointURL("https://idp.company.test/keys")
	if err != nil {
		t.Fatal(err)
	}
	if err := network.validateEndpoint(context.Background(), endpoint); err != nil {
		t.Fatalf("expected an initially public endpoint: %v", err)
	}
	conn, err := network.dialContext(context.Background(), "tcp", "idp.company.test:443")
	if conn != nil {
		_ = conn.Close()
	}
	if !errors.Is(err, errUnsafeOIDCEndpoint) {
		t.Fatalf("expected second resolution to reject the mixed answers, got %v", err)
	}
}
