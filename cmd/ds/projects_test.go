package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Jenish-1235/dsbox/internal/devproj"
	"github.com/Jenish-1235/dsbox/internal/layout"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

// Each case is a way flag checking can go wrong: an unknown flag ignored as
// if it worked, another command's flag accepted, a spelling that must keep
// working (the shell calls ds ls --brief at every start), or a different
// flag named on each run when several are wrong.
func TestCheckFlags(t *testing.T) {
	for _, tt := range []struct {
		cmd   string
		flags []string
		want  string // "" when the flags are fine
	}{
		{"ls", nil, ""},
		{"ls", []string{"--brief"}, ""},
		{"logs", []string{"-f"}, ""},
		{"log", []string{"--follow"}, ""},
		{"logs", []string{"--brief"}, "ds logs doesn't take --brief (it takes -f, --follow)"},
		{"up", []string{"--json"}, "ds up takes no flags, not --json"},
		{"restore", []string{"--force"}, "ds restore takes no flags, not --force"},
		{"logs", []string{"--zz", "--aa", "-f"}, "ds logs doesn't take --aa (it takes -f, --follow)"},
		{"ls", []string{"--json"}, ""},
		{"list", []string{"--brief", "--json"}, ""},
		{"ls", []string{"--jsn"}, "ds ls doesn't take --jsn (it takes --brief, --json)"},
	} {
		flags := map[string]bool{}
		for _, f := range tt.flags {
			flags[f] = true
		}
		err := checkFlags(tt.cmd, flags)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("checkFlags(%s, %v) = %q, want %q", tt.cmd, tt.flags, got, tt.want)
		}
	}
	// A lone "-" is an argument, not a flag.
	if flags, pos := splitFlags([]string{"-"}); len(flags) != 0 || len(pos) != 1 {
		t.Errorf("splitFlags(-) = %v, %v; want no flags and one argument", flags, pos)
	}
}

// Each case is a way ds ls --json can break a program reading it: null
// instead of [] with no projects, hint text on stdout, a missing url for a
// project without a port, other field names, or --brief dropping JSON.
func TestListProjectsJSON(t *testing.T) {
	// An empty tmux socket folder: no real projects show as running.
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	root := t.TempDir()
	l := layout.Layout{Home: root, Root: filepath.Join(root, ".devbox")}
	var out bytes.Buffer
	d := devproj.Dev{
		S:   devproj.Settings{Layout: l, ProjectsDir: filepath.Join(root, "projects"), Host: "devbox", AppsDomain: "devbox"},
		Out: ui.Plain(&out), W: &out,
	}
	list := func(brief bool) string {
		t.Helper()
		out.Reset()
		if err := listProjects(context.Background(), d, brief, true); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	if got := list(false); got != "[]\n" {
		t.Errorf("no projects folder: got %q, want []", got)
	}
	for _, name := range []string{"shop", "docs"} {
		if err := os.MkdirAll(filepath.Join(d.S.ProjectsDir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := (devproj.Ports{"shop": 3000}).Save(d.S.PortsFile()); err != nil {
		t.Fatal(err)
	}
	want := `[{"name":"docs","running":false,"url":""},{"name":"shop","running":false,"url":"http://shop.devbox"}]` + "\n"
	if got := list(false); got != want {
		t.Errorf("two projects:\n got %s\nwant %s", got, want)
	}
	if got := list(true); got != "[]\n" {
		t.Errorf("--brief --json with nothing running: got %q, want []", got)
	}
}

func TestCheckNewNameShowsProjectsDir(t *testing.T) {
	home, elsewhere := t.TempDir(), t.TempDir()
	for _, tt := range []struct{ projects, want string }{
		{filepath.Join(home, "projects"), "~/projects/shop already exists"},
		{filepath.Join(elsewhere, "work"), filepath.Join(elsewhere, "work", "shop") + " already exists"},
	} {
		if err := os.MkdirAll(filepath.Join(tt.projects, "shop"), 0o755); err != nil {
			t.Fatal(err)
		}
		d := devproj.Dev{S: devproj.Settings{Layout: layout.Layout{Home: home}, ProjectsDir: tt.projects}}
		if err := checkNewName(d, "shop"); err == nil || err.Error() != tt.want {
			t.Errorf("checkNewName(shop) in %s = %v, want %q", tt.projects, err, tt.want)
		}
		if err := checkNewName(d, "cart"); err != nil {
			t.Errorf("checkNewName(cart) = %v, want nil", err)
		}
		for _, reserved := range []string{"dbs", "artifacts"} {
			if err := checkNewName(d, reserved); err == nil {
				t.Errorf("checkNewName(%s) = nil, want an error", reserved)
			}
		}
	}
}

// ds route's flags: a misspelt --json would print a table where caves
// expects JSON, and add or rm with a flag (e.g. --force) must not run as if
// the flag did something.
func TestCheckRouteFlags(t *testing.T) {
	for _, tt := range []struct {
		cmd, flag, want string
	}{
		{"route ls", "--json", ""},
		{"route ls", "--jsn", "ds route ls doesn't take --jsn (it takes --json)"},
		{"route add", "--force", "ds route add takes no flags, not --force"},
		{"route rm", "-f", "ds route rm takes no flags, not -f"},
	} {
		err := checkFlags(tt.cmd, map[string]bool{tt.flag: true})
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("checkFlags(%s, %s) = %q, want %q", tt.cmd, tt.flag, got, tt.want)
		}
	}
}
