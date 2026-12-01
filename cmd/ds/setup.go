package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"charm.land/huh/v2"

	"github.com/Jenish-1235/dsbox/internal/layout"
	"github.com/Jenish-1235/dsbox/internal/newdevbox"
	"github.com/Jenish-1235/dsbox/internal/notify"
	"github.com/Jenish-1235/dsbox/internal/setup"
	"github.com/Jenish-1235/dsbox/internal/sysexec"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

// cavesService is the user service that runs caves serve.
const cavesService = "caves-serve.service"

// errSetupStopped is Ctrl-C in one of ds setup's questions: it stops
// there and still shows what was done.
var errSetupStopped = errors.New("stopped")

// setupRun is one run of ds setup: where things are and where it prints.
type setupRun struct {
	l   layout.Layout
	out ui.Printer
}

// runSetup handles ds setup [step]: the sign-ins and set-up for the features
// this devbox has, or the one step named. It can be run again at any time;
// what is set up already is said and skipped.
func runSetup(ctx context.Context, l layout.Layout, args []string, out ui.Printer) error {
	if len(args) > 1 {
		return fmt.Errorf("ds setup takes at most one step, got %q", strings.Join(args, " "))
	}
	var only setup.Step
	if len(args) == 1 {
		s, err := setup.StepNamed(args[0])
		if err != nil {
			return err
		}
		only = s
	}
	if !interactive() {
		return errors.New("ds setup asks questions: run it in a terminal")
	}
	r := setupRun{l: l, out: out}
	on, err := r.features(ctx, only)
	if err != nil {
		return r.stopped(err, nil)
	}
	steps := setup.Plan(on, only)
	// Whatever happens next, the shell needn't suggest ds setup any more.
	if err := markSetupSuggested(l); err != nil {
		out.Warn("Couldn't note that ds setup ran: %v", err)
	}
	var results []setup.Result
	for _, s := range steps {
		out.Text("")
		out.Title("%s", s.Title())
		rs, err := r.step(ctx, s)
		results = append(results, rs...)
		if err != nil {
			return r.stopped(err, results)
		}
	}
	if err := r.recordNamed(on, only); err != nil {
		out.Warn("%v", err)
	}
	r.summary(results)
	return nil
}

// stopped shows what was done before a question was left with
// Ctrl-C; any other error is returned as it is.
func (r setupRun) stopped(err error, results []setup.Result) error {
	if !errors.Is(err, errSetupStopped) {
		return err
	}
	r.out.Text("")
	r.out.Warn("Stopped; nothing more was done.")
	if len(results) > 0 {
		r.summary(results)
	}
	return errReported
}

// features returns the features this devbox has. When it doesn't say (a
// devbox made before just new-devbox), ds setup asks, unless one step was
// named, and remembers the answer so it isn't asked again.
func (r setupRun) features(ctx context.Context, only setup.Step) ([]newdevbox.Feature, error) {
	found, err := setup.ReadFeatures(r.l.FeaturesFile(), r.l.AddedFeaturesFile())
	if err != nil {
		return nil, err
	}
	if len(found.Unknown) > 0 {
		r.out.Warn("Left out %s: this ds doesn't know them yet (ds update)", strings.Join(found.Unknown, ", "))
	}
	if found.Known || only != "" {
		return found.On, nil
	}
	chosen, err := askFeatures(ctx, r.l)
	if err != nil {
		return nil, err
	}
	if err := setup.AddFeatures(r.l.AddedFeaturesFile(), chosen...); err != nil {
		r.out.Warn("Couldn't remember the choice, so ds setup will ask again: %v", err)
	}
	return chosen, nil
}

// recordNamed remembers a feature set up by name (ds setup caves) when the
// devbox wasn't made with it, so ds doctor checks it from now on.
func (r setupRun) recordNamed(on []newdevbox.Feature, only setup.Step) error {
	f, ok := only.Feature()
	if only == "" || !ok || only.ReportOnly() || newdevbox.Has(on, f) {
		return nil
	}
	return setup.AddFeatures(r.l.AddedFeaturesFile(), f)
}

