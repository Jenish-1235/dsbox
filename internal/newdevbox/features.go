package newdevbox

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Feature is something the operator turns on for a devbox. Its value is the
// name the machine sees in DEVBOX_FEATURES and infra's features variable.
type Feature string

// The features, in the order they are offered.
const (
	Caves          Feature = "caves"
	ADLC           Feature = "adlc"
	Pushes         Feature = "pushes"
	GitLab         Feature = "gitlab"
	AgentCloud     Feature = "agent-cloud"
	DeployPreviews Feature = "deploy-previews"
)

// FeatureInfo is how a feature is offered: its title, one line on what it
// does, and whether it starts on.
type FeatureInfo struct {
	Feature Feature
	Title   string
	Line    string
	On      bool
}

// Catalog lists every feature, in the order they are offered. Lines stay
// short enough for an 80-column terminal.
var Catalog = []FeatureInfo{
	{Caves, "caves", "cloud agents on your projects, on the devbox", true},
	{ADLC, "ADLC", "team rules, skills and templates for agents", true},
	{Pushes, "Phone pushes", "a push when an agent is done or needs you", true},
	{GitLab, "GitLab as well as GitHub", "publish there too (glab login on the devbox)", false},
	{AgentCloud, "Agent cloud access", "agents' own AWS roles and VPC, this account", false},
	{DeployPreviews, "Deploy previews to AWS", "needs agent cloud access", false},
}

// Info returns f's entry in the catalog.
func Info(f Feature) (FeatureInfo, bool) {
	i := slices.IndexFunc(Catalog, func(fi FeatureInfo) bool { return fi.Feature == f })
	if i < 0 {
		return FeatureInfo{}, false
	}
	return Catalog[i], true
}

// DefaultFeatures are the ones that start on.
func DefaultFeatures() []Feature {
	var fs []Feature
	for _, fi := range Catalog {
		if fi.On {
			fs = append(fs, fi.Feature)
		}
	}
	return fs
}

// Has reports whether f is among fs.
func Has(fs []Feature, f Feature) bool { return slices.Contains(fs, f) }

// CheckFeatures says why fs can't go together, if they can't.
func CheckFeatures(fs []Feature) error {
	for _, f := range fs {
		if _, ok := Info(f); !ok {
			return fmt.Errorf("unknown feature %q; the features are %s", f, featureNames())
		}
	}
	if Has(fs, DeployPreviews) && !Has(fs, AgentCloud) {
		return errors.New("deploy previews need agent cloud access: turn that on too, or leave previews off")
	}
	return nil
}

// ParseFeatures reads a comma-separated list such as "caves,adlc". An empty
// list, or "none", turns every feature off.
func ParseFeatures(s string) ([]Feature, error) {
	var fs []Feature
	for _, part := range strings.Split(s, ",") {
		name := strings.TrimSpace(part)
		if name == "" || name == "none" {
			continue
		}
		f := Feature(name)
		if _, ok := Info(f); !ok {
			return nil, fmt.Errorf("unknown feature %q; the features are %s", name, featureNames())
		}
		fs = append(fs, f)
	}
	return InCatalogOrder(fs), nil
}

// InCatalogOrder returns fs without repeats, in the order they are offered,
// so the same choice always reads and renders the same way.
func InCatalogOrder(fs []Feature) []Feature {
	var out []Feature
	for _, fi := range Catalog {
		if Has(fs, fi.Feature) {
			out = append(out, fi.Feature)
		}
	}
	return out
}

func featureNames() string {
	names := make([]string, len(Catalog))
	for i, fi := range Catalog {
		names[i] = string(fi.Feature)
	}
	return strings.Join(names, ", ")
}
