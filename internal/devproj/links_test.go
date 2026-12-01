package devproj

import (
	"strings"
	"testing"
)

// Each case is a way a route name can break a link or the Caddyfile: not a
// DNS label (uppercase, a dot that makes a deeper name, a leading digit or
// dash, a trailing dash, over 63 characters), a character that could end the
// site address in the Caddyfile, or a name the devbox uses itself.
func TestCheckLinkName(t *testing.T) {
	s := Settings{Host: "box", AppsDomain: "devbox"}
	long := "a" + strings.Repeat("b", 62)
	for _, tt := range []struct {
		name string
		ok   bool
	}{
		{"shop-preview", true},
		{"a", true},
		{"agent-abc12345-5173", true},
		{"a1-2b", true},
		{long, true},
		{long + "c", false},
		{"", false},
		{"Shop", false},
		{"1shop", false},
		{"-shop", false},
		{"shop-", false},
		{"shop.preview", false},
		{"shop_preview", false},
		{"shop preview", false},
		{"shop/x", false},
		{"café", false},
		{"shop{", false},
		{"shop\n", false},
		{"dbs", false},
		{"artifacts", false},
		{"devbox", false},
		{"box", false}, // the machine's host name
	} {
		err := s.CheckLinkName(tt.name)
		if (err == nil) != tt.ok {
			t.Errorf("CheckLinkName(%q) = %v, want ok=%v", tt.name, err, tt.ok)
		}
	}
}

// Each case is a way a target can point nowhere or put something else in the
// Caddyfile: no port or a port out of range, a URL instead of an address, an
// IPv6 address without brackets, a host with spaces, braces, quotes or a
// newline, or a host name with an empty or dash-edged label.
func TestParseTarget(t *testing.T) {
	for _, tt := range []struct {
		target, saved, upstream string // saved "" when it must be refused
	}{
		{"5173", "5173", "127.0.0.1:5173"},
		{"1", "1", "127.0.0.1:1"},
		{"65535", "65535", "127.0.0.1:65535"},
		{"172.17.0.5:5173", "172.17.0.5:5173", "172.17.0.5:5173"},
		{"localhost:3000", "localhost:3000", "localhost:3000"},
		{"My-Box.local:80", "My-Box.local:80", "My-Box.local:80"},
		{"[::1]:8080", "[::1]:8080", "[::1]:8080"},
		{"", "", ""},
		{"0", "", ""},
		{"65536", "", ""},
		{"-1", "", ""},
		{"+80", "", ""},
		{"05173", "", ""},
		{"vite", "", ""},
		{"172.17.0.5", "", ""},
		{"172.17.0.5:", "", ""},
		{"172.17.0.5:0", "", ""},
		{"172.17.0.5:99999", "", ""},
		{":5173", "", ""},
		{"http://172.17.0.5:5173", "", ""},
		{"172.17.0.5:5173/path", "", ""},
		{"::1:8080", "", ""},
		{"a b:80", "", ""},
		{"a{:80", "", ""},
		{"a}:80", "", ""},
		{`"a":80`, "", ""},
		{"a\n:80", "", ""},
		{"a..b:80", "", ""},
		{"-a:80", "", ""},
		{"a-.b:80", "", ""},
	} {
		saved, upstream, err := ParseTarget(tt.target)
		if tt.saved == "" {
			if err == nil {
				t.Errorf("ParseTarget(%q) = %q, %q; want an error", tt.target, saved, upstream)
			}
			continue
		}
		if err != nil || saved != tt.saved || upstream != tt.upstream {
			t.Errorf("ParseTarget(%q) = %q, %q, %v; want %q, %q", tt.target, saved, upstream, err, tt.saved, tt.upstream)
		}
	}
}

// Ways the routes can break the Caddyfile or a link: a route named like a
// project that has a port (Caddy rejects a file naming a site twice, so the
// project keeps it), a route in routes.json that ds would refuse now (edited
// by hand, or a name reserved since), a port-only target forwarded somewhere
// other than this machine, or no https next to http with TLS.
func TestRoutesWithLinks(t *testing.T) {
	s := Settings{Host: "devbox", AppsDomain: "devbox", AppsTLS: "internal"}
	got := string(s.RoutesWith(Ports{"shop": 4100}, Links{
		"shop":    "5000",
		"preview": "5173",
		"agent-a": "172.17.0.5:8000",
		"dbs":     "5001",
		"bad":     "a b:80",
	}))
	for _, want := range []string{
		"http://preview.devbox, https://preview.devbox {\n\ttls internal\n\treverse_proxy 127.0.0.1:5173\n",
		"http://agent-a.devbox, https://agent-a.devbox {\n\ttls internal\n\treverse_proxy 172.17.0.5:8000\n",
		"Nothing answers at 172.17.0.5:8000 for agent-a.",
		"http://shop.devbox, https://shop.devbox {\n\ttls internal\n\treverse_proxy 127.0.0.1:4100\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("RoutesWith() is missing %q in:\n%s", want, got)
		}
	}
	for host, n := range map[string]int{"//shop.devbox": 2, "//dbs.devbox": 2, "//bad.devbox": 0} {
		if c := strings.Count(got, host); c != n {
			t.Errorf("%s appears %d times, want %d:\n%s", host, c, n, got)
		}
	}
	for _, bad := range []string{"127.0.0.1:5000", "127.0.0.1:5001", "a b:80"} {
		if strings.Contains(got, bad) {
			t.Errorf("RoutesWith() forwards to %s, a route it should leave out:\n%s", bad, got)
		}
	}
	checkCaddy26(t, got)

	plain := string(Settings{Host: "devbox", AppsDomain: "devbox", AppsTLS: "off"}.RoutesWith(nil, Links{"preview": "5173"}))
	if !strings.Contains(plain, "\nhttp://preview.devbox {\n\treverse_proxy 127.0.0.1:5173\n") || strings.Contains(plain, "https://") {
		t.Errorf("RoutesWith() without TLS:\n%s", plain)
	}
	checkCaddy26(t, plain)
}
