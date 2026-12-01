// Command new-devbox (just new-devbox) asks the operator about a new devbox,
// checks the AWS profile, writes <ops>/envs/<name>.tfvars, and offers to plan
// and then apply it. It runs on the operator's laptop, so it lives here
// rather than in cmd/, whose commands ds update installs on every devbox.
//
// With --no-input it asks nothing: the flags are the answers, for scripts and
// tests. It never applies then; creating billable resources takes a person.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

// errReported means the problem was already printed; exit 1 quietly.
var errReported = errors.New("reported")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		if !errors.Is(err, errReported) {
			report(ui.New(os.Stderr), err)
		}
		os.Exit(1)
	}
}

// report prints err, one line for each of the problems it joins (every
// answer that breaks its rule, with --no-input).
func report(out ui.Printer, err error) {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range joined.Unwrap() {
			report(out, e)
		}
		return
	}
	out.Fail("%v", err)
}

// options are the flags: where things go, and how much to ask.
type options struct {
	ops       string
	noInput   bool
	plan      bool
	overwrite bool
}

// draft is the answers as given so far: the numbers are still text, as typed
// in a form or a flag, until they are parsed.
type draft struct {
	newdevbox.Answers
	dataGB, budget string
}

// answers parses the numbers and checks every answer, reporting all that are
// wrong at once. A number that doesn't parse keeps its default in a, so Check
// doesn't report it a second time.
func (d draft) answers() (newdevbox.Answers, error) {
	a := d.Answers
	var errs []error
	if n, err := newdevbox.ParseDataVolumeGB(d.dataGB); err != nil {
		errs = append(errs, fmt.Errorf("data disk: %w", err))
	} else {
		a.DataVolumeGB = n
	}
	if n, err := newdevbox.ParseBudgetUSD(d.budget); err != nil {
		errs = append(errs, fmt.Errorf("budget: %w", err))
	} else {
		a.BudgetUSD = n
	}
	return a, errors.Join(append([]error{a.Check()}, errs...)...)
}

func run(ctx context.Context, args []string) error {
	opts, d, err := parseFlags(args, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	repo, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(repo, "infra", "variables.tf")); err != nil {
		return errors.New("run it from the dsbox repository: just new-devbox")
	}
	var q questions = forms{}
	if opts.noInput {
		q = flagAnswers{opts}
	}
	s := setup{
		d:     d,
		q:     q,
		out:   ui.New(os.Stdout),
		infra: infra{repo: repo, ops: opts.ops},
	}
	return s.run(ctx)
}

func parseFlags(args []string, stderr io.Writer) (options, draft, error) {
	defaults := newdevbox.Defaults()
	d := draft{Answers: defaults}
	opts := options{}

	fs := flag.NewFlagSet("new-devbox", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "just new-devbox [flags]: describe a new devbox, write its tfvars, plan it, and apply it after a yes.")
		fmt.Fprintln(stderr, "Without --no-input it asks for each answer; the flags fill them in beforehand.")
		fs.PrintDefaults()
	}
	fs.StringVar(&opts.ops, "ops", defaultOps(), "the private ops folder (just passes $DEVBOX_OPS, or .ops)")
	fs.BoolVar(&opts.noInput, "no-input", false, "ask nothing: the flags are the answers (for scripts and tests); never applies")
	fs.BoolVar(&opts.plan, "plan", false, "with --no-input: run just infra-init when needed, then just infra-plan")
	fs.BoolVar(&opts.overwrite, "overwrite", false, "with --no-input: replace an existing tfvars file")
	fs.StringVar(&d.Name, "name", "", "the devbox's name: its tfvars file and OpenTofu workspace")
	fs.StringVar(&d.Owner, "owner", "", "the developer's Linux user name")
	fs.StringVar(&d.Profile, "profile", os.Getenv("AWS_PROFILE"), "the AWS CLI profile")
	fs.StringVar(&d.Region, "region", "", "the AWS region (default: the profile's)")
	fs.StringVar(&d.AlertEmail, "email", "", "where budget alerts go")
	fs.StringVar(&d.InstanceType, "instance-type", defaults.InstanceType, "the EC2 instance type")
	fs.StringVar(&d.dataGB, "data-gb", strconv.Itoa(defaults.DataVolumeGB), "the data disk in GiB")
	fs.StringVar(&d.budget, "budget", strconv.Itoa(defaults.BudgetUSD), "the monthly budget alert in US dollars")
	features := fs.String("features", featureList(defaults.Features),
		"the features on, comma-separated, or none; of "+featureList(allFeatures()))
	fs.StringVar(&d.AgentVPCCIDR, "agent-vpc-cidr", defaults.AgentVPCCIDR, "the agents' VPC range, with agent-cloud")

	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return opts, d, err
	}
	if err != nil {
		return opts, d, errReported // flag has printed the problem and the usage
	}
	if fs.NArg() > 0 {
		return opts, d, fmt.Errorf("unexpected argument %q; every answer is a flag (just new-devbox --help)", fs.Arg(0))
	}
	if d.Features, err = newdevbox.ParseFeatures(*features); err != nil {
		return opts, d, fmt.Errorf("features: %w", err)
	}
	return opts, d, nil
}

func allFeatures() []newdevbox.Feature {
	fs := make([]newdevbox.Feature, len(newdevbox.Catalog))
	for i, fi := range newdevbox.Catalog {
		fs[i] = fi.Feature
	}
	return fs
}

// featureList writes features the way --features takes them.
func featureList(fs []newdevbox.Feature) string {
	names := make([]string, len(fs))
	for i, f := range fs {
		names[i] = string(f)
	}
	return strings.Join(names, ",")
}

// defaultOps is the justfile's ops folder, for when this runs without just.
func defaultOps() string {
	if ops := os.Getenv("DEVBOX_OPS"); ops != "" {
		return ops
	}
	wd, _ := os.Getwd()
	return filepath.Join(wd, ".ops")
}
