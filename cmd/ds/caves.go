package main

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/Jenish-1235/dsbox/internal/layout"
	"github.com/Jenish-1235/dsbox/internal/sysexec"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

// cavesInstallService installs caves in the background (components/
// caves-serve): ds apply starts it on a devbox made with caves, and ds setup
// caves wherever caves isn't installed yet.
const cavesInstallService = "caves-install.service"

// followInstall is how to watch the background install.
const followInstall = "journalctl --user -u caves-install -f"

// cavesInstall is how the background install of caves is going.
type cavesInstall struct {
	Running, Failed bool
	// At is when it started, while it runs, or when it failed, as systemd
	// writes it; empty when systemd doesn't say.
	At string
}

// backgroundInstall asks the user's systemd how the caves-install service is
// going. Where it can't be asked (no user systemd), it is neither running
// nor failed.
func backgroundInstall(ctx context.Context) cavesInstall {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := sysexec.UserSystemctl(ctx, "show", cavesInstallService,
		"-p", "ActiveState", "-p", "ExecMainStartTimestamp", "-p", "ExecMainExitTimestamp")
	if err != nil {
		return cavesInstall{}
	}
	props := map[string]string{}
	for line := range strings.Lines(out) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		props[key] = value
	}
	switch props["ActiveState"] {
	case "activating":
		return cavesInstall{Running: true, At: props["ExecMainStartTimestamp"]}
	case "failed":
		return cavesInstall{Failed: true, At: props["ExecMainExitTimestamp"]}
	}
	return cavesInstall{}
}

// cavesInstalled reports whether devbox-caves has installed caves.
func cavesInstalled(l layout.Layout) bool { return exists(filepath.Join(l.Bin(), "caves")) }

// reportCavesInstall says, for ds status, that caves is being installed in
// the background or that its install failed; nothing otherwise.
func reportCavesInstall(ctx context.Context, l layout.Layout, out ui.Printer) {
	if cavesInstalled(l) {
		return
	}
	switch bg := backgroundInstall(ctx); {
	case bg.Running:
		out.Up("caves is being installed in the background, since %s → %s", bg.At, followInstall)
	case bg.Failed:
		out.Fail("caves' install in the background failed at %s → journalctl --user -u caves-install, then devbox-caves install", bg.At)
	}
}
