package newdevbox

import (
	"slices"
	"testing"
)

// Ways a feature list goes wrong: deploy previews without the cloud access
// they need, a misspelt name, repeats, spacing, and the same choice in a
// different order rendering differently.
func TestParseFeatures(t *testing.T) {
	cases := []struct {
		in   string
		want []Feature
		bad  bool
	}{
		{in: "", want: nil},
		{in: "none", want: nil},
		{in: "caves,adlc,pushes", want: []Feature{Caves, ADLC, Pushes}},
		{in: " pushes , caves ", want: []Feature{Caves, Pushes}},
		{in: "caves,caves", want: []Feature{Caves}},
		{in: "deploy-previews,agent-cloud", want: []Feature{AgentCloud, DeployPreviews}},
		{in: "cave", bad: true},
		{in: "caves,GitLab", bad: true},
	}
	for _, c := range cases {
		got, err := ParseFeatures(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%q accepted as %v, want refused", c.in, got)
			}
			continue
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%q: got %v, %v; want %v", c.in, got, err, c.want)
		}
	}
}

func TestCheckFeatures(t *testing.T) {
	cases := []struct {
		fs []Feature
		ok bool
	}{
		{nil, true},
		{DefaultFeatures(), true},
		{[]Feature{AgentCloud}, true},
		{[]Feature{AgentCloud, DeployPreviews}, true},
		{[]Feature{DeployPreviews}, false},
		{[]Feature{Caves, DeployPreviews}, false},
		{[]Feature{"cave"}, false},
	}
	for _, c := range cases {
		if err := CheckFeatures(c.fs); (err == nil) != c.ok {
			t.Errorf("%v: got %v, want ok=%v", c.fs, err, c.ok)
		}
	}
}

// The roadmap's defaults: caves, ADLC and pushes on; the rest off.
func TestDefaultFeatures(t *testing.T) {
	want := []Feature{Caves, ADLC, Pushes}
	if got := DefaultFeatures(); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