// step runs one step and returns what came of it.
func (r setupRun) step(ctx context.Context, s setup.Step) ([]setup.Result, error) {
	switch s {
	case setup.GitHub:
		res, err := r.login(ctx, s, "gh")
		return []setup.Result{res}, err
	case setup.GitLab:
		res, err := r.login(ctx, s, "glab")
		return []setup.Result{res}, err
	case setup.Caves:
		return r.caves(ctx)
	case setup.Pushes:
		res, err := r.pushes(ctx)
		return []setup.Result{res}, err
	case setup.ADLC:
		return []setup.Result{r.adlc()}, nil
	case setup.AgentCloud:
		return []setup.Result{r.agentCloud(ctx)}, nil
	case setup.DeployPreviews:
		return []setup.Result{r.deployPreviews(ctx)}, nil
	}
	return nil, fmt.Errorf("no step %q", s)
}

// login signs in to GitHub or GitLab with its CLI (gh or glab), unless it
// is signed in already. The person finishes the sign-in in the browser.
func (r setupRun) login(ctx context.Context, s setup.Step, cli string) (setup.Result, error) {
	res := setup.Result{Name: s.Title() + " sign-in", Step: s}
	if !sysexec.Exists(cli) {
		r.out.Fail("%s isn't installed", cli)
		r.out.Hint("ds doctor says how to install it")
		return done(res, setup.Failed, cli+" isn't installed"), nil
	}
	if signedIn(ctx, cli) {
		r.out.OK("Signed in (%s auth status)", cli)
		return done(res, setup.Done, "signed in"), nil
	}
	yes, err := confirm(ctx, "Sign in to "+s.Title()+" now?",
		"Runs "+cli+" auth login: it shows a code to enter in the browser.", true)
	if err != nil || !yes {
		return r.skip(res, "signed out"), err
	}
	if err := sysexec.Interactive(ctx, cli, "auth", "login"); err != nil {
		r.out.Fail("%v", err)
	}
	if !signedIn(ctx, cli) {
		return done(res, setup.Failed, "still signed out"), nil
	}
	r.out.OK("Signed in")
	return done(res, setup.Done, "signed in"), nil
}

// signedIn reports whether cli (gh or glab) has a working sign-in.
func signedIn(ctx context.Context, cli string) bool {
	_, err := sysexec.Output(ctx, "", cli, "auth", "status")
	return err == nil
}

// caves has caves installed if it isn't, then offers the model sign-in.
func (r setupRun) caves(ctx context.Context) ([]setup.Result, error) {
	install := r.installCaves(ctx)
	signIn, err := r.modelSignIn(ctx)
	return []setup.Result{install, signIn}, err
}

// installCaves starts caves' install in the background when caves isn't
// installed: it needs nobody, so nothing is asked, and the steps after it
// go on while it builds.
func (r setupRun) installCaves(ctx context.Context) setup.Result {
	res := setup.Result{Name: "caves install", Step: setup.Caves}
	if cavesInstalled(r.l) {
		r.out.OK("caves is installed (devbox-caves install updates it)")
		return done(res, setup.Done, "installed")
	}
	devboxCaves := filepath.Join(r.l.Bin(), "devbox-caves")
	if !exists(devboxCaves) {
		r.out.Fail("%s is missing", r.l.Pretty(devboxCaves))
		r.out.Hint("ds update installs it")
		return done(res, setup.Failed, "devbox-caves is missing")
	}
	switch bg := backgroundInstall(ctx); {
	case bg.Running:
		r.out.OK("caves is being installed in the background, since %s", bg.At)
		r.out.Hint("%s follows it; ds status says when it's done", followInstall)
		return done(res, setup.Done, "installing in the background")
	case bg.Failed:
		r.out.Warn("The last install failed at %s (journalctl --user -u caves-install); trying again", bg.At)
	}
	if err := sysexec.Run(ctx, "", os.Stdout, os.Stderr, devboxCaves, "install", "--background"); err != nil {
		r.out.Fail("%v", err)
		return done(res, setup.Failed, "the install didn't start")
	}
	return done(res, setup.Done, "installing in the background")
}

// Answers to the model sign-in question.
const (
	signInKey   = "key"
	signInLater = "later"
)

// signInLaterHint is how to sign caves in to a model without ds setup.
const signInLaterHint = "later: ds setup caves, or /login in caves (a Claude or ChatGPT subscription in the browser, or a key)"

