package setup

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
)

// Step is one part of ds setup, named as ds setup <step> takes it.
type Step string

// The steps: the GitHub sign-in, then one per feature.
const (
	GitHub         Step = "github"
	GitLab         Step = Step(newdevbox.GitLab)
	Caves          Step = Step(newdevbox.Caves)
	Pushes         Step = Step(newdevbox.Pushes)
	ADLC           Step = Step(newdevbox.ADLC)
	AgentCloud     Step = Step(newdevbox.AgentCloud)
	DeployPreviews Step = Step(newdevbox.DeployPreviews)
)

// Order is every step in the order ds setup takes them. GitHub comes first
// because devbox-caves install clones caves with the gh sign-in.
var Order = []Step{GitHub, GitLab, Caves, Pushes, ADLC, AgentCloud, DeployPreviews}

// Feature is the feature s sets up; GitHub has none, since every devbox
// needs it.
func (s Step) Feature() (newdevbox.Feature, bool) {
	if s == GitHub {
		return "", false
	}
	return newdevbox.Feature(s), true
}

// titles are how the steps are shown; shorter than the catalog's, which
// describe a choice ("GitLab as well as GitHub") rather than a step.
var titles = map[Step]string{
	GitHub:         "GitHub",
	GitLab:         "GitLab",
	Caves:          "caves",
	Pushes:         "Phone pushes",
	ADLC:           "ADLC",
	AgentCloud:     "Agent cloud access",
	DeployPreviews: "Deploy previews",
}

// Title is how s is shown.
func (s Step) Title() string { return titles[s] }

// ReportOnly reports whether s only says how things are: agent cloud access
// and deploy previews are infrastructure, made with the machine by
// just new-devbox, so there is nothing to set up on the devbox.
func (s Step) ReportOnly() bool { return s == AgentCloud || s == DeployPreviews }

// StepNamed returns the step called name on ds setup's command line.
func StepNamed(name string) (Step, error) {
	if s := Step(name); slices.Contains(Order, s) {
		return s, nil
	}
	return "", fmt.Errorf("no step %q; ds setup takes one of %s", name, stepNames())
}

// Plan returns the steps for the features on, in Order. A step named in only
// (from StepNamed) is the one step, whether or not its feature is on:
// ds setup caves adds caves to a devbox made without it.
func Plan(on []newdevbox.Feature, only Step) []Step {
	if only != "" {
		return []Step{only}
	}
	var steps []Step
	for _, s := range Order {
		if f, ok := s.Feature(); !ok || newdevbox.Has(on, f) {
			steps = append(steps, s)
		}
	}
	return steps
}

// Choosable are the features ds setup offers when the devbox doesn't say
// which it has: every one but those only reported on.
func Choosable() []newdevbox.FeatureInfo {
	var fis []newdevbox.FeatureInfo
	for _, fi := range newdevbox.Catalog {
		if !Step(fi.Feature).ReportOnly() {
			fis = append(fis, fi)
		}
	}
	return fis
}

func stepNames() string {
	names := make([]string, len(Order))
	for i, s := range Order {
		names[i] = string(s)
	}
	return strings.Join(names, ", ")
}

// Status is how a step ended.
type Status int

const (
	// Done means set up, now or before.
	Done Status = iota
	// Skipped means the developer chose to leave it for later.
	Skipped
	// Failed means it was tried and didn't work, or something it needs is
	// missing.
	Failed
)

// Result is what one part of a step came to, for the summary.
type Result struct {
	Name   string // what it is about, e.g. "GitHub sign-in"
	Step   Step   // ds setup <Step> comes back to it
	Status Status
	Detail string
}
