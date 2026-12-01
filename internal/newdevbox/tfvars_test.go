package newdevbox

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func alex() Answers {
	a := Defaults()
	a.Name, a.Owner, a.Profile, a.Region = "alex", "alex", "devbox-alex", "eu-west-1"
	a.AccountID, a.AlertEmail = "123456789012", "alex@example.com"
	return a
}

// Ways the file goes wrong: misaligned = signs (tofu fmt -check fails),
// agent-cloud written into features (infra's validation refuses it), the
// range written without agent cloud, and values that break out of their
// quotes or turn into templates.
func TestTFVarsDefaults(t *testing.T) {
	want := `# The devbox alex, written by just new-devbox. Edit it freely, then
# just infra-plan alex. features is what ds setup offers on the devbox at
# first login. No keys here: each is asked on the devbox that uses it.
region              = "eu-west-1"
aws_profile         = "devbox-alex"
expected_account_id = "123456789012"
owner               = "alex"
alert_email         = "alex@example.com"
instance_type       = "r7i.xlarge"
data_volume_gb      = 500
monthly_budget_usd  = 250
features            = ["caves", "adlc", "pushes"]
agent_cloud         = false
`
	if got := string(TFVars(alex())); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTFVarsAgentCloud(t *testing.T) {
	a := alex()
	a.Features = []Feature{DeployPreviews, AgentCloud, Caves}
	a.AgentVPCCIDR = "10.50.0.0/20"
	got := string(TFVars(a))
	for _, line := range []string{
		`features            = ["caves", "deploy-previews"]` + "\n",
		`agent_cloud         = true` + "\n",
		`agent_vpc_cidr      = "10.50.0.0/20"` + "\n",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("missing %q in\n%s", line, got)
		}
	}
}

func TestTFVarsNoFeatures(t *testing.T) {
	a := alex()
	a.Features = nil
	got := string(TFVars(a))
	if !strings.Contains(got, "features            = []\n") || strings.Contains(got, "agent_vpc_cidr") {
		t.Fatalf("got\n%s", got)
	}
}

func TestHCLString(t *testing.T) {
	cases := map[string]string{
		`plain`:      `"plain"`,
		`a"b`:        `"a\"b"`,
		`a\b`:        `"a\\b"`,
		`${var.x}`:   `"$${var.x}"`,
		`%{if x}`:    `"%%{if x}"`,
		`$x and %x`:  `"$x and %x"`,
		"tab\there":  `"tab\there"`,
		"bell\a":     `"bell\u0007"`,
		"café":       `"café"`,
		`\${x}`:      `"\\$${x}"`,
		"line\nnext": `"line\nnext"`,
	}
	for in, want := range cases {
		if got := hclString(in); got != want {
			t.Errorf("hclString(%q) = %s, want %s", in, got, want)
		}
	}
}

// Defaults and the features list must match infra/variables.tf, or a devbox
// made with the defaults differs from one written by hand, and infra refuses
// a feature offered here.
func TestDefaultsMatchVariables(t *testing.T) {
	b, err := os.ReadFile("../../infra/variables.tf")
	if err != nil {
		t.Fatal(err)
	}
	vars := string(b)
	d := Defaults()
	for name, want := range map[string]string{
		"instance_type":      `"` + d.InstanceType + `"`,
		"data_volume_gb":     strconv.Itoa(d.DataVolumeGB),
		"monthly_budget_usd": strconv.Itoa(d.BudgetUSD),
		"agent_vpc_cidr":     `"` + d.AgentVPCCIDR + `"`,
		"features":           hclList(machineFeatures(d.Features)),
	} {
		re := regexp.MustCompile(`(?s)variable "` + name + `" \{.*?\n  default\s+= ([^\n]+)\n`)
		got := "no default"
		if m := re.FindStringSubmatch(vars); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%s: variables.tf has %s, new-devbox has %s", name, got, want)
		}
	}
	var all []Feature
	for _, fi := range Catalog {
		all = append(all, fi.Feature)
	}
	allowed := `contains(` + hclList(machineFeatures(all)) + `, f)`
	if !strings.Contains(vars, allowed) {
		t.Errorf("variables.tf's features validation doesn't allow exactly %s", allowed)
	}
}