// modelSignIn offers to save an API key for caves, which runs no agent
// without a model. The key goes only to a file the developer alone can read;
// it is never printed, logged or put on a command line.
func (r setupRun) modelSignIn(ctx context.Context) (setup.Result, error) {
	res := setup.Result{Name: "caves model sign-in", Step: setup.Caves}
	path := r.l.CavesSecretsFile()
	saved, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return done(res, setup.Failed, err.Error()), nil
	}
	have := r.reportSignIns(saved)

	title, answer := "Sign caves in to a model", signInKey
	if have {
		title, answer = "Add or replace a key for caves?", signInLater
	}
	err = ask(ctx, huh.NewSelect[string]().
		Title(title).
		Description("caves needs a model to run agents. A key typed here is kept in\n"+r.l.Pretty(path)+", which only you can read.").
		Options(
			huh.NewOption("Type an API key now", signInKey),
			huh.NewOption("Later", signInLater),
		).
		Value(&answer))
	if err != nil || answer == signInLater {
		if have {
			return done(res, setup.Done, "kept as it was"), err
		}
		res = r.skip(res, "no model yet")
		r.out.Hint("%s", signInLaterHint)
		return res, err
	}

	p, key, err := askKey(ctx)
	if err != nil {
		return r.skip(res, "no key typed"), err
	}
	if err := setup.WriteSecrets(path, setup.WithKey(saved, p.EnvVar, key)); err != nil {
		r.out.Fail("%v", err)
		return done(res, setup.Failed, "the key wasn't saved"), nil
	}
	r.out.OK("Saved the %s key in %s (only you can read it)", p.Title, r.l.Pretty(path))
	return done(res, setup.Done, p.Title+" key saved"), r.offerRestart(ctx)
}

// reportSignIns says which model sign-ins caves has, by provider name only,
// and whether there are any.
func (r setupRun) reportSignIns(saved []byte) bool {
	var titles []string
	for _, name := range setup.SavedKeys(saved) {
		if p, ok := setup.ProviderFor(name); ok {
			titles = append(titles, p.Title)
		} else {
			titles = append(titles, name)
		}
	}
	if len(titles) > 0 {
		r.out.OK("Keys saved for caves: %s", strings.Join(titles, ", "))
	}
	// caves' own sign-ins (/login): a subscription or a key it keeps itself.
	auth := filepath.Join(r.l.Home, ".caves", "auth.json")
	own := exists(auth)
	if own {
		r.out.OK("caves has sign-ins of its own in %s", r.l.Pretty(auth))
	}
	return len(titles) > 0 || own
}

// askKey asks for the provider and its key. The key is typed hidden, and
// a wrong one is explained without being shown.
func askKey(ctx context.Context) (setup.Provider, string, error) {
	options := make([]huh.Option[string], len(setup.Providers))
	for i, p := range setup.Providers {
		options[i] = huh.NewOption(p.Title, p.EnvVar)
	}
	envVar, key := setup.Providers[0].EnvVar, ""
	err := ask(ctx,
		huh.NewSelect[string]().Title("Provider").Options(options...).Value(&envVar),
		huh.NewInput().
			Title("API key").
			DescriptionFunc(func() string { return "Kept as " + envVar + "; it isn't shown as you type or paste." }, &envVar).
			EchoMode(huh.EchoModePassword).
			Validate(setup.CheckKey).
			Value(&key))
	p, _ := setup.ProviderFor(envVar)
	return p, key, err
}

// offerRestart restarts caves so it reads the new key, but only if the
// developer agrees: a restart stops the agents running now.
func (r setupRun) offerRestart(ctx context.Context) error {
	if _, err := sysexec.UserSystemctl(ctx, "is-active", "--quiet", cavesService); err != nil {
		r.out.Text("caves reads the key when it starts.")
		return nil
	}
	yes, err := confirm(ctx, "Restart caves now so it uses the key?",
		"Agents running in caves now are stopped.", false)
	if err != nil || !yes {
		r.out.Hint("caves uses the key from its next start: systemctl --user restart caves-serve")
		return err
	}
	if _, err := sysexec.UserSystemctl(ctx, "restart", cavesService); err != nil {
		r.out.Warn("Couldn't restart caves: %v", err)
		return nil
	}
	r.out.OK("Restarted caves")
	return nil
}

