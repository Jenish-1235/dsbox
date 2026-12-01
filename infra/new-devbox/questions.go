package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
)

// questions are the points where new-devbox needs the operator: forms asks
// them on the terminal, and flagAnswers takes the flags as the answers.
type questions interface {
	// machine fills in the devbox's name and the developer's user name.
	machine(ctx context.Context, d *draft) error
	// overwrite says whether to replace the existing tfvars file at path.
	overwrite(ctx context.Context, path string) (bool, error)
	// aws fills in the profile, from those the operator's files list, and
	// the region.
	aws(ctx context.Context, d *draft, profiles []newdevbox.Profile) error
	// details fills in the email, size, budget and features.
	details(ctx context.Context, d *draft) error
	// write says whether to write the tfvars file at path.
	write(ctx context.Context, path string) (bool, error)
	// plan says whether to plan the devbox now, running infra-init first
	// when initNeeded.
	plan(ctx context.Context, name string, initNeeded bool) (bool, error)
	// apply says whether to create the devbox: it costs money.
	apply(ctx context.Context, a newdevbox.Answers, p newdevbox.Plan) (bool, error)
}

// flagAnswers answers from the flags (--no-input), without a terminal.
type flagAnswers struct{ opts options }

// machine checks every answer at once, before anything reaches AWS, so a
// script learns all its mistakes in one run.
func (flagAnswers) machine(_ context.Context, d *draft) error {
	profiles := loadProfiles()
	if d.Region == "" {
		d.Region = profileRegion(profiles, d.Profile)
	}
	_, err := d.answers()
	// The region defaults to the profile's, so a profile that isn't there
	// would otherwise show only as a missing region. "default" can come from
	// environment variables alone, so it is left to the account check.
	if _, known := findProfile(profiles, d.Profile); !known && d.Profile != "" && d.Profile != "default" {
		missing := fmt.Errorf("profile: no profile %s in ~/.aws/config or ~/.aws/credentials (aws configure --profile %s for access keys, or aws configure sso)", d.Profile, d.Profile)
		err = errors.Join(missing, err)
	}
	return err
}

func (f flagAnswers) overwrite(context.Context, string) (bool, error) {
	return f.opts.overwrite, nil
}

func (flagAnswers) aws(context.Context, *draft, []newdevbox.Profile) error { return nil }

func (flagAnswers) details(context.Context, *draft) error { return nil }

func (flagAnswers) write(context.Context, string) (bool, error) { return true, nil }

func (f flagAnswers) plan(context.Context, string, bool) (bool, error) {
	return f.opts.plan, nil
}

// apply is always no: creating billable resources takes a person's yes.
func (flagAnswers) apply(context.Context, newdevbox.Answers, newdevbox.Plan) (bool, error) {
	return false, nil
}
