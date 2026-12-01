package devproj

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Links are the routes added with ds route: a name → a target, so
// <name>.<apps domain> forwards to any address, not only a project's port.
// They are saved in ~/.devbox/state/routes.json and written to the same
// Caddyfile as the projects. A target is a port ("5173", this machine) or
// host:port ("172.17.0.5:5173", e.g. a Docker container).
type Links map[string]string

// Link is one row of ds route ls. The JSON names are what ds route ls --json
// prints, which other programs (caves) read: keep them.
type Link struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	URL    string `json:"url"`
}

// LinksFile is where the routes added with ds route are saved.
func (s Settings) LinksFile() string { return filepath.Join(s.Layout.StateDir(), "routes.json") }

// routesLock serialises changes to routes.json and the Caddyfile, so two ds
// commands at once (caves adds a route per agent) never lose one.
func (s Settings) routesLock() string { return filepath.Join(s.Layout.StateDir(), "routes.lock") }

// LoadLinks reads the routes file; a missing file is no routes.
func LoadLinks(path string) (Links, error) {
	l := Links{}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read routes: %w", err)
	}
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("read routes %s: %w", path, err)
	}
	return l, nil
}

// CheckLinkName says why name can't be a route's name, if it can't: it must be
// a DNS label (lowercase letters, digits and -, starting with a letter, not
// ending with -, at most 63 characters) and not a name the devbox uses itself.
func (s Settings) CheckLinkName(name string) error {
	switch {
	case name == "":
		return errors.New("give the route a name")
	case len(name) > 63:
		return fmt.Errorf("%q is %d characters; a name has at most 63", name, len(name))
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return fmt.Errorf("%q has %q: use lowercase letters, digits and - (e.g. shop-preview)", name, r)
		}
	}
	switch {
	case name[0] < 'a' || name[0] > 'z':
		return fmt.Errorf("%q must start with a letter", name)
	case name[len(name)-1] == '-':
		return fmt.Errorf("%q can't end with -", name)
	}
	if Reserved(name) || name == "devbox" || name == s.Host {
		return fmt.Errorf("%q is reserved: the devbox uses that name itself", name)
	}
	return nil
}

