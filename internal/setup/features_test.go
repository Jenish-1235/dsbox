package setup

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
)

// Ways reading the features goes wrong: a devbox made before just new-devbox
// (no file, or no DEVBOX_FEATURES line) taken as "nothing on" instead of
// asked; an operator's "none" taken as unknown; CRLF, comments and spacing;
// a feature from a newer dsbox failing the whole list; repeats and order; a
// malformed file read as "nothing on"; the developer's additions lost.
func TestReadFeatures(t *testing.T) {
	cases := []struct {
		name    string
		machine string // "" means no file
		mine    string
		want    Features
		bad     bool
	}{
		{name: "no file: ask", want: Features{}},
		{name: "no DEVBOX_FEATURES line: ask", machine: "# nothing\n", want: Features{}},
		{name: "none chosen", machine: "DEVBOX_FEATURES=\n", want: Features{Known: true}},
		{name: "none spelt out", machine: "DEVBOX_FEATURES=none\n", want: Features{Known: true}},
		{
			name:    "cloud-init's file",
			machine: "DEVBOX_FEATURES=caves,adlc,pushes,agent-cloud\n",
			want:    Features{Known: true, On: []newdevbox.Feature{newdevbox.Caves, newdevbox.ADLC, newdevbox.Pushes, newdevbox.AgentCloud}},
		},
		{
			name:    "CRLF, comments, blank lines",
			machine: "# from just new-devbox\r\n\r\nDEVBOX_FEATURES=gitlab,caves\r\n",
			want:    Features{Known: true, On: []newdevbox.Feature{newdevbox.Caves, newdevbox.GitLab}},
		},
		{
			name:    "a newer dsbox's feature",
			machine: "DEVBOX_FEATURES=caves,teleport,pushes\n",
			want:    Features{Known: true, On: []newdevbox.Feature{newdevbox.Caves, newdevbox.Pushes}, Unknown: []string{"teleport"}},
		},
		{
			name:    "repeats and order",
			machine: "DEVBOX_FEATURES=pushes,caves,pushes\n",
			want:    Features{Known: true, On: []newdevbox.Feature{newdevbox.Caves, newdevbox.Pushes}},
		},
		{name: "quoted", machine: "DEVBOX_FEATURES=\"caves\"\n", bad: true},
		{name: "not KEY=value", machine: "caves,adlc\n", bad: true},
		{
			name:    "the developer's additions",
			machine: "DEVBOX_FEATURES=caves\n",
			mine:    "DEVBOX_FEATURES=gitlab,caves\n",
			want:    Features{Known: true, On: []newdevbox.Feature{newdevbox.Caves, newdevbox.GitLab}},
		},
		{
			name: "only the developer's (asked on an older devbox)",
			mine: "DEVBOX_FEATURES=adlc\n",
			want: Features{Known: true, On: []newdevbox.Feature{newdevbox.ADLC}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			machine, mine := filepath.Join(dir, "machine.env"), filepath.Join(dir, "mine.env")
			writeIf(t, machine, c.machine)
			writeIf(t, mine, c.mine)
			got, err := ReadFeatures(machine, mine)
			if c.bad {
				if err == nil {
					t.Fatalf("accepted as %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Known != c.want.Known || !slices.Equal(got.On, c.want.On) || !slices.Equal(got.Unknown, c.want.Unknown) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// Ways recording the developer's features goes wrong: what was there lost,
// a feature listed twice, and choosing nothing not written (so asked again).
func TestAddFeatures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "features.env")
	if err := AddFeatures(path); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFeatures(path); err != nil || !got.Known || len(got.On) != 0 {
		t.Fatalf("nothing chosen: got %+v, %v; want known and empty", got, err)
	}
	if err := AddFeatures(path, newdevbox.GitLab, newdevbox.Caves); err != nil {
		t.Fatal(err)
	}
	if err := AddFeatures(path, newdevbox.Caves, newdevbox.Pushes); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFeatures(path)
	want := []newdevbox.Feature{newdevbox.Caves, newdevbox.Pushes, newdevbox.GitLab}
	if err != nil || !slices.Equal(got.On, want) {
		t.Fatalf("got %+v, %v; want %v", got, err, want)
	}
	// The order they were added in: the developer's file reads as their history.
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "\nDEVBOX_FEATURES=gitlab,caves,pushes\n") {
		t.Fatalf("file:\n%s\nwant DEVBOX_FEATURES=gitlab,caves,pushes", data)
	}
}

func writeIf(t *testing.T, path, content string) {
	t.Helper()
	if content == "" {
		return
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
