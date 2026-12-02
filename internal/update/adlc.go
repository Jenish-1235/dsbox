package update

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// adlcFetchTimeout bounds the fetch of ADLC, so an unreachable origin
// can't hold up ds update for long.
const adlcFetchTimeout = 60 * time.Second

// ADLC brings the ADLC clone (~/.devbox/adlc: the agent rules, skills and
// templates; provision's user.sh clones it) up to date by fast-forwarding
// the branch it is on to that branch on origin. It never discards anything:
// with commits of the developer's own, a detached HEAD, or uncommitted
// changes the update would overwrite, it leaves the clone as it is and says
// why. It reports rather than fails, so ADLC never stops an update.
func (u Updater) ADLC(ctx context.Context) {
	dir := filepath.Join(u.Layout.Root, "adlc")
	if !exists(filepath.Join(dir, ".git")) {
		return // not cloned: provision's user.sh clones it
	}
	at := u.Layout.Pretty(dir)
	branch, err := git(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		u.Out.Warn("ADLC in %s is not on a branch; left as it is", at)
		u.Out.Hint("git -C %s switch main, then ds update", at)
		return
	}
	fetchCtx, cancel := context.WithTimeout(ctx, adlcFetchTimeout)
	defer cancel()
	if err := gitNoPrompt(fetchCtx, dir, "fetch", "--quiet", "origin", branch); err != nil {
		u.Out.Warn("couldn't fetch ADLC's %s, so it stays as it is: %v", branch, err)
		return
	}
	head, err := git(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		u.Out.Warn("ADLC in %s: %v", at, err)
		return
	}
	there, err := git(ctx, dir, "rev-parse", "FETCH_HEAD^{commit}")
	if err != nil {
		u.Out.Warn("ADLC in %s: %v", at, err)
		return
	}
	switch {
	case head == there:
		u.Out.OK("ADLC up to date (%s, %s)", branch, short(head))
		return
	case isAncestor(ctx, dir, there, head):
		u.Out.OK("ADLC up to date, with commits of yours not on origin/%s", branch)
		return
	case !isAncestor(ctx, dir, head, there):
		u.Out.Warn("ADLC has commits of yours that origin/%s doesn't; not updated", branch)
		u.Out.Hint("git -C %s pull --rebase, then ds update", at)
		return
	}
	// Uncommitted changes stay; git refuses if the update would overwrite one.
	if err := gitNoPrompt(ctx, dir, "merge", "--ff-only", "--quiet", there); err != nil {
		u.Out.Warn("couldn't fast-forward ADLC to origin/%s: %v", branch, err)
		u.Out.Hint("your changes in %s are kept: commit or stash them, then ds update", at)
		return
	}
	u.Out.OK("ADLC updated %s → %s (%s)", short(head), short(there), branch)
}

func isAncestor(ctx context.Context, dir, ancestor, of string) bool {
	_, err := git(ctx, dir, "merge-base", "--is-ancestor", ancestor, of)
	return err == nil
}

// gitNoPrompt runs git without ever asking for a password (nobody may be
// there to answer: a fetch that needs one fails instead), and fails with
// git's own first line, which says more than its exit status.
func gitNoPrompt(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if msg := strings.TrimSpace(string(out)); err != nil && msg != "" {
		first, _, _ := strings.Cut(msg, "\n")
		return errors.New(strings.TrimPrefix(strings.TrimPrefix(first, "fatal: "), "error: "))
	}
	return err
}
