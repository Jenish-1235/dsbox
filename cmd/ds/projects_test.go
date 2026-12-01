package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Jenish-1235/dsbox/internal/devproj"
	"github.com/Jenish-1235/dsbox/internal/layout"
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
