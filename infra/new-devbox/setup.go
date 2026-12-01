package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

// setup is one run of new-devbox, from the first question to the apply.
type setup struct {
	d     draft
	q     questions
	out   ui.Printer
	infra infra
}

func (s *setup) run(ctx context.Context) error {
	if err := s.q.machine(ctx, &s.d); err != nil {
		return err
	}
	path := s.infra.tfvarsPath(s.d.Name)
	replace, err := s.mayWrite(ctx, path)
	if err != nil {
		return err
	}
	if err := s.q.aws(ctx, &s.d, loadProfiles()); err != nil {
		return err
	}
	if err := s.checkAccount(ctx); err != nil {
		return err
	}
	if err := s.q.details(ctx, &s.d); err != nil {
		return err
	}
	a, err := s.d.answers()
	if err != nil {
		return err
	}

	s.describe(a, path)
	ok, err := s.q.write(ctx, path)
	if err != nil {
		return err
	}
	if !ok {
		s.out.Text("Nothing written.")
		return nil
	}
	if err := writeFile(path, newdevbox.TFVars(a), replace); err != nil {
		return err
	}
	s.out.OK("Wrote %s", path)
	return s.planAndApply(ctx, a)
}

// mayWrite reports whether path may be written, and whether that replaces a
// file: an existing one is only replaced when the operator says so.
func (s *setup) mayWrite(ctx context.Context, path string) (replace bool, err error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	ok, err := s.q.overwrite(ctx, path)
	if err != nil {
		return false, err
	}
	if !ok {
		s.out.Fail("%s already exists; it was left as it is", path)
		s.out.Hint("pick another name, or edit that file by hand; to replace it, say yes (with --no-input, add --overwrite)")
		return false, errReported
	}
	return true, nil
}

// checkAccount finds the account the profile reaches, which becomes
// expected_account_id, and stops with the fix when the profile doesn't work.
func (s *setup) checkAccount(ctx context.Context) error {
	account, err := accountID(ctx, s.d.Profile, s.d.Region)
	if err != nil {
		if errors.Is(err, errNoAWSCLI) {
			return err
		}
		s.out.Fail("The AWS profile %s doesn't work: %v", s.d.Profile, err)
		s.out.Hint("%s", profileFix(s.d.Profile, loadProfiles()))
		return errReported
	}
	s.d.AccountID = account
	s.out.OK("The profile %s reaches AWS account %s", s.d.Profile, account)
	return nil
}

// describe prints the answers before anything is written.
func (s *setup) describe(a newdevbox.Answers, path string) {
	s.out.Title("The devbox %s", a.Name)
	rows := [][2]string{
		{"File", path},
		{"Developer", a.Owner},
		{"AWS", fmt.Sprintf("profile %s, account %s, %s", a.Profile, a.AccountID, a.Region)},
		{"Alerts", fmt.Sprintf("%s, at a budget of $%d a month", a.AlertEmail, a.BudgetUSD)},
		{"Size", fmt.Sprintf("%s, %d GiB data disk", a.InstanceType, a.DataVolumeGB)},
		{"Features on", featureTitles(a.Features, true)},
		{"Features off", featureTitles(a.Features, false)},
	}
	if newdevbox.Has(a.Features, newdevbox.AgentCloud) {
		rows = append(rows, [2]string{"Agents' VPC", a.AgentVPCCIDR})
	}
	for _, r := range rows {
		s.out.Text("  %-13s %s", r[0], r[1])
	}
}

// featureTitles lists the titles of the features that are on (or off).
func featureTitles(fs []newdevbox.Feature, on bool) string {
	var titles []string
	for _, fi := range newdevbox.Catalog {
		if newdevbox.Has(fs, fi.Feature) == on {
			titles = append(titles, fi.Title)
		}
	}
	if len(titles) == 0 {
		return "none"
	}
	return strings.Join(titles, ", ")
}

// planAndApply offers the plan, which only reads AWS, and then the apply,
// which creates what is billed.
func (s *setup) planAndApply(ctx context.Context, a newdevbox.Answers) error {
	initNeeded := s.infra.initNeeded()
	ok, err := s.q.plan(ctx, a.Name, initNeeded)
	if err != nil {
		return err
	}
	if !ok {
		s.nextSteps(a.Name, false)
		return nil
	}
	if initNeeded {
		s.out.Text("Running just infra-init…")
		if err := s.infra.init(ctx); err != nil {
			return err
		}
	}
	s.out.Text("Running just infra-plan %s (reads AWS, creates nothing)…", a.Name)
	plan, err := s.infra.plan(ctx, a.Name)
	if err != nil {
		return err
	}
	s.showPlan(a.Name, plan)

	ok, err = s.q.apply(ctx, a, plan)
	if err != nil {
		return err
	}
	if !ok {
		s.nextSteps(a.Name, true)
		return nil
	}
	if err := s.infra.apply(ctx, a.Name); err != nil {
		return err
	}
	s.out.OK("The devbox %s exists. Next, provision it: docs/operator-guide.md, \"3. Provision\"", a.Name)
	return nil
}

func (s *setup) showPlan(name string, p newdevbox.Plan) {
	s.out.Title("Plan: %d to create, %d to change, %d to replace, %d to delete",
		len(p.Create), len(p.Update), len(p.Replace), len(p.Delete))
	groups := []struct {
		sign  string
		addrs []string
	}{{"+", p.Create}, {"~", p.Update}, {"-/+", p.Replace}, {"-", p.Delete}}
	for _, g := range groups {
		for _, addr := range g.addrs {
			s.out.Text("  %s %s", g.sign, addr)
		}
	}
	s.out.Hint("the whole plan: cd infra && tofu show %s", s.infra.planPath(name))
	if p.Destructive() {
		s.out.Warn("This plan deletes or replaces something. A new devbox's plan never should: check the name and the ops folder")
	}
}

// nextSteps says what is left to run by hand, once the operator stops.
func (s *setup) nextSteps(name string, planned bool) {
	if !planned {
		s.out.Hint("plan it: just infra-init (once per checkout), then just infra-plan %s", name)
	}
	s.out.Hint("create it: just infra-apply %s (creates billable resources)", name)
}
