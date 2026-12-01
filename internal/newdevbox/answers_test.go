package newdevbox

import (
	"strings"
	"testing"
)

// The cases come from how each answer can go wrong: a name that isn't a
// safe file name or workspace, a user name Linux or provision.sh refuses, an
// address AWS Budgets can't mail, numbers with signs, units or decimals, and
// ranges AWS or agents.tf can't use.
func TestRules(t *testing.T) {
	type rule struct {
		name  string
		check func(string) error
		good  []string
		bad   []string
	}
	number := func(parse func(string) (int, error)) func(string) error {
		return func(s string) error { _, err := parse(s); return err }
	}
	rules := []rule{
		{"name", CheckName,
			[]string{"alex", "a", "dev-2", strings.Repeat("a", 63)},
			[]string{"", "Alex", "-alex", "alex-", "al_ex", "al.ex", "../ops", "a b", "default", strings.Repeat("a", 64)}},
		{"owner", CheckOwner,
			[]string{"alex", "_svc", "alex-1", "a_b", strings.Repeat("a", 32)},
			[]string{"", "root", "1alex", "Alex", "-alex", "al ex", "al.ex", strings.Repeat("a", 33)}},
		{"profile", CheckProfile,
			[]string{"default", "devbox-alex", "with space"},
			[]string{"", "  ", "a\nb"}},
		{"region", CheckRegion,
			[]string{"eu-west-1", "us-east-1", "ap-southeast-2", "us-gov-west-1"},
			[]string{"", "EU-WEST-1", "eu-west", "euwest1", "eu-west-1a", " eu-west-1"}},
		{"account", CheckAccountID,
			[]string{"123456789012"},
			[]string{"", "12345678901", "1234567890123", "12345678901a", "123456789012\n"}},
		{"email", CheckEmail,
			[]string{"alex@example.com", "a.b+devbox@mail.example.co.uk"},
			[]string{"", "alex", "alex@", "alex@example", "alex@example.", "Alex <alex@example.com>", " alex@example.com", "a lex@example.com"}},
		{"instance type", CheckInstanceType,
			[]string{"r7i.xlarge", "m7i-flex.large", "u-6tb1.metal", "t3.micro"},
			[]string{"", "r7i", "R7I.XLARGE", "r7i.xlarge ", ".xlarge", "r7i."}},
		{"data disk", number(ParseDataVolumeGB),
			[]string{"500", "1", "16384", " 250 "},
			[]string{"", "0", "-1", "+5", "1.5", "500GB", "16385", "99999999999"}},
		{"budget", number(ParseBudgetUSD),
			[]string{"250", "1", "10000"},
			[]string{"", "0", "-5", "$250", "250.50", "1e3"}},
		{"CIDR", CheckCIDR,
			[]string{"10.42.0.0/16", "10.42.0.0/24", "172.20.0.0/20", "192.168.10.0/24"},
			[]string{"", "10.42.0.0", "10.0.0.0/8", "10.42.0.0/15", "10.42.0.0/25", "10.42.1.0/16", "fd00::/16", "::ffff:10.42.0.0/112", "10.42.0.0/16 "}},
	}
	for _, r := range rules {
		for _, s := range r.good {
			if err := r.check(s); err != nil {
				t.Errorf("%s %q: %v, want accepted", r.name, s, err)
			}
		}
		for _, s := range r.bad {
			if r.check(s) == nil {
				t.Errorf("%s %q accepted, want refused", r.name, s)
			}
		}
	}
}

func TestCIDRNotAtItsStartNamesTheStart(t *testing.T) {
	err := CheckCIDR("10.42.1.0/16")
	if err == nil || !strings.Contains(err.Error(), "10.42.0.0/16") {
		t.Fatalf("got %v, want it to suggest 10.42.0.0/16", err)
	}
}

func TestCheckNamesEveryBadAnswer(t *testing.T) {
	a := Defaults()
	a.Name, a.Owner, a.Profile, a.Region, a.AlertEmail = "Bad Name", "root", "default", "eu-west-1", "nope"
	err := a.Check()
	if err == nil {
		t.Fatal("bad answers accepted")
	}
	for _, field := range []string{"name:", "owner:", "email:"} {
		if !strings.Contains(err.Error(), field) {
			t.Errorf("%q missing from %v", field, err)
		}
	}
	if strings.Contains(err.Error(), "region:") {
		t.Errorf("a good region reported: %v", err)
	}
}

// The agents' VPC range only matters, and is only checked, with agent cloud
// access on.
func TestCheckIgnoresTheRangeWithoutAgentCloud(t *testing.T) {
	a := Defaults()
	a.Name, a.Owner, a.Profile, a.Region, a.AlertEmail = "alex", "alex", "default", "eu-west-1", "alex@example.com"
	a.AgentVPCCIDR = "not a range"
	if err := a.Check(); err != nil {
		t.Fatalf("without agent cloud: %v", err)
	}
	a.Features = append(a.Features, AgentCloud)
	if err := a.Check(); err == nil || !strings.Contains(err.Error(), "agent VPC range") {
		t.Fatalf("with agent cloud: got %v, want the range refused", err)
	}
}
