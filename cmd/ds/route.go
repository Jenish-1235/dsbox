package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/Jenish-1235/dsbox/internal/devproj"
	"github.com/Jenish-1235/dsbox/internal/layout"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

const routeUsage = `ds route add <name> <target>   <name>.<apps domain> → target: a port (5173) or host:port (172.17.0.5:5173)
ds route rm <name>             remove it
ds route ls [--json]           every route`

// runRoute is ds route: a .devbox link to any address, not only a project.
// caves calls these commands: keep the arguments, the link as the last line
// of ds route add, and the JSON of ds route ls --json.
func runRoute(ctx context.Context, l layout.Layout, args []string, stdout io.Writer) error {
	d := devproj.Dev{S: devproj.LoadSettings(l), Out: ui.New(os.Stdout), W: stdout}
	sub, rest := "ls", []string(nil)
	if len(args) > 0 {
		sub, rest = args[0], args[1:]
	}
	switch sub {
	case "list":
		sub = "ls"
	case "remove", "delete":
		sub = "rm"
	}
	if sub != "add" && sub != "rm" && sub != "ls" {
		return routeUsageError(d, fmt.Sprintf("unknown command ds route %s", sub))
	}
	flags, pos := splitFlags(rest)
	if err := checkFlags("route "+sub, flags); err != nil {
		return err
	}
	switch sub {
	case "add":
		if len(pos) != 2 {
			return routeUsageError(d, "give a name and a target: ds route add <name> <target>")
		}
		return addRoute(ctx, d, pos[0], pos[1])
	case "rm":
		if len(pos) != 1 {
			return routeUsageError(d, "give the route's name: ds route rm <name>")
		}
		return removeRoute(d, pos[0])
	default:
		if len(pos) != 0 {
			return routeUsageError(d, "ds route ls takes no names")
		}
		return listRoutes(d, flags["--json"])
	}
}

func routeUsageError(d devproj.Dev, problem string) error {
	d.Out.Fail("%s", problem)
	d.Out.Text("%s", routeUsage)
	return errReported
}

// addRoute prints the link as its last line, for programs.
func addRoute(ctx context.Context, d devproj.Dev, name, target string) error {
	url, was, err := d.AddLink(ctx, name, target)
	if err != nil {
		return routeError(d, err)
	}
	saved, upstream, _ := devproj.ParseTarget(target)
	switch was {
	case "":
		d.Out.OK("Route %s → %s", name, saved)
	case saved:
		d.Out.OK("Route %s → %s (unchanged)", name, saved)
	default:
		d.Out.OK("Route %s → %s (was %s)", name, saved, was)
	}
	// A target that isn't up yet is fine (a server still starting): say so.
	if c, err := net.DialTimeout("tcp", upstream, 500*time.Millisecond); err != nil {
		d.Out.Warn("Nothing answers at %s yet; the link works once something does", saved)
	} else {
		_ = c.Close()
	}
	fmt.Fprintln(d.W, url)
	return nil
}

func removeRoute(d devproj.Dev, name string) error {
	found, err := d.RemoveLink(name)
	if err != nil {
		return routeError(d, err)
	}
	if !found {
		d.Out.OK("No route called %s", name)
		return nil
	}
	d.Out.OK("Removed route %s", name)
	return nil
}

func routeError(d devproj.Dev, err error) error {
	if errors.Is(err, devproj.ErrNoNames) {
		d.Out.Fail("%v", err)
		d.Out.Hint("routes need <name>.<apps domain> links: see docs/operator-guide.md")
		return errReported
	}
	return err
}

// listRoutes prints the routes. --json is for programs: a JSON array of
// {name, target, url}, [] when there are none, and nothing else on stdout.
func listRoutes(d devproj.Dev, asJSON bool) error {
	rows, err := d.S.ListLinks()
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(d.W)
		enc.SetEscapeHTML(false)
		return enc.Encode(rows)
	}
	if len(rows) == 0 {
		d.Out.Text("No routes yet.")
		d.Out.Hint("ds route add <name> <port or host:port> gives an address a link")
		return nil
	}
	ports, _ := devproj.LoadPorts(d.S.PortsFile())
	width, twidth := 0, 0
	for _, r := range rows {
		width, twidth = max(width, len(r.Name)), max(twidth, len(r.Target))
	}
	for _, r := range rows {
		if _, taken := ports[r.Name]; taken {
			fmt.Fprintf(d.W, "%s\n", d.Out.Dim(fmt.Sprintf("%-*s  %-*s  off: the project %s has this name; ds route rm %s", width, r.Name, twidth, r.Target, r.Name, r.Name)))
			continue
		}
		fmt.Fprintf(d.W, "%-*s  %-*s  %s\n", width, r.Name, twidth, r.Target, r.URL)
	}
	return nil
}
