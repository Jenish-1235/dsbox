package dockui

import (
	"io"
	"net/http"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Agents of two caves, an agent from an older caves (no cave label), a
// compose project that happens to be called caves, an agent whose labels
// hold a newline, a tab and an escape sequence, one with a very long title,
// one without a title or owner, and a stand-alone container.
const cavesJSON = `[
 {"Id":"a1a1a1a1a1a1a1a1","Names":["/caves-abc12345"],"Image":"caves-sandbox:dev","State":"running","Status":"Up 5 minutes",
  "Labels":{"caves.agent":"abc12345","caves.cave":"checkout redesign","caves.title":"fixer","caves.owner":"ana"}},
 {"Id":"a2a2a2a2a2a2a2a2","Names":["/caves-def67890"],"Image":"caves-sandbox:dev","State":"exited","Status":"Exited (0) 2 minutes ago",
  "Labels":{"caves.agent":"def67890","caves.cave":"checkout redesign","caves.title":"reviewer","caves.owner":"bo"}},
 {"Id":"a3a3a3a3a3a3a3a3","Names":["/caves-0000aaaa"],"Image":"caves-sandbox:dev","State":"running","Status":"Up 1 hour",
  "Labels":{"caves.agent":"0000aaaa","caves.cave":"infra","caves.title":"line\none\u001b[31m red\ttab","caves.owner":" cy \n"}},
 {"Id":"a4a4a4a4a4a4a4a4","Names":["/caves-0ld0ld00"],"Image":"caves-sandbox:dev","State":"running","Status":"Up 3 days",
  "Labels":{"caves.agent":"0ld0ld00"}},
 {"Id":"a5a5a5a5a5a5a5a5","Names":["/caves-1ong1ong"],"Image":"caves-sandbox:dev","State":"running","Status":"Up 1 minute",
  "Labels":{"caves.agent":"1ong1ong","caves.cave":"infra","caves.title":"` + "an agent with a very long title that goes on and on past any column" + `","caves.owner":"dee"}},
 {"Id":"a6a6a6a6a6a6a6a6","Names":["/caves-n0t1t1e0"],"Image":"caves-sandbox:dev","State":"running","Status":"Up 1 minute",
  "Labels":{"caves.agent":"n0t1t1e0","caves.cave":"infra","caves.title":"","caves.owner":""}},
 {"Id":"b1b1b1b1b1b1b1b1","Names":["/caves-web-1"],"Image":"nginx","State":"running","Status":"Up 3 days",
  "Labels":{"com.docker.compose.project":"caves","com.docker.compose.service":"web"}},
 {"Id":"c1c1c1c1c1c1c1c1","Names":["/scratch"],"Image":"redis:8","State":"running","Status":"Up 1 minute","Labels":{}}
]`

func cavesContainers(t *testing.T) []Container {
	t.Helper()
	c := fakeDocker(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, cavesJSON) }))
	cs, err := c.Containers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

// Each check is a way caves agents can show wrongly in ds d: lost under
// Other, one group per agent instead of per cave, two caves merged, older
// caves agents dropped or nameless, merged with a compose project called
// caves, rows named caves-<id> instead of title and owner, " ()" for a
// missing owner, labels breaking the line, or Other no longer last.
func TestGroupCaves(t *testing.T) {
	gs := GroupByProject(cavesContainers(t))
	var got []string
	for _, g := range gs {
		var svcs []string
		for _, c := range g.Containers {
			svcs = append(svcs, c.Service())
		}
		got = append(got, g.Name+"="+strings.Join(svcs, "|"))
	}
	want := []string{
		"caves=web",
		"caves=caves-0ld0ld00",
		"caves: checkout redesign=fixer (ana)|reviewer (bo)",
		"caves: infra=an agent with a very long title that goes on and on past any column (dee)|caves-n0t1t1e0|line one red tab (cy)",
		"Other=scratch",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("GroupByProject:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	kinds := []GroupKind{KindCompose, KindCaves, KindCaves, KindCaves, KindOther}
	for i, g := range gs {
		if i < len(kinds) && g.Kind != kinds[i] {
			t.Errorf("group %q kind = %v, want %v", g.Name, g.Kind, kinds[i])
		}
	}
	if gs[0].Compose() != true || gs[1].Compose() || gs[2].Compose() {
		t.Errorf("Compose(): only the compose project caves is one")
	}

	for q, wantGroups := range map[string]string{
		"checkout": "caves: checkout redesign",
		"ana":      "caves: checkout redesign",
		"def67890": "caves: checkout redesign",
		"infra":    "caves: infra",
	} {
		var names []string
		for _, g := range Filter(gs, q) {
			names = append(names, g.Name)
		}
		if strings.Join(names, ",") != wantGroups {
			t.Errorf("Filter(%q) = %v, want %s", q, names, wantGroups)
		}
	}
}

// A caves group is not a compose project: P must not run docker compose -p
// "caves: …"; the list must fit the width with long titles; refreshing
// must keep the cursor on the caves header, not the compose project of the
// same name; the logs title names the cave.
func TestCavesInTheList(t *testing.T) {
	cs := cavesContainers(t)
	next, _ := New(nil, "devbox").Update(containersMsg{cs: cs})
	m := next.(Model)
	m = press(t, m, tea.KeyPressMsg{Code: tea.KeyTab}) // the older caves header
	if g, _ := m.selectedGroup(); g.Name != CavesGroup || g.Kind != KindCaves {
		t.Fatalf("tab went to %q (%v), want the older caves group", g.Name, g.Kind)
	}
	next, _ = m.Update(containersMsg{cs: cs})
	m = next.(Model)
	if g, _ := m.selectedGroup(); g.Kind != KindCaves {
		t.Errorf("after a refresh the cursor is on %q (%v), want the caves group", g.Name, g.Kind)
	}
	m = press(t, m, char('P'))
	if m.mode != modeList || !strings.Contains(m.status, "caves agents") {
		t.Errorf("P on caves: mode %v, status %q; want no compose actions", m.mode, m.status)
	}

	for _, width := range []int{60, 100} {
		m.width = width
		out := m.listView(0)
		for _, line := range strings.Split(out, "\n") {
			if w := len([]rune(ansi.Strip(line))); w > width {
				t.Errorf("width %d: line is %d wide: %q", width, w, ansi.Strip(line))
			}
		}
		for _, want := range []string{"caves: checkout redesign", "fixer (ana)", "(agents)"} {
			if !strings.Contains(ansi.Strip(out), want) {
				t.Errorf("width %d: list lacks %q:\n%s", width, want, ansi.Strip(out))
			}
		}
		// One line per row plus a blank line between groups: a newline in a
		// label would add one.
		if n, want := len(strings.Split(out, "\n")), len(m.rows)+len(m.groups)-1; n != want {
			t.Errorf("width %d: %d lines, want %d:\n%s", width, n, want, ansi.Strip(out))
		}
	}

	next, _ = m.openLogs(cs[0])
	m = next.(Model)
	defer m.closeLogs()
	if m.logs.title != "fixer (ana)  caves: checkout redesign" {
		t.Errorf("logs title = %q", m.logs.title)
	}
}