// ParseTarget checks a route's target and returns it in its saved form and
// the address Caddy forwards to: a port alone means this machine
// (127.0.0.1:<port>, as for projects), host:port is used as given. The host is
// an IP address or a host name, never a URL, so nothing else can get into
// the Caddyfile.
func ParseTarget(target string) (saved, upstream string, err error) {
	if strings.Contains(target, "://") {
		return "", "", fmt.Errorf("%q: give host:port or a port, without the scheme", target)
	}
	if !strings.Contains(target, ":") {
		port, err := parsePort(target)
		if err != nil {
			return "", "", fmt.Errorf("%q isn't a port or host:port (e.g. 5173 or 172.17.0.5:5173)", target)
		}
		return strconv.Itoa(port), "127.0.0.1:" + strconv.Itoa(port), nil
	}
	host, p, err := net.SplitHostPort(target)
	if err != nil {
		return "", "", fmt.Errorf("%q isn't host:port (an IPv6 address goes in brackets: [::1]:8080)", target)
	}
	port, err := parsePort(p)
	if err != nil {
		return "", "", err
	}
	if net.ParseIP(host) == nil && !validHost(host) {
		return "", "", fmt.Errorf("%q isn't an IP address or a host name", host)
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	return addr, addr, nil
}

func parsePort(s string) (int, error) {
	port, err := strconv.Atoi(s)
	if err != nil || port < 1 || port > 65535 || s != strconv.Itoa(port) {
		return 0, fmt.Errorf("%q isn't a port (1 to 65535)", s)
	}
	return port, nil
}

// validHost reports whether h is a host name: dot-separated labels of
// letters, digits and -, none empty or starting or ending with -.
func validHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	for label := range strings.SplitSeq(h, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

// LinkURL is the route's link, or "" without an apps domain.
func (s Settings) LinkURL(name string) string {
	if s.AppsDomain == "" {
		return ""
	}
	return fmt.Sprintf("%s://%s.%s", s.AppsScheme(), name, s.AppsDomain)
}

// ErrNoNames means the devbox can't give routes a name: there is no apps
// domain, or the provision step "names" hasn't run.
var ErrNoNames = errors.New("project names aren't set up on this devbox")

// namesReady says why routes can't work here, if they can't.
func (s Settings) namesReady() error {
	if s.AppsDomain == "" {
		return fmt.Errorf("%w: DEVBOX_APPS_DOMAIN is empty (ds config)", ErrNoNames)
	}
	if _, err := os.Stat(filepath.Dir(s.RoutesFile())); err != nil {
		return fmt.Errorf("%w: no %s (provision.sh --only names creates it)", ErrNoNames, s.Layout.Pretty(filepath.Dir(s.RoutesFile())))
	}
	return nil
}

// projectNames are the names a route can't take: every project folder, every
// project running, and every project with a saved port (its site is in the
// Caddyfile, and Caddy rejects a file that names a site twice).
func (d Dev) projectNames(ctx context.Context) (map[string]bool, error) {
	ports, err := LoadPorts(d.S.PortsFile())
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for n := range ports {
		names[n] = true
	}
	for _, st := range d.List(ctx, false) {
		names[st.Name] = true
	}
	return names, nil
}

// AddLink makes <name>.<apps domain> forward to target, replacing the target
// of a route with that name. It returns the link and the target it replaced
// ("" for a new route).
func (d Dev) AddLink(ctx context.Context, name, target string) (url, was string, err error) {
	if err := d.S.CheckLinkName(name); err != nil {
		return "", "", err
	}
	saved, _, err := ParseTarget(target)
	if err != nil {
		return "", "", err
	}
	if err := d.S.namesReady(); err != nil {
		return "", "", err
	}
	projects, err := d.projectNames(ctx)
	if err != nil {
		return "", "", err
	}
	if projects[name] {
		return "", "", fmt.Errorf("%q is a project's name, and %s already goes to it; pick another name", name, d.S.LinkURL(name))
	}
	err = d.S.withRoutesLock(func() error {
		links, err := LoadLinks(d.S.LinksFile())
		if err != nil {
			return err
		}
		was = links[name]
		links[name] = saved
		if err := saveJSON(d.S.LinksFile(), links); err != nil {
			return fmt.Errorf("save routes: %w", err)
		}
		return d.S.syncLocked(nil)
	})
	if err != nil {
		return "", "", err
	}
	return d.S.LinkURL(name), was, nil
}

// RemoveLink deletes the route called name. It reports whether there was one.
func (d Dev) RemoveLink(name string) (bool, error) {
	if err := d.S.namesReady(); err != nil {
		return false, err
	}
	found := false
	err := d.S.withRoutesLock(func() error {
		links, err := LoadLinks(d.S.LinksFile())
		if err != nil {
			return err
		}
		if _, found = links[name]; !found {
			return nil
		}
		delete(links, name)
		if err := saveJSON(d.S.LinksFile(), links); err != nil {
			return fmt.Errorf("save routes: %w", err)
		}
		return d.S.syncLocked(nil)
	})
	return found, err
}

// ListLinks returns every route, sorted by name.
func (s Settings) ListLinks() ([]Link, error) {
	links, err := LoadLinks(s.LinksFile())
	if err != nil {
		return nil, err
	}
	out := make([]Link, 0, len(links))
	for _, name := range slices.Sorted(maps.Keys(links)) {
		out = append(out, Link{Name: name, Target: links[name], URL: s.LinkURL(name)})
	}
	return out, nil
}

// withRoutesLock runs fn holding the routes lock.
func (s Settings) withRoutesLock(fn func() error) error {
	if err := os.MkdirAll(s.Layout.StateDir(), 0o755); err != nil {
		return fmt.Errorf("lock routes: %w", err)
	}
	f, err := os.OpenFile(s.routesLock(), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("lock routes: %w", err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock routes: %w", err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	return fn()
}