// pushes turns phone pushes on with ds notify setup, unless they are on.
func (r setupRun) pushes(ctx context.Context) (setup.Result, error) {
	res := setup.Result{Name: setup.Pushes.Title(), Step: setup.Pushes}
	switch _, on, err := notify.LoadTopic(r.l.NotifyTopicFile()); {
	case err != nil:
		r.out.Fail("%v", err)
		r.out.Hint("ds notify off && ds notify setup")
		return done(res, setup.Failed, "the topic file can't be read"), nil
	case on:
		r.out.OK("On (ds notify setup shows how to subscribe again)")
		return done(res, setup.Done, "on"), nil
	}
	yes, err := confirm(ctx, "Turn on phone pushes now?",
		"ds notify setup: a private ntfy topic, a QR code for the ntfy app, and a test push.", true)
	if err != nil || !yes {
		return r.skip(res, "off"), err
	}
	r.out.Text("")
	if err := notifySetup(ctx, r.l, r.out); err != nil {
		return done(res, setup.Failed, "the test push didn't go out"), nil
	}
	return done(res, setup.Done, "on"), nil
}

// adlc checks that ADLC's rules, skills and templates are there; provision
// clones them, so there is nothing to ask.
func (r setupRun) adlc() setup.Result {
	res := setup.Result{Name: setup.ADLC.Title(), Step: setup.ADLC}
	dir := filepath.Join(r.l.Root, "adlc")
	if !exists(dir) {
		r.out.Fail("%s is missing", r.l.Pretty(dir))
		r.out.Hint("~/.devbox/src/provision/user.sh clones it")
		return done(res, setup.Failed, "missing")
	}
	r.out.OK("Rules, skills and templates in %s", r.l.Pretty(dir))
	return done(res, setup.Done, "in "+r.l.Pretty(dir))
}

// agentCloud reports whether caves gives agents AWS: devbox-caves passes the
// agent roles only once it has checked they can be assumed from here.
func (r setupRun) agentCloud(ctx context.Context) setup.Result {
	res := setup.Result{Name: setup.AgentCloud.Title(), Step: setup.AgentCloud}
	devboxCaves := filepath.Join(r.l.Bin(), "devbox-caves")
	if !exists(devboxCaves) {
		r.out.Fail("%s is missing", r.l.Pretty(devboxCaves))
		r.out.Hint("ds update installs it")
		return done(res, setup.Failed, "devbox-caves is missing")
	}
	r.out.Text("%s", r.out.Dim("Checking the agent roles can be assumed from this machine…"))
	flags, err := sysexec.Output(ctx, "", devboxCaves, "aws-flags")
	role, region := flagValue(flags, "--aws-sandbox-role"), flagValue(flags, "--aws-region")
	if err != nil || role == "" {
		r.out.Fail("caves runs agents without AWS: the agent roles can't be assumed from here")
		r.out.Hint("the operator applies agent_cloud = true for this devbox (just new-devbox), then systemctl --user restart caves-serve")
		return done(res, setup.Failed, "agent roles not reachable")
	}
	r.out.OK("caves gives each agent its own AWS session: %s, in %s", role, region)
	return done(res, setup.Done, "agent roles in "+region)
}

// flagValue returns the value after flag in devbox-caves' one-per-line
// flags, or "".
func flagValue(lines, flag string) string {
	fields := strings.Fields(lines)
	for i, f := range fields[:max(len(fields)-1, 0)] {
		if f == flag {
			return fields[i+1]
		}
	}
	return ""
}

