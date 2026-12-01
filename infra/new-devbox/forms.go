package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/huh/v2"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
)

// forms asks on the terminal, one short form per step, so that each answer
// can offer a default drawn from the one before it (the profile's region)
// and AWS is checked before the rest is asked.
type forms struct{}

// errStopped is Ctrl-C or Esc in a form.
var errStopped = errors.New("stopped; nothing more was done")

func ask(ctx context.Context, groups ...*huh.Group) error {
	err := huh.NewForm(groups...).RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) {
		return errStopped
	}
	return err
}

// confirm asks a yes-or-no question. Its default, the answer when the
// operator just presses Enter, is yes going in.
func confirm(ctx context.Context, title, description string, yes bool) (bool, error) {
	err := ask(ctx, huh.NewGroup(huh.NewConfirm().
		Title(title).
		Description(description).
		Value(&yes)))
	return yes, err
}

func (forms) machine(ctx context.Context, d *draft) error {
	return ask(ctx, huh.NewGroup(
		huh.NewInput().
			Title("Devbox name").
			Description("Its tfvars file and OpenTofu workspace: lowercase letters, digits and -").
			Placeholder("alex").
			Validate(newdevbox.CheckName).
			Value(&d.Name),
		huh.NewInput().
			Title("Developer's Linux user name").
			Description("The account provision.sh makes for them on the devbox (owner)").
			Placeholder("alex").
			Validate(newdevbox.CheckOwner).
			Value(&d.Owner),
	).Title("The machine"))
}

func (forms) overwrite(ctx context.Context, path string) (bool, error) {
	return confirm(ctx, path+" already exists. Replace it?",
		"No keeps it as it is, and stops here.", false)
}

func (forms) aws(ctx context.Context, d *draft, profiles []newdevbox.Profile) error {
	if len(profiles) == 0 {
		return errors.New("no AWS profiles in ~/.aws/config or ~/.aws/credentials: " + makeProfile("<name>"))
	}
	if _, ok := findProfile(profiles, d.Profile); !ok {
		d.Profile = profiles[0].Name
	}
	pick := huh.NewSelect[string]().
		Title("AWS profile").
		Description("From ~/.aws/config and credentials; / filters. The devbox goes in the\naccount it reaches, and OpenTofu uses it for every plan and apply.").
		Options(profileOptions(profiles)...).
		Value(&d.Profile)
	// A long list would push the title off a small terminal: scroll it instead.
	const maxShown = 8
	if len(profiles) > maxShown {
		pick.Height(maxShown + 3) // the title and two lines of description
	}
	if err := ask(ctx, huh.NewGroup(pick)); err != nil {
		return err
	}
	if d.Region == "" {
		d.Region = profileRegion(profiles, d.Profile)
	}
	return ask(ctx, huh.NewGroup(huh.NewInput().
		Title("AWS region").
		Description("Where the devbox runs; pick one near the developer").
		Placeholder("eu-west-1").
		Validate(newdevbox.CheckRegion).
		Value(&d.Region)))
}

func profileOptions(profiles []newdevbox.Profile) []huh.Option[string] {
	options := make([]huh.Option[string], len(profiles))
	for i, p := range profiles {
		var notes []string
		if p.SSO {
			notes = append(notes, "SSO")
		}
		if p.Region != "" {
			notes = append(notes, p.Region)
		}
		label := p.Name
		if len(notes) > 0 {
			label += "  (" + strings.Join(notes, ", ") + ")"
		}
		options[i] = huh.NewOption(label, p.Name)
	}
	return options
}

func (forms) details(ctx context.Context, d *draft) error {
	sizes := huh.NewGroup(
		huh.NewInput().
			Title("Alert email").
			Description("Budget alerts go here").
			Placeholder("alex@example.com").
			Validate(newdevbox.CheckEmail).
			Value(&d.AlertEmail),
		huh.NewInput().
			Title("Instance type").
			Description("r7i.xlarge: 4 vCPU, 32 GiB (the default). m7i.xlarge: 4 vCPU, 16 GiB.\nChanging it later is a stop and start, with no data lost.").
			Validate(newdevbox.CheckInstanceType).
			Value(&d.InstanceType),
		huh.NewInput().
			Title("Data disk, GiB").
			Description("/home and Docker. It can grow later, never shrink.").
			Validate(func(s string) error { _, err := newdevbox.ParseDataVolumeGB(s); return err }).
			Value(&d.dataGB),
		huh.NewInput().
			Title("Monthly budget, US dollars").
			Description("An email at 80% of actual and 100% of forecast spend, for the whole account").
			Validate(func(s string) error { _, err := newdevbox.ParseBudgetUSD(s); return err }).
			Value(&d.budget),
	).Title("Alerts and size")

	const featuresHelp = "Space turns one on or off, Enter goes on. Keys and logins are asked\nlater, by ds setup on the devbox, and only for the features turned on."
	features := huh.NewGroup(huh.NewMultiSelect[newdevbox.Feature]().
		Title("Features").
		Description(featuresHelp).
		Options(featureOptions()...).
		// Without a height, huh takes the title and description out of the
		// options' rows, and half the features scroll out of sight.
		Height(len(newdevbox.Catalog) + 1 + strings.Count(featuresHelp, "\n") + 1).
		Validate(newdevbox.CheckFeatures).
		Value(&d.Features))

	vpc := huh.NewGroup(huh.NewInput().
		Title("Agents' VPC range").
		Description("An IPv4 range from /16 to /24 that doesn't overlap networks their\nresources need to reach").
		Validate(newdevbox.CheckCIDR).
		Value(&d.AgentVPCCIDR)).
		WithHideFunc(func() bool { return !newdevbox.Has(d.Features, newdevbox.AgentCloud) })

	return ask(ctx, sizes, features, vpc)
}

func featureOptions() []huh.Option[newdevbox.Feature] {
	width := 0
	for _, fi := range newdevbox.Catalog {
		width = max(width, len(fi.Title))
	}
	options := make([]huh.Option[newdevbox.Feature], len(newdevbox.Catalog))
	for i, fi := range newdevbox.Catalog {
		options[i] = huh.NewOption(fmt.Sprintf("%-*s  %s", width, fi.Title, fi.Line), fi.Feature)
	}
	return options
}

func (forms) write(ctx context.Context, path string) (bool, error) {
	return confirm(ctx, "Write "+path+"?", "It holds no keys or passwords.", true)
}

func (forms) plan(ctx context.Context, name string, initNeeded bool) (bool, error) {
	what := "just infra-plan " + name
	if initNeeded {
		what = "just infra-init (this checkout isn't set up for this ops folder yet), then " + what
	}
	return confirm(ctx, "Plan it now?",
		"Runs "+what+".\nA plan reads AWS and creates nothing.", true)
}

// apply defaults to no: a yes creates resources billed from today.
func (forms) apply(ctx context.Context, a newdevbox.Answers, p newdevbox.Plan) (bool, error) {
	description := fmt.Sprintf("This creates resources billed from today, in AWS account %s\n"+
		"(%s): the %s instance, running around the clock, a %d GiB\n"+
		"data disk, the OS disk, daily snapshots and a public IPv4 address.\n"+
		"Rough monthly figures: Costs in docs/operator-guide.md. The budget\n"+
		"alert is at $%d a month.",
		a.AccountID, a.Region, a.InstanceType, a.DataVolumeGB, a.BudgetUSD)
	if p.Destructive() {
		description += "\nThe plan also deletes or replaces something: read it before saying yes."
	}
	return confirm(ctx, "Create the devbox "+a.Name+" now (just infra-apply "+a.Name+")?", description, false)
}
