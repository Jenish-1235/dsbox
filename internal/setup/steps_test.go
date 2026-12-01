package setup

import (
	"slices"
	"strings"
	"testing"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
)

// Ways the steps come out wrong: GitHub left out when no feature is on, a
// feature that's off offered, the order following the file instead of
// GitHub-first, and ds setup <feature> refused because the feature is off.
func TestPlan(t *testing.T) {
	all := []newdevbox.Feature{newdevbox.DeployPreviews, newdevbox.AgentCloud, newdevbox.GitLab, newdevbox.ADLC, newdevbox.Pushes, newdevbox.Caves}
	cases := []struct {
		name string
		on   []newdevbox.Feature
		only Step
		want []Step
	}{
		{name: "nothing on", want: []Step{GitHub}},
		{name: "the defaults", on: newdevbox.DefaultFeatures(), want: []Step{GitHub, Caves, Pushes, ADLC}},
		{name: "everything, in any order", on: all, want: Order},
		{name: "gitlab and agent cloud", on: []newdevbox.Feature{newdevbox.AgentCloud, newdevbox.GitLab}, want: []Step{GitHub, GitLab, AgentCloud}},
		{name: "one that's off", only: Caves, want: []Step{Caves}},
		{name: "github alone", on: all, only: GitHub, want: []Step{GitHub}},
		{name: "report only", only: AgentCloud, want: []Step{AgentCloud}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Plan(c.on, c.only); !slices.Equal(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

// A misspelt or capitalised step is refused with the list, not run as
// something else; every step in Order is accepted by its own name.
func TestStepNamed(t *testing.T) {
	for _, s := range Order {
		if got, err := StepNamed(string(s)); got != s || err != nil {
			t.Errorf("%q: got %q, %v", s, got, err)
		}
	}
	for _, name := range []string{"", "cave", "GitLab", "caves,adlc"} {
		if got, err := StepNamed(name); err == nil || !strings.Contains(err.Error(), "github, gitlab, caves") {
			t.Errorf("%q: got %q, %v; want an error listing the steps", name, got, err)
		}
	}
}

// Asked on a devbox that doesn't say, only what can be set up there is
// offered, with the catalog's defaults.
func TestChoosable(t *testing.T) {
	var got, on []newdevbox.Feature
	for _, fi := range Choosable() {
		got = append(got, fi.Feature)
		if fi.On {
			on = append(on, fi.Feature)
		}
	}
	if want := []newdevbox.Feature{newdevbox.Caves, newdevbox.ADLC, newdevbox.Pushes, newdevbox.GitLab}; !slices.Equal(got, want) {
		t.Errorf("offered %v, want %v", got, want)
	}
	if !slices.Equal(on, newdevbox.DefaultFeatures()) {
		t.Errorf("on by default %v, want %v", on, newdevbox.DefaultFeatures())
	}
}
