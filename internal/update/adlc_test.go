package update

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jenish-1235/dsbox/internal/ui"
)

// adlcFixture adds an ADLC origin and its clone in ~/.devbox/adlc, as
// provision's user.sh makes it, to f.
type adlcFixture struct {
	*fixture
	origin, clone string
	out           *bytes.Buffer
}

func newADLCFixture(t *testing.T) *adlcFixture {
	t.Helper()
	f := newFixture(t)
	a := &adlcFixture{fixture: f, origin: filepath.Join(filepath.Dir(f.origin), "adlc-origin"),
		clone: filepath.Join(f.l.Root, "adlc"), out: &bytes.Buffer{}}
	f.git(filepath.Dir(f.origin), "init", "--quiet", "-b", "main", a.origin)
	a.commitRule("rule one\n")
	f.git(f.l.Root, "clone", "--quiet", "--branch", "main", a.origin, a.clone)
	f.u.Out = ui.Plain(a.out)
	return a
}

// commitRule changes rules.md on ADLC's origin and returns the commit.
func (a *adlcFixture) commitRule(content string) string {
	a.t.Helper()
	if err := os.WriteFile(filepath.Join(a.origin, "rules.md"), []byte(content), 0o644); err != nil {
		a.t.Fatal(err)
	}
	a.git(a.origin, "add", "-A")
	a.git(a.origin, "commit", "--quiet", "-m", "rules: "+strings.TrimSpace(content))
	return a.git(a.origin, "rev-parse", "HEAD")
}

func (a *adlcFixture) head() string { return a.git(a.clone, "rev-parse", "HEAD") }

func (a *adlcFixture) update() {
	a.t.Helper()
	if err := a.u.Update(a.t.Context(), ""); err != nil {
		a.t.Fatalf("Update: %v (ADLC must never fail an update)\n%s", err, a.out)
	}
}

func (a *adlcFixture) said(want string) {
	a.t.Helper()
	if !strings.Contains(a.out.String(), want) {
		a.t.Errorf("output lacks %q:\n%s", want, a.out)
	}
}

func (a *adlcFixture) rules() string {
	a.t.Helper()
	data, err := os.ReadFile(filepath.Join(a.clone, "rules.md"))
	if err != nil {
		a.t.Fatal(err)
	}
	return string(data)
}

// How keeping ADLC current can go wrong: it is left behind origin; it
// loses the developer's commits or uncommitted changes; it moves a clone
// that isn't on a branch; or an unreachable origin, or no clone at all,
// fails the update.

func TestUpdateFastForwardsADLC(t *testing.T) {
	a := newADLCFixture(t)
	before := a.head()
	want := a.commitRule("rule two\n")
	a.update()
	if got := a.head(); got != want {
		t.Errorf("ADLC at %s, want origin's %s", short(got), short(want))
	}
	a.said("ADLC updated " + short(before) + " → " + short(want))

	// Again, with nothing new: says so, changes nothing.
	a.out.Reset()
	a.update()
	a.said("ADLC up to date (main, " + short(want) + ")")
}

func TestUpdateKeepsADLCCommitsOfTheDeveloper(t *testing.T) {
	a := newADLCFixture(t)
	if err := os.WriteFile(filepath.Join(a.clone, "mine.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.git(a.clone, "add", "mine.md")
	a.git(a.clone, "commit", "--quiet", "-m", "mine")
	mine := a.head()

	// Only theirs ahead: nothing to do.
	a.update()
	a.said("ADLC up to date, with commits of yours not on origin/main")

	// Diverged: left as it is.
	a.out.Reset()
	a.commitRule("rule two\n")
	a.update()
	if got := a.head(); got != mine {
		t.Errorf("ADLC moved to %s; want it left at the developer's %s", short(got), short(mine))
	}
	a.said("ADLC has commits of yours that origin/main doesn't; not updated")
}

func TestUpdateKeepsADLCUncommittedChanges(t *testing.T) {
	a := newADLCFixture(t)
	before := a.head()
	if err := os.WriteFile(filepath.Join(a.clone, "rules.md"), []byte("edited by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The update changes the edited file: not moved, the edit kept.
	a.commitRule("rule two\n")
	a.update()
	if got := a.head(); got != before {
		t.Errorf("ADLC moved to %s over an uncommitted edit", short(got))
	}
	if got := a.rules(); got != "edited by hand\n" {
		t.Errorf("rules.md = %q, want the hand edit kept", got)
	}
	a.said("couldn't fast-forward ADLC to origin/main")
	a.said("your changes in ~/.devbox/adlc are kept")
}

func TestUpdateFastForwardsADLCAroundUnrelatedChanges(t *testing.T) {
	a := newADLCFixture(t)
	notes := filepath.Join(a.clone, "notes.md")
	if err := os.WriteFile(notes, []byte("my notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := a.commitRule("rule two\n")
	a.update()
	if got := a.head(); got != want {
		t.Errorf("ADLC at %s, want %s", short(got), short(want))
	}
	if data, err := os.ReadFile(notes); err != nil || string(data) != "my notes\n" {
		t.Errorf("notes.md = %q (%v), want it kept", data, err)
	}
}

func TestUpdateLeavesDetachedADLC(t *testing.T) {
	a := newADLCFixture(t)
	a.git(a.clone, "checkout", "--quiet", "--detach")
	before := a.head()
	a.commitRule("rule two\n")
	a.update()
	if got := a.head(); got != before {
		t.Errorf("detached ADLC moved to %s", short(got))
	}
	a.said("is not on a branch; left as it is")
}

func TestUpdateGoesOnWhenADLCOriginIsGone(t *testing.T) {
	a := newADLCFixture(t)
	before := a.head()
	if err := os.RemoveAll(a.origin); err != nil {
		t.Fatal(err)
	}
	a.update()
	if got := a.head(); got != before {
		t.Errorf("ADLC moved to %s without an origin", short(got))
	}
	a.said("couldn't fetch ADLC's main, so it stays as it is")
	if got := a.greeting(); got != "v1" {
		t.Errorf("components not applied after the ADLC warning: greeting = %q", got)
	}
}

func TestUpdateWithoutADLC(t *testing.T) {
	f := newFixture(t)
	var out bytes.Buffer
	f.u.Out = ui.Plain(&out)
	if err := f.u.Update(t.Context(), ""); err != nil {
		t.Fatalf("Update without an ADLC clone: %v", err)
	}
	if strings.Contains(out.String(), "ADLC") {
		t.Errorf("output mentions ADLC, which isn't cloned:\n%s", out.String())
	}
}