// deployPreviews only reports: previews are infrastructure made with the
// machine (infra/previews.tf), and caves deploys them once devbox-caves
// passes it the teardown role and ADLC's module.
func (r setupRun) deployPreviews(ctx context.Context) setup.Result {
	res := setup.Result{Name: setup.DeployPreviews.Title(), Step: setup.DeployPreviews}
	devboxCaves := filepath.Join(r.l.Bin(), "devbox-caves")
	if !exists(devboxCaves) {
		r.out.Fail("%s is missing", r.l.Pretty(devboxCaves))
		r.out.Hint("ds update installs it")
		return done(res, setup.Failed, "devbox-caves is missing")
	}
	flags, err := sysexec.Output(ctx, "", devboxCaves, "aws-flags")
	if err != nil || flagValue(flags, "--aws-preview-role") == "" {
		r.out.Fail("caves deploys no previews: the teardown role can't be assumed from here, or ADLC has no fargate-preview module")
		r.out.Hint("the operator adds deploy-previews to features (with agent_cloud = true) and applies it; ds update brings ADLC up to date; then systemctl --user restart caves-serve")
		return done(res, setup.Failed, "previews not set up")
	}
	r.out.OK("caves deploys previews, and removes them with %s", flagValue(flags, "--aws-preview-role"))
	return done(res, setup.Done, "previews with the machine")
}

// summary lists what is set up, what was left for later, and what failed,
// each with the command that comes back to it.
func (r setupRun) summary(results []setup.Result) {
	r.out.Text("")
	r.out.Title("Summary")
	again := false
	for _, res := range results {
		line := res.Name + r.out.Dim(" · "+res.Detail)
		switch res.Status {
		case setup.Done:
			r.out.OK("%s", line)
		case setup.Skipped:
			r.out.Warn("%s", line+r.out.Dim(" → ds setup "+string(res.Step)))
			again = true
		case setup.Failed:
			r.out.Fail("%s", line+r.out.Dim(" → ds setup "+string(res.Step)))
			again = true
		}
	}
	if again {
		r.out.Hint("ds setup <step> comes back to one; ds setup runs them all again")
	}
}

// setupNotice suggests ds setup in a new terminal, once, on a devbox made
// with just new-devbox: older devboxes were set up by hand already.
func setupNotice(l layout.Layout, out ui.Printer) {
	if !exists(l.FeaturesFile()) || exists(l.SetupSuggestedFile()) {
		return
	}
	out.Up("New devbox: ds setup signs you in and sets up its features")
	_ = markSetupSuggested(l) // at worst it is suggested again next time
}

func markSetupSuggested(l layout.Layout) error {
	if err := os.MkdirAll(l.StateDir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(l.SetupSuggestedFile(), nil, 0o644)
}

// askFeatures asks which features to set up on a devbox that doesn't say,
// with the defaults just new-devbox has.
func askFeatures(ctx context.Context, l layout.Layout) ([]newdevbox.Feature, error) {
	choosable := setup.Choosable()
	width := 0
	for _, fi := range choosable {
		width = max(width, len(fi.Title))
	}
	options := make([]huh.Option[newdevbox.Feature], len(choosable))
	var chosen []newdevbox.Feature
	for i, fi := range choosable {
		options[i] = huh.NewOption(fmt.Sprintf("%-*s  %s", width, fi.Title, fi.Line), fi.Feature)
		if fi.On {
			chosen = append(chosen, fi.Feature)
		}
	}
	err := ask(ctx, huh.NewMultiSelect[newdevbox.Feature]().
		Title("What should ds setup set up?").
		Description(l.FeaturesFile()+" doesn't exist: this devbox was made before\n"+
			"just new-devbox. GitHub is always set up; agent cloud access and deploy\n"+
			"previews come with the machine.").
		Options(options...).
		Height(len(options)+5).
		Value(&chosen))
	return newdevbox.InCatalogOrder(chosen), err
}

func ask(ctx context.Context, fields ...huh.Field) error {
	err := huh.NewForm(huh.NewGroup(fields...)).RunWithContext(ctx)
	if errors.Is(err, huh.ErrUserAborted) {
		return errSetupStopped
	}
	return err
}

// confirm asks a yes-or-no question; yes is the answer when the person just
// presses Enter.
func confirm(ctx context.Context, title, description string, yes bool) (bool, error) {
	err := ask(ctx, huh.NewConfirm().Title(title).Description(description).Value(&yes))
	return yes, err
}

// skip notes a part left for later, under the question just answered (the
// form clears itself once answered).
func (r setupRun) skip(res setup.Result, detail string) setup.Result {
	r.out.Warn("%s: left for later (ds setup %s)", res.Name, res.Step)
	return done(res, setup.Skipped, detail)
}

func done(res setup.Result, status setup.Status, detail string) setup.Result {
	res.Status, res.Detail = status, detail
	return res
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
