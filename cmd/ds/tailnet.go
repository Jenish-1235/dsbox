package main

import (
	"github.com/Jenish-1235/dsbox/internal/caves"
	"github.com/Jenish-1235/dsbox/internal/layout"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

// cavesLink shows caves' web app on the tailnet under the projects, in ds:
// the other link the developer opens, from the laptop or the phone.
func cavesLink(l layout.Layout, out ui.Printer) {
	if link := caves.Link(l); link != "" {
		out.Text("%s  %s", out.Dim("caves"), link)
	}
}
