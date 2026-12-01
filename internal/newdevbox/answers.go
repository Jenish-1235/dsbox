// Package newdevbox holds what just new-devbox asks about a new devbox, the
// rule each answer follows, and the tfvars file it writes. It has no terminal,
// AWS or OpenTofu code, so every rule can be checked on its own.
package newdevbox

import (
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Answers describe one devbox: what goes in <ops>/envs/<Name>.tfvars.
type Answers struct {
	Name         string // the tfvars file name and the OpenTofu workspace
	Owner        string // the developer's Linux user name
	Profile      string // the AWS CLI profile OpenTofu uses
	Region       string
	AccountID    string // what Profile reaches, from sts; never typed in
	AlertEmail   string
	InstanceType string
	DataVolumeGB int
	BudgetUSD    int
	Features     []Feature
	AgentVPCCIDR string // used only with agent cloud access
}

// Defaults are infra/variables.tf's defaults, so a devbox made with them is
// the same as one whose tfvars leaves them out.
func Defaults() Answers {
	return Answers{
		InstanceType: "r7i.xlarge",
		DataVolumeGB: 500,
		BudgetUSD:    250,
		Features:     DefaultFeatures(),
		AgentVPCCIDR: "10.42.0.0/16",
	}
}

// Check reports every answer that breaks its rule, each named. The account
// isn't among them: it comes from sts, which is checked when it is read, and
// a script's answers are checked before that call.
func (a Answers) Check() error {
	errs := []error{
		named("name", CheckName(a.Name)),
		named("owner", CheckOwner(a.Owner)),
		named("profile", CheckProfile(a.Profile)),
		named("region", CheckRegion(a.Region)),
		named("email", CheckEmail(a.AlertEmail)),
		named("instance type", CheckInstanceType(a.InstanceType)),
		named("data disk", checkDataVolumeGB(a.DataVolumeGB)),
		named("budget", checkBudgetUSD(a.BudgetUSD)),
		named("features", CheckFeatures(a.Features)),
	}
	if Has(a.Features, AgentCloud) {
		errs = append(errs, named("agent VPC range", CheckCIDR(a.AgentVPCCIDR)))
	}
	return errors.Join(errs...)
}

func named(field string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", field, err)
}

// A name is a file name and an OpenTofu workspace, and people use it as a
// hostname too, so it keeps to a DNS label: what all three accept.
var nameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// CheckName says why s can't name a devbox, if it can't.
func CheckName(s string) error {
	switch {
	case s == "default":
		return errors.New("default is OpenTofu's own workspace; pick another name")
	case !nameRE.MatchString(s):
		return errors.New("use 1 to 63 lowercase letters, digits and -, starting and ending with a letter or digit (e.g. alex)")
	}
	return nil
}

// The same rule as provision.sh --user, and useradd's 32-character limit.
var ownerRE = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// CheckOwner says why s can't be the developer's Linux user name, if it can't.
func CheckOwner(s string) error {
	switch {
	case s == "root":
		return errors.New("the developer needs an account of their own, not root")
	case !ownerRE.MatchString(s):
		return errors.New("a Linux user name: up to 32 lowercase letters, digits, _ and -, starting with a letter or _ (e.g. alex)")
	}
	return nil
}

// CheckProfile says why s can't be an AWS profile name. Whether the profile
// works is for sts to say; this only refuses what tfvars can't hold.
func CheckProfile(s string) error {
	if strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\n\r") {
		return errors.New("pick an AWS CLI profile (aws configure --profile <name> makes one)")
	}
	return nil
}

var regionRE = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]+$`)

// CheckRegion says why s doesn't look like an AWS region, if it doesn't.
func CheckRegion(s string) error {
	if !regionRE.MatchString(s) {
		return errors.New("an AWS region, such as eu-west-1 or us-east-1")
	}
	return nil
}

var accountRE = regexp.MustCompile(`^[0-9]{12}$`)

// CheckAccountID says why s isn't an AWS account ID, if it isn't.
func CheckAccountID(s string) error {
	if !accountRE.MatchString(s) {
		return fmt.Errorf("%q isn't a 12-digit AWS account ID", s)
	}
	return nil
}

// CheckEmail says why s can't receive budget alerts, if it can't: AWS
// Budgets wants a bare address, with no name around it.
func CheckEmail(s string) error {
	bad := errors.New("an email address, such as alex@example.com")
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Name != "" || addr.Address != s {
		return bad
	}
	domain := s[strings.LastIndex(s, "@")+1:]
	if !strings.Contains(domain, ".") || strings.HasSuffix(domain, ".") {
		return bad
	}
	return nil
}

var instanceTypeRE = regexp.MustCompile(`^[a-z][a-z0-9-]*\.[a-z0-9]+$`)

// CheckInstanceType says why s isn't shaped like an EC2 instance type, if it
// isn't. Whether the region offers it is for the plan to say.
func CheckInstanceType(s string) error {
	if !instanceTypeRE.MatchString(s) {
		return errors.New("an EC2 instance type, such as r7i.xlarge or m7i.xlarge")
	}
	return nil
}

// ParseDataVolumeGB reads the data disk's size in GiB.
func ParseDataVolumeGB(s string) (int, error) {
	n, err := wholeNumber(s)
	if err != nil {
		return 0, err
	}
	return n, checkDataVolumeGB(n)
}

// gp3 volumes are 1 to 16384 GiB.
func checkDataVolumeGB(n int) error {
	if n < 1 || n > 16384 {
		return errors.New("a whole number of GiB from 1 to 16384 (gp3's limits)")
	}
	return nil
}

// ParseBudgetUSD reads the monthly budget in whole US dollars.
func ParseBudgetUSD(s string) (int, error) {
	n, err := wholeNumber(s)
	if err != nil {
		return 0, err
	}
	return n, checkBudgetUSD(n)
}

func checkBudgetUSD(n int) error {
	if n < 1 {
		return errors.New("a whole number of US dollars, at least 1")
	}
	return nil
}

var digitsRE = regexp.MustCompile(`^[0-9]{1,9}$`)

// wholeNumber accepts digits only: no sign, decimals or units, which
// strconv.Atoi would partly let through.
func wholeNumber(s string) (int, error) {
	s = strings.TrimSpace(s)
	if !digitsRE.MatchString(s) {
		return 0, fmt.Errorf("%q isn't a whole number", s)
	}
	return strconv.Atoi(s)
}

// CheckCIDR says why s can't be the agents' VPC range, if it can't. It is
// infra/variables.tf's rule for agent_vpc_cidr: AWS takes VPCs from /16 to
// /28 and agents.tf cuts four bits off for subnets, so /16 to /24, written
// from its network address.
func CheckCIDR(s string) error {
	p, err := netip.ParsePrefix(s)
	if err != nil || !p.Addr().Is4() {
		return errors.New("an IPv4 range, such as 10.42.0.0/16")
	}
	if p.Bits() < 16 || p.Bits() > 24 {
		return errors.New("from /16 to /24: AWS takes no VPC larger than /16, and agents need at least a /24")
	}
	if p.Masked() != p {
		return fmt.Errorf("the range starts at %s: write %s", p.Masked().Addr(), p.Masked())
	}
	return nil
}
